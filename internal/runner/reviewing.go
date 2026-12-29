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
	"slices"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/store"
)

// judges returns the methods of review. Nothing else knows them by name.
func judges(words *prompts.Manager) map[hooks.Method]review.Judge {
	return map[hooks.Method]review.Judge{
		hooks.OneReviewer: review.ByVote(words.Review),
		hooks.Consensus:   review.ByVote(words.Review),
		hooks.Debate:      adversarial.Debate,
	}
}

// reviewers are the agents of a review of the work on a task. Each has a turn of the task that is
// its own.
type reviewers struct {
	taskRecord
	r     *Runner
	task  *store.Task
	turns []*agentTurn

	mu      sync.Mutex
	last    int  // who was asked last
	stopped bool // somebody has ended one of them
}

// review has agents judge the work on a task as a hook has it, in the turns after first. What they
// change in the files is undone. The error is about what is around the review.
func (r *Runner) review(ctx context.Context, t taskRecord, task *store.Task, hook hooks.Hook, first int, m *meter) (hookEnd, error) {
	run := hookRunOf(hook, hooks.Landing, "", readTrees(ctx, task.WorktreePaths))
	was, err := lookBefore(ctx, task.WorktreePaths, run.Trees)
	if err != nil {
		return hookEnd{}, err
	}
	run.Method = hook.Review
	by := r.reviewersOf(t, task, hook, first, m)
	for _, turn := range by.turns {
		run.Answers = append(run.Answers, store.HookAnswer{Turn: turn.number, Model: turn.on.Model})
	}
	t.setTurns(first + len(by.turns) - 1)
	end, err := r.keepHook(t, run, func(live io.Writer) hookEnd {
		end := by.judge(ctx, hook, run)
		_, _ = io.WriteString(live, end.output()) // a reader that misses it finds it with the run
		return end
	})
	return end, errors.Join(err, was.putBack(t.ctx))
}

// reviewBy returns the review of a task by a method, as its repositories or its workspace have it
// set. A file that the person has not answered to has no say in it.
func (r *Runner) reviewBy(ctx context.Context, task *store.Task, method hooks.Method) (hooks.Hook, error) {
	h := r.homeOf(task.ID)
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		of, err := r.hooksFor(ctx, h, task, folder, hooks.Landing)
		if _, held := errors.AsType[*hookfile.Held](err); held {
			of = r.choicesOf(h).Hooks[hooks.Landing]
		} else if err != nil {
			return hooks.Hook{}, err
		}
		if hook, has := hooks.ReviewIn(of); has && hook.Review == method {
			return hook, nil
		}
	}
	return hooks.Hook{Review: method}, nil
}

func (r *Runner) reviewersOf(t taskRecord, task *store.Task, hook hooks.Hook, first int, m *meter) *reviewers {
	by := &reviewers{taskRecord: t, r: r, task: task}
	role := AgentRole{Slug: "hook-" + hook.Of(), Title: hook.Label(), Capabilities: []string{agents.CapWorkspaceRead}}
	picks := r.seats(task, hook, needOf(role))
	for seat, on := range picks {
		if len(picks) > 1 {
			role.Title = fmt.Sprintf("%s %d", hook.Label(), seat+1)
		}
		by.turns = append(by.turns, &agentTurn{
			taskRecord: t, r: r, task: task, role: role, activity: store.SandboxActivityReview, on: on, number: first + seat, meter: m,
		})
	}
	return by
}

// seats returns what each reviewer runs on: the model that was chosen for it, or the one for
// reviews in the settings. Of several reviewers those without a model are spread over the accounts
// that are ready, beginning with one that has not done the work: other models see other faults.
func (r *Runner) seats(task *store.Task, hook hooks.Hook, need harness.Need) []harness.Pick {
	computer, settings := r.computerFor(task), r.settings()
	used := map[account.ID]int{}
	models := hook.Seats()
	picks := make([]harness.Pick, len(models))
	var open []int
	pick := func(seat int, chosen harness.Choice) {
		picks[seat], _ = computer.For(chosen, need) // when it is not ready, its program says why
		used[picks[seat].Harness.Provider().Account]++
	}
	ofSettings := slices.Index(models, "")
	for seat, chosen := range models {
		if seat == ofSettings {
			chosen = settings.ReviewModel
		}
		if chosen == "" && len(picks) > 1 {
			open = append(open, seat)
			continue
		}
		pick(seat, harness.Choice{Model: chosen})
	}
	did := r.authorOf(task).Harness.Provider().Account
	for _, seat := range open {
		var next harness.Choice
		least := -1
		for _, p := range harness.Providers() {
			chosen := harness.Choice{Model: string(p.Account)}
			if _, other := computer.Instead(chosen); other {
				continue
			}
			if _, err := computer.For(chosen, need); err != nil {
				continue
			}
			has := 2 * used[p.Account]
			if p.Account == did {
				has++
			}
			if least < 0 || has < least {
				next, least = chosen, has
			}
		}
		pick(seat, next)
	}
	return picks
}

// authorOf returns what did the work on a task.
func (r *Runner) authorOf(task *store.Task) harness.Pick {
	if task.Environment != nil && task.Environment.Sandbox.IsValid() {
		return harness.Pick{Harness: task.Environment.Sandbox, Model: task.Environment.ModelName}
	}
	on, _ := r.computerFor(task).For(cmp.Or(ownChoice(task), r.settings().ChoiceFor(activityImplementation)), harness.Need{Works: true})
	return on
}

func (v *reviewers) judge(ctx context.Context, hook hooks.Hook, run store.HookRun) hookEnd {
	judge, ok := judges(v.r.promptsMgr)[hook.Review]
	var found review.Verdict
	err := fmt.Errorf("there is no method %q", hook.Review)
	if ok {
		found, err = judge(ctx, hook, v.work(ctx, run.Trees), v)
	}
	if v.stopped || errors.Is(ctx.Err(), context.Canceled) {
		return hookEnd{store.HookEnd{Outcome: hooks.Stopped, Answers: run.Answers}, errStopped}
	}
	if err != nil {
		found = review.Verdict{Outcome: hooks.Impossible}
		for _, a := range run.Answers {
			found.Votes = append(found.Votes, review.Vote{Model: a.Model, Outcome: hooks.Impossible, Says: review.Sentence(v.why(ctx, err))})
		}
	}
	end := hookEnd{HookEnd: store.HookEnd{Outcome: found.Outcome, Verdict: &found}}
	for seat, vote := range found.Votes {
		end.Outputs = append(end.Outputs, vote.String())
		end.Answers = append(end.Answers, store.HookAnswer{Turn: v.turns[seat].number, Model: vote.Model, Outcome: vote.Outcome})
	}
	if found.Outcome != hooks.Passed {
		end.err = cmp.Or(err, errNotPassed)
	}
	return end
}

// work is what the reviewers get to know.
func (v *reviewers) work(ctx context.Context, files trees) review.Work {
	w := review.Work{
		Task: v.store.FilesOf(v.id).Tell(v.task.Prompt, v.task.Files), Criteria: strings.TrimSpace(v.task.Criteria), Requirements: v.requirements(),
		Dir: v.dir(), Changes: sayChanges(ctx, v.task),
		Patch: func(ctx context.Context) (string, error) { return patchOf(ctx, v.task, files) },
	}
	if v.task.Result != nil {
		w.Report = strings.TrimSpace(*v.task.Result)
	}
	if file := filepath.Join(v.r.folderOf(v.id).evidence(), evidence.FileName); onDisk(file) {
		w.Evidence = file
	}
	return w
}

func (v *reviewers) dir() string { return v.r.homeOf(v.id).workDir(v.task.WorktreePaths) }

// requirements are those that the task was given, and those that its agents have found in it.
func (v *reviewers) requirements() (all []string) {
	shown, err := v.store.Evidence(v.id)
	v.check("the evidence of a task", err)
	for _, e := range evidence.Carry(shown, v.task.Given()) {
		all = append(all, e.Says)
	}
	return all
}

// patchOf returns what a task has changed, up to the given files.
func patchOf(ctx context.Context, task *store.Task, files trees) (string, error) {
	var all []string
	for _, folder := range slices.Sorted(maps.Keys(files)) {
		base, err := WorkBegins(ctx, task, folder)
		if err != nil {
			return "", err
		}
		out, err := cmdexec.Git(task.WorktreePaths[folder], gitpatch.Args("diff", base, files[folder], "--")...).WithContext(ctx).OutputBytes()
		if err != nil {
			return "", fmt.Errorf("read the changes of %s: %w", folder, err)
		}
		if len(files) > 1 {
			all = append(all, "# "+filepath.Base(folder))
		}
		all = append(all, string(out))
	}
	return strings.Join(all, "\n"), nil
}

// Seats implements [review.Agents].
func (v *reviewers) Seats() int { return len(v.turns) }

// Review implements [review.Agents].
func (v *reviewers) Review(ctx context.Context, seat int, prompt string) (review.Answer, error) {
	v.mu.Lock()
	v.last = seat
	v.mu.Unlock()
	turn := v.turns[seat]
	out, err := turn.ask(ctx, prompt)
	answer := v.said(ctx, out, err)
	answer.Model = cmp.Or(answer.Model, turn.on.Model, turn.on.Harness.Provider().Label)
	if err != nil {
		return answer, errors.New(v.why(ctx, err))
	}
	return answer, nil
}

// Defend implements [review.Agents].
func (v *reviewers) Defend(ctx context.Context, prompt func(knows bool) string) (review.Answer, error) {
	on, session := v.r.authorOf(v.task), ""
	if h, ok := harness.Lookup(on.Harness); ok && h.Can().Fork && v.task.SessionID != nil && v.r.computerFor(v.task).Allows(on) == nil {
		session = *v.task.SessionID
	}
	v.mu.Lock()
	turn := v.turns[v.last].number
	v.mu.Unlock()
	out, err := v.r.ask(ctx, harness.Choice{Harness: on.Harness, Model: on.Model}, agentRun{
		role: "review", prompt: prompt(session != ""), session: session, fork: session != "", reads: true,
		dir: v.dir(), folders: v.task.Folders(v.r.homeOf(v.id).folders), alone: true, need: harness.Need{Turns: true},
		labels: map[string]string{"wallfacer.task.activity": string(store.SandboxActivityReview), "wallfacer.task.id": v.id.String()},
	})
	if out != nil {
		v.r.recordUsage(v.id, store.SandboxActivityReview, turn, out)
	}
	return v.said(ctx, out, err), err
}

func (v *reviewers) said(ctx context.Context, out *agentOutput, err error) (a review.Answer) {
	if errors.Is(err, errStopped) && ctx.Err() == nil {
		v.mu.Lock()
		v.stopped = true
		v.mu.Unlock()
	}
	if out != nil {
		a = review.Answer{Text: strings.TrimSpace(out.Answer), Model: out.Model, Usage: out.Usage}
	}
	return a
}

// why is the error of an agent as a sentence for the person.
func (v *reviewers) why(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "The reviewer took too long and was stopped."
	}
	text, _ := failureText(err)
	return text
}
