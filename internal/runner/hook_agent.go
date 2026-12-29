// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/store"
)

// instruction is a hook whose instruction an agent follows on all of the work of a task, in a
// turn of the task that is its own.
type instruction struct {
	taskRecord
	r     *Runner
	task  *store.Task
	hook  hooks.Hook
	turn  int
	meter *meter
}

// roleOf returns the agent for an instruction.
func roleOf(hook hooks.Hook) AgentRole {
	can := agents.CapWorkspaceRead
	if hook.Changes {
		can = agents.CapWorkspaceWrite
	}
	return AgentRole{Slug: "hook-" + hook.Of(), Title: hook.Label(), Capabilities: []string{can}, Model: hook.Model}
}

// follow has the agent work, and returns what the hook has come to. An agent that gives no
// answer has found out nothing about the work.
func (i *instruction) follow(ctx context.Context, live io.Writer) hookEnd {
	out, err := i.work(ctx)
	how, said := hooks.Passed, ""
	switch {
	case errors.Is(err, errStopped), err != nil && errors.Is(ctx.Err(), context.Canceled):
		how = hooks.Stopped
	case err != nil && ctx.Err() != nil:
		how, said = hooks.Impossible, "The agent took too long and was stopped."
	case err != nil:
		how = hooks.Impossible
		sentence, printed := failureText(err)
		said = strings.TrimSpace(sentence + "\n\n" + printed)
	default:
		said = strings.TrimSpace(out.Answer)
		if by, _ := review.Line(said); by != hooks.Passed {
			how, err = hooks.Failed, errNotPassed
		}
	}
	answer := store.HookAnswer{Turn: i.turn, Model: i.hook.Model, Outcome: how}
	if out != nil {
		answer.Model = cmp.Or(out.Model, answer.Model)
	}
	_, _ = io.WriteString(live, said) // a reader that misses it finds it with the run
	return hookEnd{store.HookEnd{Outcome: how, Outputs: []string{said}, Answers: []store.HookAnswer{answer}}, err}
}

var (
	errNotPassed = errors.New("the agent has judged that the work does not pass")
	errCut       = errors.New("the agent reached a limit before it had answered")
)

// work has the agent do its turn, which is on the record of the task like any other.
func (i *instruction) work(ctx context.Context) (*agentOutput, error) {
	turn := &agentTurn{taskRecord: i.taskRecord, r: i.r, task: i.task, role: roleOf(i.hook), activity: store.SandboxActivityHook, number: i.turn, meter: i.meter}
	defer i.setTurns(i.turn)
	return turn.ask(ctx, i.prompt(ctx))
}

// agentTurn is a turn of a task in which an agent works that only a hook has, on the record of the
// task like any other.
type agentTurn struct {
	taskRecord
	r        *Runner
	task     *store.Task
	role     AgentRole
	activity store.SandboxActivity
	on       harness.Pick // see [runAgentOpts]
	number   int
	meter    *meter

	begun   bool
	printed agentResult // in all that it was asked before
}

// ask has the agent work once. Asked again it remembers nothing, and the turn has all of it.
func (t *agentTurn) ask(ctx context.Context, prompt string) (*agentOutput, error) {
	if !t.begun {
		t.begun = true
		t.stepBegins(store.StepRun{Agent: t.role.Slug, Name: t.role.Title, Turn: t.number})
	}
	end := t.span("agent_turn", "agent_turn_"+strconv.Itoa(t.number))
	res, err := t.r.runTaskAgent(ctx, t.role, t.task, prompt, runAgentOpts{
		Activity: t.activity, Name: fmt.Sprintf("wallfacer-%s-%s-%d", t.activity, t.id.String()[:8], t.number), On: t.on,
		Turn: t.number, Worktrees: t.task.WorktreePaths, Meter: t.meter,
	})
	end()
	var out *agentOutput
	if res != nil { // a process ran
		out = res.Output
		for _, part := range []struct{ all, new *[]byte }{
			{&t.printed.RawStdout, &res.RawStdout}, {&t.printed.RawStderr, &res.RawStderr}, {&t.printed.Events, &res.Events},
		} {
			if n := len(*part.all); n > 0 && (*part.all)[n-1] != '\n' {
				*part.all = append(*part.all, '\n')
			}
			*part.all = append(*part.all, *part.new...)
		}
		t.saveTurn(t.number, &t.printed, nil)
	}
	if err == nil && cut(out) {
		err = errCut
	}
	how := store.StepFailed
	switch {
	case errors.Is(err, errStopped), err != nil && ctx.Err() != nil:
		how = store.StepStopped
	case err == nil:
		how = store.StepDone
	}
	t.stepEnds(t.number, how)
	return out, err
}

func (i *instruction) prompt(ctx context.Context) string {
	d := prompts.HookData{
		Ask: i.hook.Ask, Changes: i.hook.Changes, Judge: howToJudge,
		Task: i.store.FilesOf(i.id).Tell(i.task.Prompt, i.task.Files), Criteria: strings.TrimSpace(i.task.Criteria),
		Diff: SayChanges(ctx, i.task),
	}
	if i.task.Result != nil {
		d.Report = strings.TrimSpace(*i.task.Result)
	}
	if file := filepath.Join(i.r.folderOf(i.id).evidence(), evidence.FileName); onDisk(file) {
		d.Evidence = file
	}
	return prompts.Default.Hook(d)
}

// howToPutRight is what an agent hears of an instruction or a review by which its work does not
// pass.
func (f taskFolder) howToPutRight(hook hooks.Hook, end hookEnd) string {
	if end.Verdict != nil {
		return "Another agent has reviewed your work, and it does not pass:\n\n" + end.Verdict.Against()
	}
	answer := end.output()
	said, all := lastPart(answer, constants.HookOutputLimit), ""
	if said != answer {
		all = f.whereAllIs(hook, answer)
	}
	return fmt.Sprintf("The agent %q has judged the work, and it does not pass.%s\n\n%s", hook.Label(), all, said)
}

// asItWas is what the working copies of a task had before an agent that only reads began.
type asItWas struct {
	copies  map[string]string // by folder
	files   trees
	commits map[string]string // the last one of each copy, by folder
}

func lookBefore(ctx context.Context, copies map[string]string, files trees) (asItWas, error) {
	if files == nil {
		return asItWas{}, errors.New("git cannot read the files of the task")
	}
	was := asItWas{copies: copies, files: files, commits: map[string]string{}}
	for folder, dir := range copies {
		commit, err := gitref.Tip(ctx, dir, "HEAD")
		if err != nil {
			return was, err
		}
		was.commits[folder] = commit
	}
	return was, nil
}

// putBack undoes what an agent has changed that should only read. Its harness was told so, and
// some let it write all the same.
func (was asItWas) putBack(ctx context.Context) error {
	for folder, dir := range was.copies {
		commit, err := gitref.Tip(ctx, dir, "HEAD")
		if err != nil {
			return err
		}
		now := readTrees(ctx, map[string]string{folder: dir})
		if now == nil {
			return errors.New("git cannot read the files any more")
		}
		if commit == was.commits[folder] && maps.Equal(now, trees{folder: was.files[folder]}) {
			continue
		}
		logger.Runner.Warn("an agent has changed files that it should only read; they are put back", "worktree", dir)
		if err := putFilesBack(ctx, dir, was.commits[folder], was.files[folder]); err != nil {
			return err
		}
	}
	return nil
}

// putFilesBack gives a worktree the last commit and the files that it had.
func putFilesBack(ctx context.Context, dir, commit, tree string) error {
	if err := dropChanges(ctx, dir, commit); err != nil {
		return err
	}
	for _, args := range [][]string{{"read-tree", "-m", "-u", "HEAD", tree}, {"reset", "-q"}} {
		if out, err := cmdexec.Git(dir, args...).WithContext(ctx).Combined(); err != nil {
			return gitFailure("git "+args[0], dir, err, out)
		}
	}
	return nil
}
