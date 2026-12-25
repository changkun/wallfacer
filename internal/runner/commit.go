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

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// errNoMessage is a commit for which the agent has written no message.
var errNoMessage = errors.New("commit message generation failed")

// commit commits the changes in the worktrees of a task that lands. It needs no
// turn, because nothing outside the worktrees is touched.
func (l *landing) commit(ctx context.Context, task *store.Task, parts []*part) error {
	worktrees := map[string]string{}
	for _, p := range parts {
		if !p.landed {
			worktrees[p.folder] = p.worktree
		}
	}
	if len(worktrees) == 0 {
		return nil
	}
	if _, _, err := l.r.EnsureTaskWorktrees(l.id, worktrees, task.BranchName); errors.Is(err, errWorkLost) {
		return forPerson(store.ProblemLost, err, "The working copy of the task is gone, so there is nothing that could land. Retry the task to do the work again.")
	} else if err != nil {
		return err
	}
	for _, p := range parts {
		if err := l.putInOrder(ctx, p, task.Landing.Step); err != nil {
			return err
		}
	}
	err := l.r.commitWorktrees(ctx, task, worktrees, task.Landing.Message)
	if errors.Is(err, errNoMessage) {
		return forPerson(store.ProblemMessage, err, "The agent could not write a commit message. Write one, then accept the work again.")
	}
	if refused, ok := errors.AsType[*commitRefused](err); ok {
		return forPerson(store.ProblemCommit, refused.err, "Git does not take the commit in %s.", filepath.Base(refused.repo))
	}
	if err != nil {
		return err
	}
	return l.r.captureTaskCommits(ctx, l.id, task.Turns)
}

// putInOrder readies a worktree for its commit. before is the step at which a
// server has stopped in this landing, or empty.
func (l *landing) putInOrder(ctx context.Context, p *part, before store.LandingStep) error {
	if p.landed {
		return nil
	}
	if before != "" {
		if err := gitbranch.Unlock(ctx, p.worktree); err != nil {
			return err
		}
	}
	if before != "" && before != store.StepCommit {
		// All of the work was committed by then. What is there besides is half a
		// rebase of the landing or what the check was writing.
		if err := gitbranch.Abandon(ctx, p.worktree); err != nil {
			return err
		}
		return dropChanges(ctx, p.worktree, "HEAD")
	}
	command, err := gitbranch.Unfinished(ctx, p.worktree)
	if err != nil || command == "" {
		return err
	}
	return &toAgent{
		Message: store.Message{
			From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict,
			Text: fmt.Sprintf("Your work was accepted, but `git %[1]s` is not finished in %[2]s. Finish it, or take it back with `git %[1]s --abort`, "+
				"so that your branch has all of your work.", command, p.worktree),
		},
		note: fmt.Sprintf("The agent has left an unfinished git %s in %s.", command, p.name()),
	}
}

// dropChanges removes everything from a worktree that is not in a commit, except
// what git ignores.
func dropChanges(ctx context.Context, worktree, commit string) error {
	for _, args := range [][]string{{"reset", "-q", "--hard", commit}, {"clean", "-fdq"}} {
		if out, err := cmdexec.Git(worktree, args...).WithContext(ctx).Combined(); err != nil {
			return gitFailure("git "+args[0], worktree, err, out)
		}
	}
	return nil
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

// commitRefused is a commit that git does not make, such as when a hook of the
// person fails.
type commitRefused struct {
	repo string
	err  error
}

func (e *commitRefused) Error() string { return e.err.Error() }
func (e *commitRefused) Unwrap() error { return e.err }

// commitWorktrees commits the uncommitted changes of every worktree under one
// message, which an agent writes unless there is one. Nothing is committed
// anywhere before every worktree is checked and staged, and the message exists.
func (r *Runner) commitWorktrees(ctx context.Context, task *store.Task, worktrees map[string]string, msg string) error {
	repos := slices.Sorted(maps.Keys(worktrees))
	var errs []error
	for _, repo := range repos {
		errs = append(errs, checkWorktree(repo, worktrees[repo]))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}

	var staged []stagedChange
	for _, repo := range repos {
		change, err := stageWorktree(ctx, repo, worktrees[repo])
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

	if msg == "" {
		var err error
		stats, logs := describeChanges(staged)
		if msg, err = r.generateCommitMessage(ctx, task, stats, logs); err != nil {
			return err
		}
	}
	// The message is shown beside the commit, which carries it anyway.
	if err := r.taskStore(task.ID).UpdateTaskCommitMessage(context.WithoutCancel(ctx), task.ID, msg); err != nil {
		logger.Runner.Warn("save commit message", "task", task.ID, "error", err)
	}

	// An agent may have set another identity in the worktree's own config.
	identity := gitutil.GlobalIdentityOverrides(ctx)
	for _, c := range staged {
		args := append(append([]string{"-C", c.worktree}, identity...), "commit", "-m", msg)
		if out, err := cmdexec.New("git", args...).WithContext(ctx).Combined(); err != nil {
			return &commitRefused{c.repo, gitFailure("git commit", c.repo, err, out)}
		}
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

// generateCommitMessage has an agent write the commit message for the changes of
// a task, in the style of the recent commits.
func (r *Runner) generateCommitMessage(ctx context.Context, task *store.Task, diffStat, recentLog string) (string, error) {
	// runAgent runs the role in-process when the task's harness is in-process
	// (topos), so such a task gets a real message as well.
	res, err := r.runAgent(ctx, agents.CommitMessage, task, r.promptsMgr.CommitMessage(prompts.CommitData{
		Prompt: task.Prompt, DiffStat: diffStat, RecentLog: recentLog,
	}), runAgentOpts{})
	if err != nil {
		logger.Runner.Warn("commit message generation failed", "task", task.ID, "error", err)
		return "", fmt.Errorf("%w: %w", errNoMessage, err)
	}
	return res.Parsed.(string), nil //nolint:errcheck // parseCommitMessage returns nothing else
}

// errLeftBranch is a worktree whose agent has left the branch of the task, and
// commits on it that the worktree does not have.
var errLeftBranch = errors.New("the worktree has left its branch, which has other commits")

// returnToBranch puts the task's branch on the commit the worktree is at. An
// agent may have left it for a branch of its own or for none, and only the
// task's branch is merged. A branch with commits that the worktree does not
// have is left alone.
func returnToBranch(ctx context.Context, repo, worktree, branch string) error {
	if current, err := cmdexec.Git(worktree, "symbolic-ref", "--short", "HEAD").WithContext(ctx).Output(); err == nil && current == branch {
		return nil
	}
	if err := cmdexec.Git(worktree, "merge-base", "--is-ancestor", branch, "HEAD").WithContext(ctx).Run(); err != nil {
		return fmt.Errorf("%w: %s in %s", errLeftBranch, branch, repo)
	}
	if out, err := cmdexec.Git(worktree, "checkout", "-B", branch).WithContext(ctx).Combined(); err != nil {
		return gitFailure("git checkout -B "+branch, repo, err, out)
	}
	return nil
}
