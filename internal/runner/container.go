// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/workspace"

	"github.com/google/uuid"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Package-level aliases for SandboxActivity constants to reduce verbosity
// in sandbox routing call sites throughout the runner package.
const (
	activityImplementation = store.SandboxActivityImplementation
	activityTesting        = store.SandboxActivityTesting
	activityTitle          = store.SandboxActivityTitle
	activityOversight      = store.SandboxActivityOversight
	activityCommitMessage  = store.SandboxActivityCommitMessage
)

// boardEnv tells an agent where the board and the worktrees of the other tasks
// are described. dir is the folder of the board; without one there is neither.
func boardEnv(dir string, siblings map[string]map[string]string) map[string]string {
	env := map[string]string{}
	if dir == "" {
		return env
	}
	board := filepath.Join(dir, "board.json")
	if _, err := os.Stat(board); err == nil {
		env["WALLFACER_BOARD_JSON"] = board
	}
	manifest, err := writeSiblingManifest(dir, siblings)
	if err != nil {
		logger.Runner.Warn("write the list of sibling worktrees", "error", err)
	}
	if manifest != "" {
		env["WALLFACER_SIBLING_WORKTREES_JSON"] = manifest
	}
	return env
}

// writeSiblingManifest serializes the siblingMounts map to
// boardDir/sibling_worktrees.json. Returns the absolute path and nil on
// success, or "" and nil when the map is empty (nothing to write).
func writeSiblingManifest(boardDir string, siblingMounts map[string]map[string]string) (string, error) {
	if len(siblingMounts) == 0 {
		return "", nil
	}
	path := filepath.Join(boardDir, "sibling_worktrees.json")
	data, err := json.Marshal(siblingMounts, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return "", err
	}
	if err := atomicfile.Write(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// resolveEnvFile returns the env-file path to hand the sandbox backend,
// guarding against a configured path that has vanished by launch time.
//
// The configured envFile may be overridden (via ENV_FILE / --env-file) to a
// transient location — most notably a mktemp path under /var/folders that
// macOS's periodic tmp-reaper purges after ~3 idle days. A long-idle scheduled
// task that fires after that window would otherwise hand podman a dead
// --env-file path and die with an opaque exit 125. When the configured path is
// missing but the canonical default (<configDir>/.env) exists, fall back to it.
//
// The fallback only *redirects* to a known-good default; it never silently
// suppresses a configured path, so an unrelated missing env file still reaches
// the backend unchanged (preserving prior pass-through behavior and letting
// the backend surface its own diagnostic). Returns "" only when envFile itself
// is empty.
func (r *Runner) resolveEnvFile() string {
	if r.envFile == "" {
		return ""
	}
	if workspace.FileExists(r.envFile) {
		return r.envFile
	}
	if r.defaultEnvFile != "" && r.defaultEnvFile != r.envFile && workspace.FileExists(r.defaultEnvFile) {
		logger.Runner.Warn("configured env file missing; falling back to default",
			"configured", r.envFile, "fallback", r.defaultEnvFile)
		return r.defaultEnvFile
	}
	return r.envFile
}

// sandboxForTask returns the resolved sandbox type for the task's implementation activity.
// Shorthand for sandboxForTaskActivity(task, activityImplementation).
func (r *Runner) sandboxForTask(task *store.Task) harness.ID {
	return r.sandboxForTaskActivity(task, activityImplementation)
}

// sandboxForTaskActivity resolves the sandbox type for a given task and activity.
// Resolution priority: per-task per-activity override → per-task sandbox → env-file
// per-activity setting → env-file default sandbox → the configured default harness
// (harness.Default(), the final fallback). Keying the fallback on Default() rather
// than a literal harness.Claude is what lets the native default change without
// touching this resolver.
//
// The testing activity never resolves to an in-process harness. A test run is a
// verification step driven by the subprocess turn loop, which an in-process
// harness cannot serve, so a tier that names one is skipped for testing and the
// next tier decides. A task pinned to topos is therefore verified by the
// configured default subprocess harness.
func (r *Runner) sandboxForTaskActivity(task *store.Task, activity store.SandboxActivity) harness.ID {
	if task == nil {
		return harness.Default()
	}
	activity = store.SandboxActivity(strings.ToLower(strings.TrimSpace(string(activity))))
	skip := func(sb harness.ID) bool {
		return activity == activityTesting && harness.InProcess(sb)
	}
	if task.SandboxByActivity != nil {
		if sb, ok := task.SandboxByActivity[activity]; ok && sb.IsValid() && !skip(sb) {
			return sb
		}
	}
	if task.Sandbox.IsValid() && !skip(task.Sandbox) {
		return task.Sandbox
	}
	if sb := r.sandboxFromEnvForActivity(activity); sb != "" && !skip(sb) {
		return sb
	}
	return harness.Default()
}

// sandboxFromEnvForActivity reads the env-file sandbox routing for a specific activity.
// Falls back to cfg.DefaultSandbox when no activity-specific override is set.
// Returns "" when the env file is absent or unparseable.
func (r *Runner) sandboxFromEnvForActivity(activity store.SandboxActivity) harness.ID {
	if r.envFile == "" {
		return ""
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil {
		return ""
	}
	activity = store.SandboxActivity(strings.ToLower(strings.TrimSpace(string(activity))))
	switch activity {
	case activityImplementation:
		if cfg.ImplementationSandbox != "" {
			return cfg.ImplementationSandbox
		}
	case activityTesting:
		if cfg.TestingSandbox != "" {
			return cfg.TestingSandbox
		}
	case activityTitle:
		if cfg.TitleSandbox != "" {
			return cfg.TitleSandbox
		}
	case activityOversight:
		if cfg.OversightSandbox != "" {
			return cfg.OversightSandbox
		}
	case activityCommitMessage:
		if cfg.CommitMessageSandbox != "" {
			return cfg.CommitMessageSandbox
		}
	}
	return cfg.DefaultSandbox
}

// modelFromEnvForSandbox returns the default model that the env file sets for
// the harness, or "" when the harness chooses its model itself.
func (r *Runner) modelFromEnvForSandbox(sb harness.ID) string {
	model, _ := r.modelsFromEnv(sb)
	return model
}

// titleModelFromEnvForSandbox returns the model that the env file sets for
// titles, which is the default model unless it names another one.
func (r *Runner) titleModelFromEnvForSandbox(sb harness.ID) string {
	model, title := r.modelsFromEnv(sb)
	return cmp.Or(title, model)
}

// modelsFromEnv returns the default model and the title model that the env file
// sets for the harness. The env file has models for Claude, which agents in
// this process use as well, and for Codex. The name of a Claude model means
// nothing to the others.
func (r *Runner) modelsFromEnv(sb harness.ID) (model, title string) {
	if r.envFile == "" {
		return "", ""
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil {
		return "", ""
	}
	switch sb {
	case harness.Claude, harness.Topos:
		return cfg.DefaultModel, cfg.TitleModel
	case harness.Codex:
		return cfg.CodexDefaultModel, cfg.CodexTitleModel
	default:
		return "", ""
	}
}

// runTaskAgent runs an agent that works on the task itself. While it runs, its
// output is in the task's live log, and KillContainer stops it.
func (r *Runner) runTaskAgent(ctx context.Context, role AgentRole, task *store.Task, prompt string, opts runAgentOpts) (*agentResult, error) {
	// Until there is a process to ask, stopping the agent ends the wait for a
	// free place.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	agent := &workingAgent{stop: cancel}
	live, leave := r.working.join(task.ID, agent)
	defer leave()
	if r.isCancelled(task.ID) {
		return nil, errStopped
	}

	if opts.Name == "" {
		opts.Name = "wallfacer-" + slugifyPrompt(prompt, 30) + "-" + task.ID.String()[:8]
	}
	opts.Live = live
	opts.Breaker = r.containerCB
	opts.Launched = func(h executor.Handle) {
		agent.setStop(func() { _ = h.Kill() }) // never an error
	}
	res, err := r.runAgent(ctx, role, task, prompt, opts)
	if err != nil && agent.wasStopped() {
		err = fmt.Errorf("%w: %w", errStopped, err)
	}
	return res, err
}

// isCancelled reports whether the user has cancelled the task.
func (r *Runner) isCancelled(taskID uuid.UUID) bool {
	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	return err == nil && task.Status == store.TaskStatusCancelled
}
