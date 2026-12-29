// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/marked"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// mostPlans is how many files in a row an agent writes that cannot be used, before its person
	// has to look.
	mostPlans = 3
	// mostPlanFile is how many bytes of such a file are read. It has room for the longest parts.
	mostPlanFile = 1 << 20
)

// maySplit reports whether the agent of a task can have others do parts of its work.
func (x *taskRun) maySplit() bool {
	return !x.task.IsPart() && x.flow.Dynamic && len(x.flow.Steps) == 1 && x.r.rulesOf(x.task).May(rules.Start)
}

// planRefused is a run whose agent has not come to a plan that can be used.
type planRefused struct{ last string }

func (e *planRefused) Error() string { return "the agent has written no plan that can be used" }

// split has other agents do parts of the work when the agent of the task has asked for that at the
// end of its turn. What the agent has changed is committed for them first, also when it leaves
// earlier parts open and asks for no others. An agent whose plan or commit cannot be used is told
// why and works again, as part of the same run.
//
// The task is not finished as long as open is set.
func (x *taskRun) split(ctx context.Context) (open bool, err error) {
	for try := 1; ; try++ {
		wrong, err := x.takePlan(ctx)
		if err != nil {
			return false, err
		}
		if wrong == "" {
			return x.hasOpenParts(), nil
		}
		if try == mostPlans {
			return false, &planRefused{wrong}
		}
		lead, err := x.worker(x.flow.Steps[0])
		if err != nil {
			return false, err
		}
		if _, err := x.untilAnswered(ctx, lead, "", wrong, paragraphs(lead.fresh, sayLastTurn(x.result), wrong)); err != nil {
			return false, err
		}
	}
}

// hasOpenParts reports whether parts of the task are not over.
func (x *taskRun) hasOpenParts() bool {
	task, err := x.read()
	x.check("the parts of a task", err)
	return err == nil && task.Parts.Open() > 0
}

// takePlan does what the plan in the folder of the task asks for. wrong is what its agent has to
// put right before that is possible. A plan that is refused goes; one that only waits for a commit
// stays.
func (x *taskRun) takePlan(ctx context.Context) (wrong string, err error) {
	task, err := x.read()
	if err != nil {
		return "", err
	}
	content, found, err := x.readPlan()
	if err != nil {
		return x.refuse("The file cannot be read: " + err.Error()), nil
	}
	if !found && task.Parts.Open() == 0 {
		return "", nil
	}
	var plan parts.Plan
	if found {
		var mistakes []string
		if plan, mistakes = parts.Take(content, x.asLead()); len(mistakes) == 0 {
			mistakes = changing(plan)
		}
		if len(mistakes) > 0 {
			return x.refuse(mistakes...), nil
		}
	}
	if wrong, err = x.commitForParts(ctx, task); wrong != "" || err != nil || !found {
		return wrong, err
	}
	split, cancelled := x.changeOf(task, plan)
	if err := x.store.SplitWork(x.ctx, x.id, split); err != nil {
		return "", fmt.Errorf("split the work: %w", err)
	}
	x.removePlan() // read again after a crash, it changes nothing
	for _, part := range cancelled {
		x.r.StopAgents(part.ID)
		x.r.CleanupWorktrees(part.ID, part.WorktreePaths, part.BranchName)
	}
	return "", nil
}

// changing refuses the parts that change files, which nothing merges yet: step 3 of
// specs/shared/workflows-by-agents.md takes this out.
func changing(plan parts.Plan) (mistakes []string) {
	for _, p := range plan.Parts {
		if !p.Reads {
			mistakes = append(mistakes, fmt.Sprintf("%q changes files. A part can only read.", p.Name))
		}
	}
	return mistakes
}

func (x *taskRun) plan() string { return x.r.folderOf(x.id).parts().plan() }

func (x *taskRun) readPlan() (content string, found bool, err error) {
	read, err := readFileIn(filepath.Dir(x.plan()), parts.FileName, mostPlanFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	return string(read), err == nil, err
}

func (x *taskRun) removePlan() {
	if err := os.Remove(x.plan()); err != nil {
		logger.Runner.Warn("a plan that was read stays in the folder of its task", "task", x.id, "error", err)
	}
}

// refuse drops a plan and says why.
func (x *taskRun) refuse(mistakes ...string) string {
	x.removePlan()
	x.note("The plan of the agent was not used:\n\n- " + strings.Join(mistakes, "\n- "))
	return fmt.Sprintf("Your plan cannot be used, and nothing of it was done:\n\n- %s\n\nWrite all of it again to %s, or do the work yourself and end your turn without it.",
		strings.Join(mistakes, "\n- "), x.plan())
}

// partPlan takes the plan out of an answer and puts it where an agent writes it that can.
func (x *taskRun) partPlan(answer string) (rest string) {
	if !x.maySplit() && !x.task.IsPart() {
		return answer // nobody has told its agent what this line means
	}
	rest, plan, found := marked.Take(answer, parts.Mark)
	if !found {
		return answer
	}
	if err := errors.Join(x.r.folderOf(x.id).parts().make(), wholefile.Write(x.plan(), []byte(plan), 0o644)); err != nil {
		logger.Runner.Warn("a plan stays in the answer of an agent", "task", x.id, "error", err)
		return answer
	}
	return rest
}

// openParts makes the folder in which the agent leaves its plan. Without it, the agent can still
// write the plan at the end of its answer.
func (x *taskRun) openParts() {
	if !x.maySplit() {
		return
	}
	if err := x.r.folderOf(x.id).parts().make(); err != nil {
		logger.Runner.Warn("an agent has no folder for its plan", "task", x.id, "error", err)
	}
}

// asLead says what a plan of this agent can ask for.
func (x *taskRun) asLead() parts.Lead {
	lead := parts.Lead{IsPart: x.task.IsPart(), Alone: !x.maySplit()}
	if lead.IsPart || lead.Alone {
		return lead
	}
	all := x.store.PartsOf(x.ctx, x.id)
	names := partNames(all)
	for i := range all {
		lead.Parts = append(lead.Parts, parts.Present{Part: partOf(&all[i], names), State: stateOf(x.store, &all[i])})
	}
	for _, step := range x.flow.Steps {
		role, _ := x.r.agents.get().Get(step.AgentSlug) // one that is gone has ended the run by now
		binding := bindingFor(role)
		lead.Agents = append(lead.Agents, parts.Agent{Name: step.AgentSlug, Reads: !binding.Workspace || binding.ReadsOnly})
	}
	lead.Methods = []string{string(hooks.OneReviewer), string(hooks.Consensus), string(hooks.Debate)}
	if runtime.GOOS == "windows" {
		lead.NotHere = []string{string(hooks.Debate)}
	}
	return lead
}

// partOf returns a part as its lead has written it.
func partOf(t *store.Task, names map[string]string) parts.Part {
	p := parts.Part{Name: t.Part.Name, Do: t.Prompt, Done: evidence.Given(t.Criteria, ""), Reads: t.Part.Reads, Review: string(t.Part.Review)}
	for _, id := range t.DependsOn {
		p.After = append(p.After, names[id])
	}
	if t.Part.Small {
		p.Size = parts.Small
	}
	p.Agent, _ = flow.AgentOf(t.FlowID)
	return p
}

// changeOf returns what a plan changes, and which of the parts it cancels.
func (x *taskRun) changeOf(task *store.Task, plan parts.Plan) (split store.Split, cancelled []store.Task) {
	split = store.Split{Turn: x.turns, Why: plan.Why}
	there := map[string]store.Task{}
	ids := map[string]uuid.UUID{}
	for _, part := range x.store.PartsOf(x.ctx, x.id) {
		there[part.Part.Name], ids[part.Part.Name] = part, part.ID
	}
	for _, name := range plan.Cancel {
		split.Cancel, cancelled = append(split.Cancel, ids[name]), append(cancelled, there[name])
	}
	isNew := func(p parts.Part) bool { _, is := there[p.Name]; return !is }
	for _, p := range plan.Parts {
		if isNew(p) {
			ids[p.Name] = uuid.New()
		}
	}
	for _, p := range plan.Parts {
		part := store.Part{Lead: x.id, Name: p.Name, Reads: p.Reads, Small: p.Size == parts.Small, Review: hooks.Method(p.Review)}
		criteria, after := listOf(p.Done), make([]string, len(p.After))
		for i, name := range p.After {
			after[i] = ids[name].String()
		}
		if !isNew(p) {
			split.Change = append(split.Change, store.PartChange{ID: ids[p.Name], Prompt: p.Do, Criteria: criteria, FlowID: flow.Of(p.Agent), DependsOn: after, Part: part})
			continue
		}
		split.Add = append(split.Add, store.TaskCreateOptions{
			ID: ids[p.Name], Kind: store.TaskKindPart, Part: &part, Title: p.Name, Prompt: p.Do, Criteria: criteria, FlowID: flow.Of(p.Agent), DependsOn: after,
			Sandbox: task.Sandbox, SandboxByActivity: maps.Clone(task.SandboxByActivity), ModelOverride: task.EffectiveModel(), CreatedBy: task.CreatedBy, OrgID: task.OrgID,
		})
	}
	return split, cancelled
}

// listOf writes requirements as a list, so that each is one whatever it begins with.
func listOf(requirements []string) string {
	lines := make([]string, len(requirements))
	for i, says := range requirements {
		lines[i] = "- " + says
	}
	return strings.Join(lines, "\n")
}

// commitForParts commits what the agent of a task has changed, because its parts begin with the
// last commit. wrong is what the agent has to do first.
func (x *taskRun) commitForParts(ctx context.Context, task *store.Task) (wrong string, err error) {
	defer x.r.copies.Lock(x.id)()
	for _, folder := range slices.Sorted(maps.Keys(x.worktrees)) {
		dir := x.worktrees[folder]
		err := canBeCommitted(ctx, folder, dir)
		if err == nil && !foldercopy.Is(dir) {
			err = returnToBranch(ctx, folder, dir, task.BranchName)
		}
		if text, note := whatToFinish(err, dir, filepath.Base(folder), task.BranchName); text != "" {
			x.note(note)
			return x.commitFirst(text), nil
		}
		if err != nil {
			return "", err
		}
	}
	err = x.r.commitWorktrees(ctx, task, x.worktrees, "")
	if errors.Is(err, errNoMessage) {
		err = x.r.commitWorktrees(ctx, task, x.worktrees, task.Label())
	}
	if refused, ok := errors.AsType[*commitRefused](err); ok {
		x.note("Git rejected the commit in " + filepath.Base(refused.repo) + ".")
		return x.commitFirst(fmt.Sprintf("git rejects the commit in %s:\n\n%s\n\nPut this right.", x.worktrees[refused.repo], lastPart(refused.err.Error(), longestRefusal))), nil
	}
	if err != nil {
		return "", fmt.Errorf("commit what the parts begin with: %w", err)
	}
	x.shows.heads = readHeads(ctx, x.worktrees)
	return "", x.r.captureTaskCommits(ctx, x.id, x.turns)
}

// longestRefusal is how much of what git has printed goes to an agent, in bytes.
const longestRefusal = 4 << 10

func (x *taskRun) commitFirst(what string) string {
	return "The parts of your task begin with the last commit, but " + what + " A plan that you have written is used after that."
}
