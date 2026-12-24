// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// ErrCommitMessageGeneration marks failures that occur while generating the
// synthetic git commit message prior to the host-side commit step.
var ErrCommitMessageGeneration = errors.New("commit message generation failed")

// IsCommitMessageGenerationError reports whether err originated from commit
// message generation and should return the task to waiting rather than using a
// prompt-derived fallback commit message.
func IsCommitMessageGenerationError(err error) bool {
	return errors.Is(err, ErrCommitMessageGeneration)
}

// newCommitMessageGenerationError wraps a formatted message with ErrCommitMessageGeneration
// so callers can distinguish commit-message failures from other commit pipeline errors.
func newCommitMessageGenerationError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrCommitMessageGeneration, fmt.Sprintf(format, args...))
}

// Commit creates its own timeout context and runs the full commit pipeline
// (stage → rebase → merge → cleanup) for a task.
// Returns an error if any phase of the pipeline fails.
//
//nolint:contextcheck // the pipeline runs under the runner's context and the task's timeout, whoever starts it
func (r *Runner) Commit(taskID uuid.UUID, sessionID string) error {
	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	if err != nil {
		logger.Runner.Error("commit get task", "task", taskID, "error", err)
		return fmt.Errorf("get task: %w", err)
	}
	timeout := time.Duration(task.Timeout) * time.Minute
	if timeout <= 0 {
		timeout = constants.DefaultTaskTimeout
	}
	ctx, cancel := context.WithTimeout(r.shutdownCtx, timeout)
	defer cancel()
	defer r.holdHome(taskID)()
	return r.commit(ctx, taskID, sessionID, task.Turns, task.WorktreePaths, task.BranchName)
}

// commit commits a task's work in every worktree, brings each branch into its
// repository, and removes the worktrees. The rule for several repositories is
// in the package documentation.
func (r *Runner) commit(
	ctx context.Context,
	taskID uuid.UUID,
	sessionID string,
	turn int,
	worktreePaths map[string]string,
	branchName string,
) error {
	// bgCtx carries what the pipeline records about itself: events, hashes,
	// diffs. It keeps ctx's values and drops its deadline, so a phase that
	// ran out of time still gets its failure recorded.
	bgCtx := context.WithoutCancel(ctx)
	logger.Runner.Info("auto-commit", "task", taskID, "session", sessionID)

	// Phase 1: stage and commit all uncommitted changes on the host.
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Phase 1/3: Staging and committing changes...",
	})
	task, getErr := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if getErr != nil {
		logger.Runner.Warn("autoCommit: GetTask failed", "task", taskID, "error", getErr)
	}
	taskPrompt := ""
	if task != nil {
		taskPrompt = task.Prompt
	}
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "stage"})

	stageErr := r.hostStageAndCommit(ctx, taskID, worktreePaths, taskPrompt)
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: "stage"})

	if stageErr != nil {
		logger.Runner.Error("host stage/commit failed", "task", taskID, "error", stageErr)
		eventMessage := "stage/commit failed: " + stageErr.Error()
		if IsCommitMessageGenerationError(stageErr) {
			eventMessage = stageErr.Error()
		}
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{

			"error": eventMessage,
		})
		return fmt.Errorf("stage and commit: %w", stageErr)
	}

	if err := r.captureTaskCommits(ctx, taskID, turn, worktreePaths); err != nil {
		// Keep request trace values while recording a failure after its deadline.
		r.failCommitHistory(context.WithoutCancel(ctx), taskID, err)
		return err
	}

	// Phase 2: host-side rebase and merge for each git worktree.
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Phase 2/3: Rebasing and merging into default branch...",
	})
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "rebase_merge"})

	landed, mergeErr := r.rebaseAndMerge(ctx, taskID, worktreePaths, branchName, sessionID)
	r.saveLanding(bgCtx, taskID, landed)
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: "rebase_merge"})

	if mergeErr != nil {
		if repos := landed.merged(); len(repos) > 0 {
			mergeErr = fmt.Errorf("%w\nalready merged: %s", mergeErr, strings.Join(repos, ", "))
		}
		logger.Runner.Error("rebase/merge failed", "task", taskID, "error", mergeErr)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]string{

			"error": "rebase/merge failed: " + mergeErr.Error(),
		})
		return fmt.Errorf("rebase/merge: %w", mergeErr)
	}

	// Phase 3: every repository holds the work, so the worktrees can go.
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Phase 3/3: Cleaning up...",
	})
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: "cleanup"})

	r.CleanupWorktrees(taskID, worktreePaths, branchName)
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: "cleanup"})

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

		"result": "Commit pipeline completed.",
	})
	logger.Runner.Info("commit completed", "task", taskID)

	// Auto-push: if enabled, push each workspace whose local branch is at
	// least AutoPushThreshold commits ahead of its upstream.
	r.maybeAutoPush(bgCtx, taskID, worktreePaths)

	return nil
}

// maybeAutoPush checks the auto-push configuration and, for each repo that
// qualifies (ahead_count >= threshold), runs `git push`.
func (r *Runner) maybeAutoPush(ctx context.Context, taskID uuid.UUID, worktreePaths map[string]string) {
	if r.envFile == "" {
		return
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil || !cfg.AutoPushEnabled {
		return
	}
	threshold := cfg.AutoPushThreshold
	if threshold <= 0 {
		threshold = 1
	}

	for repoPath := range worktreePaths {
		if !gitutil.IsGitRepo(repoPath) {
			continue
		}
		s := gitutil.WorkspaceStatus(repoPath)
		if !s.HasRemote || s.AheadCount < threshold {
			continue
		}
		logger.Runner.Info("auto-push", "task", taskID, "repo", repoPath, "ahead", s.AheadCount)
		_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Auto-pushing %s (%d commit(s) ahead)...", repoPath, s.AheadCount),
		})
		pushLabel := "push_" + filepath.Base(repoPath)
		_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "commit", Label: pushLabel})

		out, pushErr := cmdexec.Git(repoPath, "push").WithContext(ctx).Combined()
		_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "commit", Label: pushLabel})

		if pushErr != nil {
			logger.Runner.Error("auto-push failed", "task", taskID, "repo", repoPath, "error", pushErr)
			_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeError, map[string]string{

				"error": fmt.Sprintf("auto-push failed for %s: %v\n%s", repoPath, pushErr, out),
			})
		} else {
			logger.Runner.Info("auto-push succeeded", "task", taskID, "repo", repoPath)
			_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeSystem, map[string]string{

				"result": fmt.Sprintf("Auto-push succeeded for %s.", repoPath),
			})
		}
	}
}

// MaybeAutoPushWorkspace performs auto-push for a single workspace if
// auto-push is enabled and the repo is at least AutoPushThreshold commits
// ahead of its upstream. Unlike maybeAutoPush it does not require a task ID
// — log events are written via slog. Used by callers that have no task in
// scope, e.g. the planning commit pipeline.
func (r *Runner) MaybeAutoPushWorkspace(ctx context.Context, ws string) {
	if r.envFile == "" {
		return
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil || !cfg.AutoPushEnabled {
		return
	}
	threshold := cfg.AutoPushThreshold
	if threshold <= 0 {
		threshold = 1
	}
	if !gitutil.IsGitRepo(ws) {
		return
	}
	s := gitutil.WorkspaceStatus(ws)
	if !s.HasRemote || s.AheadCount < threshold {
		return
	}
	logger.Runner.Info("planning auto-push", "workspace", ws, "ahead", s.AheadCount)
	out, pushErr := cmdexec.Git(ws, "push").WithContext(ctx).Combined()
	if pushErr != nil {
		logger.Runner.Error("planning auto-push failed", "workspace", ws, "error", pushErr, "output", out)
	} else {
		logger.Runner.Info("planning auto-push succeeded", "workspace", ws)
	}
}

// stagedChange is a worktree whose changes are staged and wait for a commit.
type stagedChange struct {
	repo      string
	worktree  string
	diffStat  string
	recentLog string
}

// hostStageAndCommit commits the uncommitted changes of every worktree under
// one message. A repository that is missing, cannot be read or refuses a step
// is an error that names it with git's answer. Nothing is committed anywhere
// before every worktree is checked and staged, and the message exists.
//
// ctx bounds every git command, so a timeout or a shutdown stops them.
func (r *Runner) hostStageAndCommit(ctx context.Context, taskID uuid.UUID, worktreePaths map[string]string, prompt string) error {
	if len(worktreePaths) == 0 {
		return errors.New("no worktrees to commit")
	}
	repos := slices.Sorted(maps.Keys(worktreePaths))

	var errs []error
	for _, repo := range repos {
		errs = append(errs, checkWorktree(repo, worktreePaths[repo]))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}

	var staged []stagedChange
	for _, repo := range repos {
		change, err := stageWorktree(ctx, repo, worktreePaths[repo])
		if err != nil {
			errs = append(errs, err)
		} else if change != nil {
			staged = append(staged, *change)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("staging failed: %w", err)
	}
	if len(staged) == 0 {
		return nil
	}

	stats, logs := describeChanges(staged)
	msg, err := r.generateCommitMessage(ctx, taskID, prompt, stats, logs)
	if err != nil {
		return err
	}
	// The message is shown beside the commit, which carries it anyway.
	if saveErr := r.taskStore(taskID).UpdateTaskCommitMessage(context.WithoutCancel(ctx), taskID, msg); saveErr != nil {
		logger.Runner.Warn("save commit message", "task", taskID, "error", saveErr)
	}

	// An agent may have set another identity in the worktree's own config.
	identity := gitutil.GlobalIdentityOverrides(ctx)
	for _, c := range staged {
		args := append(append([]string{"-C", c.worktree}, identity...), "commit", "-m", msg)
		if out, err := cmdexec.New("git", args...).WithContext(ctx).Combined(); err != nil {
			errs = append(errs, gitFailure("git commit", c.repo, err, out))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("commit failed: %w", err)
	}
	return nil
}

// checkWorktree reports a worktree that is not there, or that is no checkout
// of its own. Git answers for the nearest repository above a folder, so a
// folder that lost its link must not be taken for one.
func checkWorktree(repo, worktree string) error {
	if _, err := os.Stat(worktree); err != nil {
		return fmt.Errorf("the worktree of %s is missing: %w", repo, err)
	}
	if !isWorktreeRoot(worktree) {
		return fmt.Errorf("the worktree of %s is no longer linked to its repository: %s", repo, worktree)
	}
	return nil
}

// isWorktreeRoot reports whether dir is the top folder of a git checkout.
func isWorktreeRoot(dir string) bool {
	up, err := cmdexec.Git(dir, "rev-parse", "--show-cdup").Output()
	return err == nil && up == ""
}

// stageWorktree stages everything in worktree. It returns nil when there is
// nothing to commit.
func stageWorktree(ctx context.Context, repo, worktree string) (*stagedChange, error) {
	if out, err := cmdexec.Git(worktree, "add", "-A").WithContext(ctx).Combined(); err != nil {
		return nil, gitFailure("git add", repo, err, out)
	}
	changed, err := gitutil.HasChanges(ctx, worktree)
	if err != nil {
		return nil, gitFailure("git status", repo, err, "")
	}
	if !changed {
		return nil, nil
	}
	c := &stagedChange{repo: repo, worktree: worktree}
	// Both only describe the change to the agent that writes the message.
	c.diffStat, _ = cmdexec.Git(worktree, "diff", "--cached", "--stat").WithContext(ctx).Output()
	c.recentLog, _ = cmdexec.Git(worktree, "log", "--format=%s", "-5").WithContext(ctx).Output()
	return c, nil
}

// describeChanges joins the diff stats and the recent subjects of all changes,
// each under its repository when there are several.
func describeChanges(changes []stagedChange) (stats, logs string) {
	var s, l strings.Builder
	for _, c := range changes {
		if len(changes) > 1 {
			s.WriteString("Repository: " + c.repo + "\n")
			l.WriteString("Repository: " + c.repo + "\n")
		}
		s.WriteString(c.diffStat + "\n")
		if c.recentLog != "" {
			l.WriteString(c.recentLog + "\n")
		}
	}
	return s.String(), l.String()
}

// gitFailure is a git command that failed in a repository, with its output.
func gitFailure(command, repo string, err error, output string) error {
	if output = strings.TrimSpace(output); output != "" {
		return fmt.Errorf("%s in %s: %w: %s", command, repo, err, output)
	}
	return fmt.Errorf("%s in %s: %w", command, repo, err)
}

// runCommitContainer launches one commit-message agent container and
// returns the parsed output. This is the lowest-level primitive shared by
// both the task-aware commit path and the planning-facing public method;
// callers are responsible for timeouts, retry policy, spans, and usage
// attribution.
func (r *Runner) runCommitContainer(
	ctx context.Context,
	containerName, commitPrompt string,
	sb harness.ID,
	labels map[string]string,
) (*agentOutput, error) {
	return r.runOneShotContainer(ctx, containerName, commitPrompt, sb, "", labels)
}

// runOneShotContainer is runCommitContainer with an explicit working directory.
// cwd sets the agent process's WorkDir (empty = the server's cwd, the
// commit-message default); the review critic passes the task worktree so the
// critic can read the codebase, not just the diff patch.
func (r *Runner) runOneShotContainer(
	ctx context.Context,
	containerName, commitPrompt string,
	sb harness.ID,
	cwd string,
	labels map[string]string,
) (*agentOutput, error) {
	model := r.modelFromEnvForSandbox(sb)

	spec := r.buildBaseContainerSpec(containerName, model, sb)
	spec.Labels = labels
	spec.WorkDir = cwd
	spec.Cmd = buildAgentCmd(commitPrompt, model)

	handle, launchErr := r.backend.Launch(ctx, spec)
	if launchErr != nil {
		return nil, fmt.Errorf("launch commit message container: %w", launchErr)
	}
	rawStdout, _ := io.ReadAll(handle.Stdout())
	rawStderr, _ := io.ReadAll(handle.Stderr())
	exitCode, _ := handle.Wait()

	if exitCode != 0 && ctx.Err() == nil {
		return nil, fmt.Errorf("container exited with code %d: stderr=%s", exitCode, truncate(string(rawStderr), 200))
	}

	raw := strings.TrimSpace(string(rawStdout))
	if raw == "" {
		return nil, fmt.Errorf("empty output")
	}

	output, err := r.parseAgentStream(sb, raw)
	if err != nil {
		return nil, fmt.Errorf("parse failure: raw=%s", truncate(raw, 200))
	}
	output.ActualSandbox = sb
	return output, nil
}

// GenerateCommitMessage runs the commit-message agent on the given inputs
// (a task-free flavor of generateCommitMessage). Used by callers that do
// not have a task ID in scope — notably the planning pipeline, which fires
// this after each planning round to produce a scope-prefixed commit message.
// Applies a 90-second sub-deadline and retries once with codex on a
// claude token-limit hit. Does not record span events or sub-agent usage,
// since there is no task to attribute them to.
func (r *Runner) GenerateCommitMessage(ctx context.Context, data prompts.CommitData) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	containerName := "wallfacer-plancommit-" + uuid.NewString()[:8]
	commitPrompt := r.promptsMgr.CommitMessage(data)
	labels := map[string]string{"wallfacer.task.activity": "commit_message_planning"}

	initial := harness.Default()
	output, err := r.runCommitContainer(ctx, containerName, commitPrompt, initial, labels)
	if err != nil {
		if isLikelyTokenLimitError(err.Error()) {
			logger.Runner.Warn("plan commit message: claude token limit hit; retrying with codex")
			output, err = r.runCommitContainer(ctx, containerName, commitPrompt, harness.Codex, labels)
		}
		if err != nil {
			return "", err
		}
	}
	if output != nil && output.IsError && isLikelyTokenLimitError(output.Result, output.Subtype) {
		logger.Runner.Warn("plan commit message: claude reported token limit in output; retrying with codex")
		output, err = r.runCommitContainer(ctx, containerName, commitPrompt, harness.Codex, labels)
		if err != nil {
			return "", err
		}
	}
	if output == nil {
		return "", fmt.Errorf("commit message agent returned nil output")
	}
	if output.IsError {
		msg := strings.TrimSpace(output.Result)
		if msg == "" {
			msg = "agent returned error"
		}
		return "", fmt.Errorf("commit message agent: %s", msg)
	}

	msg := sanitizeCommitMessage(output.Result)
	if msg == "" {
		return "", fmt.Errorf("commit message agent returned blank result")
	}
	return msg, nil
}

// roleCommitMessage is the headless-tier descriptor for the commit-
// message generation sub-agent. Returns the agent's message string,
// already trimmed of surrounding whitespace and backticks (the two
// quoting patterns Claude consistently emits). Exported through a
// wrapper so the commit pipeline's error-type mapping stays intact.
// roleCommitMessage binds to the agents.CommitMessage descriptor; the
// runner's dispatch plumbing lives in agent_bindings.go.
var roleCommitMessage = agents.CommitMessage

// parseCommitMessageResult trims the commit-message agent output and
// surfaces a typed error when the agent returned an error result or
// an empty string. Callers unwrap the string via type assertion.
func parseCommitMessageResult(o *agentOutput) (any, error) {
	if o.IsError {
		msg := strings.TrimSpace(o.Result)
		if msg == "" {
			msg = "agent returned an error result"
		}
		return "", fmt.Errorf("%s", msg)
	}
	msg := sanitizeCommitMessage(o.Result)
	if msg == "" {
		return "", fmt.Errorf("blank result")
	}
	return msg, nil
}

// sanitizeCommitMessage normalizes raw commit-message agent output into a bare
// commit message. Despite the prompt asking for raw text, agents sometimes
// prefix a conversational preamble ("here is the commit message:") and wrap
// the message in a markdown code fence. When the whole message is fenced, its
// contents are extracted; otherwise surrounding whitespace and backticks are
// trimmed.
func sanitizeCommitMessage(raw string) string {
	msg := strings.TrimSpace(raw)
	if block, ok := extractFencedBlock(msg); ok {
		msg = strings.TrimSpace(block)
	}
	// Strip wrapping inline-code backticks only from a single-line message; a
	// multi-line body may legitimately contain a fenced snippet ending in ```.
	if !strings.Contains(msg, "\n") {
		msg = strings.Trim(msg, "`")
	}
	return strings.TrimSpace(msg)
}

// extractFencedBlock returns the contents of a markdown code fence that wraps
// the entire commit message, with ok reporting whether such a fence was found.
// The closing fence is optional: models occasionally emit an unterminated
// fence after a preamble.
//
// To avoid mangling a legitimate message whose body happens to contain a
// fenced snippet, a fence is only unwrapped when it opens the output — either
// as the first non-empty line, or preceded solely by a conversational
// preamble. A subject-shaped first line means the fence belongs to the body
// and is left intact.
func extractFencedBlock(s string) (string, bool) {
	lines := strings.Split(s, "\n")
	firstContentIdx, fenceIdx := -1, -1
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if firstContentIdx == -1 {
			firstContentIdx = i
		}
		if strings.HasPrefix(t, "```") {
			fenceIdx = i
			break
		}
	}
	if fenceIdx == -1 {
		return "", false
	}
	if fenceIdx != firstContentIdx && !looksLikePreamble(lines[firstContentIdx]) {
		return "", false
	}
	for j := fenceIdx + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "```" {
			return strings.Join(lines[fenceIdx+1:j], "\n"), true
		}
	}
	return strings.Join(lines[fenceIdx+1:], "\n"), true
}

// looksLikePreamble reports whether line is conversational lead-in text rather
// than a commit subject line. Commit subjects are short (<=72 runes) and
// single-clause; preambles run long or trail off with a colon ("here is the
// commit message:").
func looksLikePreamble(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasSuffix(t, ":") || len([]rune(t)) > 72
}

// generateCommitMessage runs a lightweight container to produce a descriptive
// git commit message from the task prompt, staged diff stats, and recent git
// log history (used to match the project's commit style).
// ctx is the caller-supplied task context; a 90-second sub-deadline is derived
// from it so that task cancellation or timeout propagates into the container.
func (r *Runner) generateCommitMessage(ctx context.Context, taskID uuid.UUID, prompt, diffStat, recentLog string) (string, error) {
	task, err := r.taskStore(taskID).GetTask(ctx, taskID)
	if err != nil {
		logger.Runner.Warn("generate commit message: get task", "task", taskID, "error", err)
	}

	commitPrompt := r.promptsMgr.CommitMessage(prompts.CommitData{
		Prompt:    prompt,
		DiffStat:  diffStat,
		RecentLog: recentLog,
	})

	// runAgent runs the role in-process when the task's harness is in-process
	// (topos), so such a task gets a real message as well.
	res, err := r.runAgent(ctx, roleCommitMessage, task, commitPrompt, runAgentOpts{
		EmitSpanEvents: true,
		TrackUsage:     true,
		Turn:           1,
	})
	if err != nil {
		logger.Runner.Warn("commit message generation failed", "task", taskID, "error", err)
		return "", newCommitMessageGenerationError("%v", err)
	}
	msg, _ := res.Parsed.(string)
	if msg == "" {
		logger.Runner.Warn("commit message generation: blank result", "task", taskID)
		return "", newCommitMessageGenerationError("blank result")
	}

	return msg, nil
}

// landing is what the merge phase of a commit brought into the repositories,
// by repository path.
type landing struct {
	hashes map[string]string // the commit main, or the folder's copy, ended on
	bases  map[string]string // the commit main was on before
	diffs  map[string]string // the change to a folder that is no repository
}

// merged lists the repositories that received the work.
func (l landing) merged() []string { return slices.Sorted(maps.Keys(l.hashes)) }

// readyBranch is a task branch that sits on top of main, or a folder's copy.
type readyBranch struct {
	repo     string
	worktree string
	main     string // empty for a folder that is no repository
	base     string
	ahead    bool
}

// rebaseAndMerge rebases the task branch in every repository, and moves the
// main branches only when all of them are ready. It returns what landed, also
// when a later repository failed.
func (r *Runner) rebaseAndMerge(
	ctx context.Context,
	taskID uuid.UUID,
	worktreePaths map[string]string,
	branchName string,
	sessionID string,
) (landing, error) {
	l := landing{hashes: map[string]string{}, bases: map[string]string{}, diffs: map[string]string{}}
	repos := slices.Sorted(maps.Keys(worktreePaths))

	// Another task must not move a main branch between the rebase onto it and
	// the merge into it. The sorted order keeps two tasks that share several
	// repositories from waiting for each other.
	for _, repo := range repos {
		mu := r.repoLock(repo)
		mu.Lock()
		defer mu.Unlock()
	}

	var ready []readyBranch
	for _, repo := range repos {
		logger.Runner.Info("rebase", "task", taskID, "repo", repo)
		if err := checkWorktree(repo, worktreePaths[repo]); err != nil {
			return l, err
		}
		b, err := r.prepareBranch(ctx, taskID, repo, worktreePaths[repo], branchName, sessionID)
		if err != nil {
			return l, err
		}
		ready = append(ready, b)
	}
	for _, b := range ready {
		logger.Runner.Info("merge", "task", taskID, "repo", b.repo)
		if err := r.landBranch(ctx, taskID, b, branchName, l); err != nil {
			return l, err
		}
	}
	return l, nil
}

// prepareBranch rebases the task branch of one repository onto its main
// branch, with the help of an agent when there are conflicts.
func (r *Runner) prepareBranch(ctx context.Context, taskID uuid.UUID, repo, worktree, branch, sessionID string) (readyBranch, error) {
	b := readyBranch{repo: repo, worktree: worktree}
	if !gitutil.IsGitRepo(repo) || !gitutil.HasCommits(repo) {
		return b, nil
	}
	var err error
	if b.main, err = gitutil.DefaultBranch(repo); err != nil {
		return b, fmt.Errorf("defaultBranch for %s: %w", repo, err)
	}
	if b.base, err = gitutil.GetCommitHashForRef(repo, b.main); err != nil {
		return b, fmt.Errorf("read %s of %s: %w", b.main, repo, err)
	}
	if b.ahead, err = gitutil.HasCommitsAheadOf(worktree, b.main); err != nil {
		return b, fmt.Errorf("compare the task branch with %s in %s: %w", b.main, repo, err)
	}
	if !b.ahead {
		return b, nil
	}
	if err := returnToBranch(ctx, repo, worktree, branch); err != nil {
		return b, err
	}
	return b, r.rebaseWithResolver(ctx, taskID, repo, worktree, sessionID, b.main)
}

// returnToBranch puts the task's branch on the commit the worktree is at. An
// agent may have left it for a branch of its own or for none, and only the
// task's branch is merged. A branch with commits that the worktree does not
// have is left alone.
func returnToBranch(ctx context.Context, repo, worktree, branch string) error {
	if current, err := cmdexec.Git(worktree, "symbolic-ref", "--short", "HEAD").WithContext(ctx).Output(); err == nil && current == branch {
		return nil
	}
	if err := cmdexec.Git(worktree, "merge-base", "--is-ancestor", branch, "HEAD").WithContext(ctx).Run(); err != nil {
		return fmt.Errorf("the worktree of %s left the branch %s, which has commits that the worktree does not have: %w", repo, branch, err)
	}
	if out, err := cmdexec.Git(worktree, "checkout", "-B", branch).WithContext(ctx).Combined(); err != nil {
		return gitFailure("git checkout -B "+branch, repo, err, out)
	}
	return nil
}

// rebaseWithResolver rebases the worktree's branch onto main. A conflict goes
// to an agent, and the rebase is tried again on what it left.
func (r *Runner) rebaseWithResolver(ctx context.Context, taskID uuid.UUID, repoPath, worktreePath, sessionID, defBranch string) error {
	// The event record outlives ctx's deadline; see commit.
	bgCtx := context.WithoutCancel(ctx)
	for attempt := 1; ; attempt++ {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Rebasing %s onto %s (attempt %d/%d)...", repoPath, defBranch, attempt, constants.MaxRebaseRetries),
		})

		rebaseErr := gitutil.RebaseOntoDefault(repoPath, worktreePath)
		if rebaseErr == nil {
			return nil
		}

		// Emit a structured event with conflicted file paths for observability.
		var ce *gitutil.ConflictError
		if errors.As(rebaseErr, &ce) && len(ce.ConflictedFiles) > 0 {
			_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]any{

				"error":            ce.Error(),
				"phase":            "rebase",
				"conflicted_files": ce.ConflictedFiles,
				"worktree":         ce.WorktreePath,
			})
		}

		if attempt == constants.MaxRebaseRetries {
			return fmt.Errorf(
				"rebase failed after %d attempts in %s: %w",
				constants.MaxRebaseRetries, repoPath, rebaseErr,
			)
		}

		if !isConflictError(rebaseErr) {
			return fmt.Errorf("rebase %s: %w", repoPath, rebaseErr)
		}

		logger.Runner.Warn("rebase conflict, invoking resolver",
			"task", taskID, "repo", repoPath, "attempt", attempt)
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]string{

			"result": fmt.Sprintf("Conflict in %s — running resolver (attempt %d)...", repoPath, attempt),
		})

		if resolveErr := r.resolveConflicts(ctx, taskID, repoPath, worktreePath, sessionID, defBranch, ConflictResolverTriggerCommit, attempt, constants.MaxRebaseRetries); resolveErr != nil {
			return fmt.Errorf("conflict resolution failed in %s: %w", repoPath, resolveErr)
		}
	}
}

// landBranch moves main in one repository to the task branch, or copies the
// work back into a folder that is no repository, and adds the result to l.
func (r *Runner) landBranch(ctx context.Context, taskID uuid.UUID, b readyBranch, branchName string, l landing) error {
	record := func(text string) {
		_ = r.taskStore(taskID).InsertEvent(context.WithoutCancel(ctx), taskID, store.EventTypeSystem, map[string]string{"result": text})
	}
	if b.main == "" {
		record(fmt.Sprintf("Extracting changes from sandbox to %s...", filepath.Base(b.repo)))
		// The copy is still a repository; its diff is gone with it later.
		if diff := gitutil.SnapshotDiff(ctx, b.worktree); diff != "" {
			l.diffs[b.repo] = diff
		}
		if err := extractSnapshotToWorkspace(b.worktree, b.repo); err != nil {
			return fmt.Errorf("extract snapshot for %s: %w", b.repo, err)
		}
		hash, err := gitutil.GetCommitHash(b.worktree)
		if err != nil {
			return fmt.Errorf("read the commit of %s: %w", b.worktree, err)
		}
		l.hashes[b.repo] = hash
		record(fmt.Sprintf("Changes extracted to %s.", filepath.Base(b.repo)))
		return nil
	}

	// The base alone tells the diff view that there was nothing to merge.
	l.bases[b.repo] = b.base
	if !b.ahead {
		record(fmt.Sprintf("Skipping %s — no new commits to merge.", b.repo))
		return nil
	}
	record(fmt.Sprintf("Fast-forward merging %s into %s...", branchName, b.main))
	// The agent that resolved a conflict may have left the branch as well.
	if err := returnToBranch(ctx, b.repo, b.worktree, branchName); err != nil {
		return err
	}
	if err := gitutil.FFMerge(b.repo, branchName); err != nil {
		delete(l.bases, b.repo)
		return fmt.Errorf("ff-merge %s: %w", b.repo, err)
	}
	hash, err := gitutil.GetCommitHashForRef(b.repo, b.main)
	if err != nil {
		return fmt.Errorf("read %s of %s after the merge: %w", b.main, b.repo, err)
	}
	l.hashes[b.repo] = hash
	record(fmt.Sprintf("Merged %s — commit %s", b.repo, hash[:8]))
	return nil
}

// saveLanding stores what landed beside what an earlier attempt at the same
// commit landed. The work itself is in the repositories by now, so a store
// that refuses costs the diff view and nothing else.
func (r *Runner) saveLanding(ctx context.Context, taskID uuid.UUID, l landing) {
	s := r.taskStore(taskID)
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		logger.Runner.Warn("save commit hashes", "task", taskID, "error", err)
		return
	}
	bases := maps.Clone(l.bases)
	for repo := range l.bases {
		// Nothing was left to merge here; what the earlier attempt merged
		// starts at the base it stored.
		if l.hashes[repo] == "" && task.CommitHashes[repo] != "" {
			delete(bases, repo)
		}
	}
	for _, save := range []struct {
		what    string
		stored  map[string]string
		landed  map[string]string
		persist func(context.Context, uuid.UUID, map[string]string) error
	}{
		{"commit hashes", task.CommitHashes, l.hashes, s.UpdateTaskCommitHashes},
		{"base commit hashes", task.BaseCommitHashes, bases, s.UpdateTaskBaseCommitHashes},
		{"snapshot diffs", task.SnapshotDiffs, l.diffs, s.UpdateTaskSnapshotDiffs},
	} {
		if len(save.landed) == 0 {
			continue
		}
		merged := maps.Clone(save.stored)
		if merged == nil {
			merged = map[string]string{}
		}
		maps.Copy(merged, save.landed)
		if err := save.persist(ctx, taskID, merged); err != nil {
			logger.Runner.Warn("save "+save.what, "task", taskID, "error", err)
		}
	}
}

// isConflictError reports whether err wraps ErrConflict.
func isConflictError(err error) bool {
	return errors.Is(err, gitutil.ErrConflict)
}

// resolveConflicts runs a Claude container session to resolve rebase conflicts.
// The rebase has already been aborted by RebaseOntoDefault, so the worktree is
// on the task branch in a clean state. The agent must start the rebase itself,
// resolve any conflicts, and complete the rebase with `git rebase --continue`.
func (r *Runner) resolveConflicts(
	ctx context.Context,
	taskID uuid.UUID,
	repoPath, worktreePath string,
	sessionID string,
	defBranch string,
	trigger ConflictResolverTrigger,
	attempt int,
	maxAttempts int,
) error {
	repoName := filepath.Base(repoPath)
	// The event record outlives ctx's deadline; see commit.
	bgCtx := context.WithoutCancel(ctx)

	prompt := r.promptsMgr.ConflictResolution(prompts.ConflictData{
		ContainerPath: worktreePath,
		DefaultBranch: defBranch,
	})

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]any{

		"phase":        "conflict_resolver",
		"status":       "started",
		"trigger":      string(trigger),
		"repo":         repoName,
		"attempt":      attempt,
		"max_attempts": maxAttempts,
		"result":       fmt.Sprintf("Conflict resolver started for %s (%s, attempt %d/%d).", repoName, trigger, attempt, maxAttempts),
	})

	// Mount only the conflicted worktree for this targeted fix.
	override := map[string]string{repoPath: worktreePath}

	output, rawStdout, rawStderr, err := r.runContainer(ctx, taskID, prompt, sessionID, override, "", nil, "", activityCommitMessage)

	task, getErr := r.taskStore(taskID).GetTask(bgCtx, taskID)
	if getErr != nil {
		logger.Runner.Warn("resolveConflictWithContainer: GetTask failed", "task", taskID, "error", getErr)
	}
	turns := 0
	if task != nil {
		turns = task.Turns + 1
	}
	_ = r.taskStore(taskID).SaveTurnOutput(bgCtx, taskID, turns, rawStdout, rawStderr)

	if len(rawStderr) > 0 {
		stderrFile := fmt.Sprintf("turn-%04d.stderr.txt", turns)
		_ = r.taskStore(taskID).InsertEvent(ctx, taskID, store.EventTypeSystem, map[string]string{

			"stderr_file": stderrFile,
			"turn":        fmt.Sprintf("%d", turns),
			"phase":       "conflict_resolver",
		})
	}

	if err != nil {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]any{

			"phase":        "conflict_resolver",
			"status":       "failed",
			"trigger":      string(trigger),
			"repo":         repoName,
			"attempt":      attempt,
			"max_attempts": maxAttempts,
			"error":        fmt.Sprintf("Conflict resolver container failed for %s: %v", repoName, err),
		})
		return fmt.Errorf("conflict resolver container: %w", err)
	}
	if output.IsError {
		_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeError, map[string]any{

			"phase":        "conflict_resolver",
			"status":       "failed",
			"trigger":      string(trigger),
			"repo":         repoName,
			"attempt":      attempt,
			"max_attempts": maxAttempts,
			"error":        "Conflict resolver reported error: " + truncate(output.Result, 300),
		})
		return fmt.Errorf("conflict resolver reported error: %s", truncate(output.Result, 300))
	}

	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSystem, map[string]any{

		"phase":        "conflict_resolver",
		"status":       "succeeded",
		"trigger":      string(trigger),
		"repo":         repoName,
		"attempt":      attempt,
		"max_attempts": maxAttempts,
		"result":       "Conflict resolver: " + truncate(output.Result, 500),
	})
	return nil
}
