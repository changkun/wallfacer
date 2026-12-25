// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	ctx, cancel := context.WithTimeout(r.shutdownCtx, taskTimeout(task))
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
	t := r.record(taskID)
	logger.Runner.Info("auto-commit", "task", taskID, "session", sessionID)
	refuse := func(phase string, err error) error {
		logger.Runner.Error("commit", "task", taskID, "phase", phase, "error", err)
		text := phase + ": " + err.Error()
		if IsCommitMessageGenerationError(err) {
			text = err.Error()
		}
		t.event(store.EventTypeError, map[string]string{"error": text})
		return fmt.Errorf("%s: %w", phase, err)
	}

	task, err := t.read()
	if err != nil {
		return refuse("The changes could not be committed", err)
	}
	end := t.span("commit", "stage")
	err = r.hostStageAndCommit(ctx, taskID, worktreePaths, task.Prompt)
	end()
	if err != nil {
		return refuse("The changes could not be committed", err)
	}
	if err := r.captureTaskCommits(ctx, taskID, turn, worktreePaths); err != nil {
		t.event(store.EventTypeError, map[string]string{"error": commitHistoryText(err)})
		return fmt.Errorf("commit history: %w", err)
	}

	end = t.span("commit", "rebase_merge")
	landed, err := r.rebaseAndMerge(ctx, taskID, worktreePaths, branchName, sessionID)
	r.saveLanding(context.WithoutCancel(ctx), taskID, landed)
	end()
	if err != nil {
		if repos := landed.merged(); len(repos) > 0 {
			err = fmt.Errorf("%w\nalready merged: %s", err, strings.Join(repos, ", "))
		}
		return refuse("The work could not be merged", err)
	}

	// Every repository holds the work, so the worktrees can go.
	end = t.span("commit", "cleanup")
	r.CleanupWorktrees(taskID, worktreePaths, branchName)
	end()
	logger.Runner.Info("commit completed", "task", taskID)

	r.pushTask(context.WithoutCancel(ctx), t, slices.Sorted(maps.Keys(worktreePaths)))
	return nil
}

// pushTask pushes the repositories that a task was merged into, when the user
// has automatic pushes on. The work is safe by now, so a push that fails is on
// the task's timeline and fails nothing.
func (r *Runner) pushTask(ctx context.Context, t taskRecord, repos []string) {
	for _, repo := range repos {
		ahead, due := r.pushDue(repo)
		if !due {
			continue
		}
		end := t.span("commit", "push_"+filepath.Base(repo))
		err := push(ctx, repo, ahead)
		end()
		if err != nil {
			t.event(store.EventTypeError, map[string]string{"error": filepath.Base(repo) + " could not be pushed: " + err.Error()})
		} else {
			t.note(fmt.Sprintf("Pushed %s, %s.", filepath.Base(repo), commits(ahead)))
		}
	}
}

// MaybeAutoPushWorkspace pushes one repository when the user has automatic
// pushes on, for a commit that belongs to no task.
func (r *Runner) MaybeAutoPushWorkspace(ctx context.Context, ws string) {
	if ahead, due := r.pushDue(ws); due {
		_ = push(ctx, ws, ahead) // logged; there is no task to tell
	}
}

// pushDue reports whether repo has as many commits to push as the user's
// threshold for automatic pushes, and how many there are.
func (r *Runner) pushDue(repo string) (ahead int, due bool) {
	if r.envFile == "" {
		return 0, false
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil || !cfg.AutoPushEnabled || !gitutil.IsGitRepo(repo) {
		return 0, false
	}
	s := gitutil.WorkspaceStatus(repo)
	return s.AheadCount, s.HasRemote && s.AheadCount >= max(cfg.AutoPushThreshold, 1)
}

// commits counts commits in a sentence.
func commits(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}

func push(ctx context.Context, repo string, ahead int) error {
	logger.Runner.Info("auto-push", "repo", repo, "ahead", ahead)
	out, err := cmdexec.Git(repo, "push").WithContext(ctx).Combined()
	if err != nil {
		err = gitFailure("git push", repo, err, out)
		logger.Runner.Error("auto-push", "error", err)
	}
	return err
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

// GenerateCommitMessage writes a commit message for a change that belongs to no
// task, such as one of a chat. For a task there is generateCommitMessage.
func (r *Runner) GenerateCommitMessage(ctx context.Context, data prompts.CommitData) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, constants.CommitMessageAgentTimeout)
	defer cancel()
	out, err := r.ask(ctx, harness.Default(), agentRun{
		role:   "plancommit",
		prompt: r.promptsMgr.CommitMessage(data),
		labels: map[string]string{"wallfacer.task.activity": "commit_message_planning"},
	}, true)
	if err != nil {
		return "", err
	}
	return commitMessageIn(out.Result)
}

// commitMessageIn returns the commit message in an agent's answer.
func commitMessageIn(answer string) (string, error) {
	msg := sanitizeCommitMessage(answer)
	if msg == "" {
		return "", errors.New("the commit message is blank")
	}
	return msg, nil
}

func parseCommitMessage(answer string) (any, error) { return commitMessageIn(answer) }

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

// generateCommitMessage has an agent write a descriptive
// git commit message from the task prompt, staged diff stats, and recent git
// log history (used to match the project's commit style).
// ctx is the caller-supplied task context; a 90-second sub-deadline is derived
// from it so that task cancellation or timeout stops the agent.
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
	res, err := r.runAgent(ctx, agents.CommitMessage, task, commitPrompt, runAgentOpts{})
	if err != nil {
		logger.Runner.Warn("commit message generation failed", "task", taskID, "error", err)
		return "", fmt.Errorf("%w: %w", ErrCommitMessageGeneration, err)
	}
	return res.Parsed.(string), nil //nolint:errcheck // parseCommitMessage returns nothing else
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
	_, err = r.rebaseWithResolver(ctx, taskID, repo, worktree, sessionID, b.main, ConflictResolverTriggerCommit)
	return b, err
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
// to an agent, and the rebase is tried again on what it left. The first result
// reports whether there was a conflict. After a failure no rebase is under way.
func (r *Runner) rebaseWithResolver(ctx context.Context, taskID uuid.UUID, repo, worktree, sessionID, main string, trigger ConflictResolverTrigger) (conflicts bool, err error) {
	for attempt := 1; ; attempt++ {
		err := gitutil.RebaseOntoDefault(repo, worktree)
		if err == nil {
			return conflicts, nil
		}
		if !errors.Is(err, gitutil.ErrConflict) {
			return conflicts, fmt.Errorf("rebase %s: %w", repo, err)
		}
		conflicts = true
		if attempt == constants.MaxRebaseRetries {
			return conflicts, fmt.Errorf("rebase failed after %d attempts in %s: %w", attempt, repo, err)
		}
		logger.Runner.Warn("rebase conflict, invoking resolver", "task", taskID, "repo", repo, "attempt", attempt)
		var files []string
		if ce, ok := errors.AsType[*gitutil.ConflictError](err); ok {
			files = ce.ConflictedFiles
		}
		if err := r.resolveConflicts(ctx, taskID, repo, worktree, sessionID, main, files, trigger, attempt, constants.MaxRebaseRetries); err != nil {
			return conflicts, fmt.Errorf("conflict resolution failed in %s: %w", repo, err)
		}
	}
}

// landBranch moves main in one repository to the task branch, or copies the
// work back into a folder that is no repository, and adds the result to l.
func (r *Runner) landBranch(ctx context.Context, taskID uuid.UUID, b readyBranch, branchName string, l landing) error {
	t, name := r.record(taskID), filepath.Base(b.repo)
	if b.main == "" {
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
		t.note(fmt.Sprintf("The changes are in %s.", name))
		return nil
	}

	// The base alone tells the diff view that there was nothing to merge.
	l.bases[b.repo] = b.base
	if !b.ahead {
		t.note(fmt.Sprintf("%s has no changes to merge.", name))
		return nil
	}
	// The agent that resolved a conflict may have left the branch as well.
	if err := returnToBranch(ctx, b.repo, b.worktree, branchName); err != nil {
		return err
	}
	stash := lastStash(ctx, b.repo)
	if err := gitutil.FFMerge(b.repo, branchName); err != nil {
		delete(l.bases, b.repo)
		return fmt.Errorf("ff-merge %s: %w", b.repo, err)
	}
	if left := lastStash(ctx, b.repo); left != "" && left != stash {
		logger.Runner.Warn("merge: the user's uncommitted changes stay in the stash", "task", taskID, "repo", b.repo, "stash", left)
		t.event(store.EventTypeError, map[string]string{"error": fmt.Sprintf(
			"Your uncommitted changes in %s do not fit with what was merged. They are kept in git's stash. "+
				"Run `git stash show -p` in the folder to see them, and `git stash pop` to put them back.", name)})
	}
	hash, err := gitutil.GetCommitHashForRef(b.repo, b.main)
	if err != nil {
		return fmt.Errorf("read %s of %s after the merge: %w", b.main, b.repo, err)
	}
	l.hashes[b.repo] = hash
	t.note(fmt.Sprintf("Merged into %s of %s as commit %s.", b.main, name, hash[:8]))
	return nil
}

// lastStash returns the newest entry of the repository's stash, or "". A merge
// puts the user's uncommitted changes there, and git leaves them when they
// cannot be put back, which gitutil.FFMerge does not report.
func lastStash(ctx context.Context, repo string) string {
	out, err := cmdexec.Git(repo, "rev-parse", "--quiet", "--verify", "refs/stash").WithContext(ctx).Output()
	if err != nil {
		return "" // there is none
	}
	return out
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

// resolveConflicts has an agent rebase the branch and resolve the conflicts.
// Before it starts, the worktree is on the task's branch without a rebase under
// way. The agent takes a turn of the task: its output is kept with the others,
// and its tokens are booked.
func (r *Runner) resolveConflicts(
	ctx context.Context,
	taskID uuid.UUID,
	repoPath, worktreePath string,
	sessionID string,
	defBranch string,
	files []string, // those with a conflict, when git named them
	trigger ConflictResolverTrigger,
	attempt int,
	maxAttempts int,
) error {
	t := r.record(taskID)
	repoName := filepath.Base(repoPath)
	progress := func(kind store.EventType, status, key, text string) {
		data := map[string]any{
			"phase":        "conflict_resolver",
			"status":       status,
			"trigger":      string(trigger),
			"repo":         repoName,
			"attempt":      attempt,
			"max_attempts": maxAttempts,
			key:            text,
		}
		if len(files) > 0 {
			data["conflicted_files"] = files
		}
		t.event(kind, data)
	}
	task, err := t.read()
	if err != nil {
		return err
	}
	where := ""
	if len(files) > 0 {
		where = " in " + strings.Join(files, ", ")
	}
	progress(store.EventTypeSystem, "started", "result",
		fmt.Sprintf("%s conflicts with %s%s. An agent resolves it, attempt %d of %d.", repoName, defBranch, where, attempt, maxAttempts))

	prompt := r.promptsMgr.ConflictResolution(prompts.ConflictData{ContainerPath: worktreePath, DefaultBranch: defBranch})
	turn := task.Turns + 1
	res, err := r.runTaskAgent(ctx, agents.Implementation, task, prompt, runAgentOpts{
		Session: sessionID, Fresh: prompt, Activity: activityCommitMessage, Turn: turn,
		Worktrees: map[string]string{repoPath: worktreePath}, // the one with the conflict
	})
	if res != nil {
		t.saveTurn(turn, res, map[string]string{"phase": "conflict_resolver"})
		t.setTurns(turn)
	}
	if err != nil {
		progress(store.EventTypeError, "failed", "error", fmt.Sprintf("The agent could not resolve the conflict in %s: %v", repoName, err))
		return fmt.Errorf("conflict resolver: %w", err)
	}
	progress(store.EventTypeSystem, "succeeded", "result", "The agent that resolves the conflict answered: "+truncate(res.Output.Result, 500))
	return nil
}
