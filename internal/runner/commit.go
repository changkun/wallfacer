// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// errNoMessage is a commit for which the agent has written no message.
var errNoMessage = errors.New("commit message generation failed")

// commit commits the changes in the worktrees of a task that lands. It needs no
// turn, because nothing outside the worktrees is touched.
func (l *landing) commit(ctx context.Context, task *store.Task, shares []*share) error {
	worktrees := map[string]string{}
	for _, p := range shares {
		if !p.landed {
			worktrees[p.folder] = p.worktree
		}
	}
	if len(worktrees) == 0 {
		return nil
	}
	if _, _, err := l.r.EnsureTaskWorktrees(l.id, worktrees, task.BranchName); errors.Is(err, errWorkLost) {
		return forPerson(store.ProblemLost, err, "The working copy of this task no longer exists. Retry the task to redo the work.")
	} else if err != nil {
		return err
	}
	for _, p := range shares {
		if err := l.putInOrder(ctx, task, p); err != nil {
			return err
		}
	}
	err := l.r.commitWorktrees(ctx, task, worktrees, task.Landing.Message)
	if errors.Is(err, errNoMessage) {
		return forPerson(store.ProblemMessage, err, "No commit message could be generated. Write one, then %s.", l.mergeAgain())
	}
	if refused, ok := errors.AsType[*commitRefused](err); ok {
		return forPerson(store.ProblemCommit, refused.err, "Git rejected the commit in %s.", filepath.Base(refused.repo))
	}
	if err != nil {
		return err
	}
	return l.r.captureTaskCommits(ctx, l.id, task.Turns)
}

// putInOrder readies a worktree for its commit.
func (l *landing) putInOrder(ctx context.Context, task *store.Task, p *share) error {
	if p.landed {
		return nil
	}
	if err := l.r.refreshCopy(l.taskRecord, task, p.folder); err != nil {
		return err
	}
	copied := l.r.place.Copy(p.folder, p.worktree)
	// The step at which a server has stopped in this landing, or empty.
	if before := task.Landing.Step; before != "" && before != store.StepCommit {
		// All of the work was committed by then. What is there besides is half a
		// rebase of the landing or what the check was writing.
		if err := copied.Abandon(ctx); err != nil {
			return err
		}
		return copied.PutBack(ctx, "HEAD", "")
	}
	return l.sentBack(copied.Whole(ctx), p, "")
}

// sentBack has the agent of a landing put right what keeps a commit from having all of its work.
// Any other error stays what it is.
func (l *landing) sentBack(err error, p *share, branch string) error {
	text, note := whatToFinish(err, p.worktree, p.name(), branch)
	if text == "" {
		return err
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict,
		Text: "Your work was accepted, but " + text, note: note,
	}
}

// whatToFinish says to the agent of a task what in its working copy keeps a commit from having all
// of its work, as the rest of a sentence, and to its person what the agent has left there. Both
// are empty when it is not up to the agent.
func whatToFinish(err error, worktree, name, branch string) (text, note string) {
	if half, ok := errors.AsType[*place.Unfinished](err); ok {
		return fmt.Sprintf("`git %[1]s` is not finished in %[2]s. Finish it, or take it back with `git %[1]s --abort`, "+
				"so that your branch has all of your work.", half.Command, worktree),
			fmt.Sprintf("The agent has left an unfinished git %s in %s.", half.Command, name)
	}
	if own, ok := errors.AsType[*place.Nested](err); ok {
		return fmt.Sprintf("there are git repositories inside %s that you have made: %s. "+
				"The commit would not have the files in them. If they belong to your work, remove the `.git` of each. If not, delete them or have git ignore them.",
				worktree, strings.Join(own.Inside, ", ")),
			fmt.Sprintf("The agent has left repositories of their own in %s: %s.", name, few(own.Inside))
	}
	if errors.Is(err, place.ErrLeftBranch) {
		return fmt.Sprintf("%s is not on the branch %s, and that branch has commits which your working copy does not have. "+
				"Only this branch is merged. Bring all of your work onto it and check it out.", worktree, branch),
			fmt.Sprintf("The agent has left the branch of the task in %s.", name)
	}
	return "", ""
}

// commits counts commits in a sentence.
func commits(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}

// pending is a working copy whose changes are ready for a commit.
type pending struct {
	repo, worktree string
	stat           string // what has changed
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
		errs = append(errs, r.checkWorktree(ctx, repo, worktrees[repo]))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}

	var changes []pending
	for _, repo := range repos {
		stat, err := r.place.Copy(repo, worktrees[repo]).Pending(ctx)
		if err != nil {
			errs = append(errs, err)
		} else if stat != "" {
			changes = append(changes, pending{repo, worktrees[repo], stat})
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("staging failed: %w", err)
	}
	if len(changes) == 0 {
		return nil
	}

	if msg == "" {
		var err error
		stats, logs := r.describeChanges(ctx, changes)
		if msg, err = r.generateCommitMessage(ctx, task, stats, logs); err != nil {
			return err
		}
	}
	// The message is shown beside the commit, which carries it anyway.
	if err := r.taskStore(task.ID).UpdateTaskCommitMessage(context.WithoutCancel(ctx), task.ID, msg); err != nil {
		logger.Runner.Warn("save commit message", "task", task.ID, "error", err)
	}

	for _, c := range changes {
		if err := r.place.Copy(c.repo, c.worktree).Save(ctx, msg, true); err != nil {
			return &commitRefused{c.repo, err}
		}
	}
	return nil
}

// An unready is work that cannot be committed before its agent has done something.
type unready struct {
	text string // for the agent, as the rest of a sentence
	note string // for the person
}

func (e *unready) Error() string { return e.note }

// longestRefusal is how much of what git has printed goes to an agent, in bytes.
const longestRefusal = 4 << 10

// commitAll commits all that is in the working copies of a task, on its branch. An agent writes the
// message when there is none. The error is an [*unready] when the agent of the task has to do
// something first. The caller holds the lock of the copies.
func (r *Runner) commitAll(ctx context.Context, task *store.Task, msg string) error {
	copies := task.WorktreePaths
	for _, folder := range slices.Sorted(maps.Keys(copies)) {
		dir := copies[folder]
		copied := r.place.Copy(folder, dir)
		err := copied.Whole(ctx)
		if err == nil {
			err = copied.ReturnTo(ctx, task.BranchName)
		}
		if text, note := whatToFinish(err, dir, filepath.Base(folder), task.BranchName); text != "" {
			return &unready{text, note}
		}
		if err != nil {
			return err
		}
	}
	err := r.commitWorktrees(ctx, task, copies, msg)
	if errors.Is(err, errNoMessage) {
		err = r.commitWorktrees(ctx, task, copies, task.Label())
	}
	if refused, ok := errors.AsType[*commitRefused](err); ok {
		return &unready{
			text: fmt.Sprintf("git rejects the commit in %s:\n\n%s\n\nPut this right.", copies[refused.repo], lastPart(refused.err.Error(), longestRefusal)),
			note: fmt.Sprintf("Git rejected the commit in %s.", filepath.Base(refused.repo)),
		}
	}
	if err != nil {
		return fmt.Errorf("commit the work: %w", err)
	}
	return r.captureTaskCommits(ctx, task.ID, task.Turns)
}

// checkWorktree reports a working copy that is not there, or that has lost its repository.
func (r *Runner) checkWorktree(ctx context.Context, repo, worktree string) error {
	switch r.place.Copy(repo, worktree).Stands(ctx) {
	case place.InOrder:
		return nil
	case place.Damaged:
		return fmt.Errorf("the worktree of %s is no longer linked to its repository: %s", repo, worktree)
	default:
		return fmt.Errorf("the worktree of %s is missing: %s", repo, worktree)
	}
}

// describeChanges joins the diff stats and the recent subjects of all changes,
// each under its repository when there are several.
func (r *Runner) describeChanges(ctx context.Context, changes []pending) (stats, logs string) {
	var s, l strings.Builder
	for _, c := range changes {
		if len(changes) > 1 {
			s.WriteString("Repository: " + c.repo + "\n")
			l.WriteString("Repository: " + c.repo + "\n")
		}
		s.WriteString(c.stat + "\n")
		// It only shows the agent how the messages look here.
		recent, _ := r.place.Repository(c.worktree).Log(ctx, place.Which{Most: 5})
		for _, commit := range recent {
			l.WriteString(commit.Subject + "\n")
		}
	}
	return s.String(), l.String()
}

// GenerateCommitMessage has an agent write the message for a change that belongs to no
// task, such as one of a chat. For a task there is generateCommitMessage.
func (r *Runner) GenerateCommitMessage(ctx context.Context, job Job, data prompts.CommitData) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, constants.CommitMessageAgentTimeout)
	defer cancel()
	run := job.run("commit-message", activityCommitMessage)
	run.prompt, run.need = r.promptsMgr.CommitMessage(data), needOf(agents.CommitMessage, nil)
	out, err := r.ask(ctx, r.settings().ChoiceFor(activityCommitMessage), run)
	if err != nil {
		return "", err
	}
	return commitMessageIn(out.Answer)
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
// trimmed. Git takes everything up to the first empty line for the subject, so
// there is always one after the first line.
func sanitizeCommitMessage(raw string) string {
	msg := strings.TrimSpace(raw)
	if block, ok := extractFencedBlock(msg); ok {
		msg = strings.TrimSpace(block)
	}
	// Strip wrapping inline-code backticks only from a single-line message; a
	// multi-line body may legitimately contain a fenced snippet ending in ```.
	if !strings.Contains(msg, "\n") {
		return strings.TrimSpace(strings.Trim(msg, "`"))
	}
	subject, body, _ := strings.Cut(msg, "\n")
	return strings.TrimRight(subject, " \t\r") + "\n\n" + strings.TrimLeft(body, "\r\n")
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
	data := prompts.CommitData{Prompt: task.Prompt, DiffStat: diffStat, RecentLog: recentLog}
	if task.Result != nil {
		data.Report = strings.TrimSpace(*task.Result)
	}
	res, err := r.runAgent(ctx, agents.CommitMessage, task, r.promptsMgr.CommitMessage(data), runAgentOpts{})
	if err != nil {
		logger.Runner.Warn("commit message generation failed", "task", task.ID, "error", err)
		return "", fmt.Errorf("%w: %w", errNoMessage, err)
	}
	return res.Parsed.(string), nil //nolint:errcheck // parseCommitMessage returns nothing else
}
