// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/spec"
)

// The commands of a chat that change or check a spec without an agent. They take the same
// steps as the buttons of the plan.

var failSpecsNotChecked = failure.New(failure.Fault, "specs_not_checked",
	"A folder of the specs cannot be read. Check who may read it, then try again.")

// readSpec returns the spec that the message is about, or why it cannot be read.
func (t agentTurn) readSpec() (spec.File, *spec.Spec, *Refusal) {
	f, found := spec.Find(t.places, t.focusedSpec)
	if !found {
		return f, nil, &Refusal{Failure: FailSpecNotFound}
	}
	s, err := f.Read()
	if err != nil {
		return f, nil, specRefusal(err)
	}
	return f, s, nil
}

// dispatchInChat is /dispatch.
func (b *Board) dispatchInChat(ctx context.Context, t *agentTurn, _ string) *agentsession.Message {
	defer b.SharesSpecs(ctx, t.places)()
	open := t.openDependencies()
	made, refused := b.DispatchSpecs(ctx, t.places, []string{t.focusedSpec}, false)
	if refused != nil {
		return t.say(t.whyNotDispatched(made.Errors, refused))
	}
	note := t.say(sentence.All(created(len(made.Dispatched)), notWaitingFor(open, len(made.Dispatched))))
	for _, task := range made.Dispatched {
		note.Tasks = append(note.Tasks, task.TaskID)
	}
	return note
}

func created(tasks int) string {
	if tasks == 1 {
		return "1 task created."
	}
	return fmt.Sprintf("%d tasks created.", tasks)
}

// openDependencies names the specs that should come first and have no task to wait for.
func (t agentTurn) openDependencies() []string {
	f, found := spec.Find(t.places, t.focusedSpec)
	if !found {
		return nil
	}
	tree, err := f.Tree()
	if err != nil {
		return nil // DispatchSpecs says what is wrong
	}
	node, found := tree.All[f.Path]
	if !found || node.Value == nil {
		return nil
	}
	return t.titles(tree.Readiness(node).BlockedBy)
}

// titles names specs by their titles, and those without one by their paths.
func (t agentTurn) titles(paths []string) []string {
	titles := make([]string, len(paths))
	for i, path := range paths {
		titles[i] = path
		if f, found := spec.Find(t.places, path); found {
			if s, err := f.Read(); err == nil && s.Title != "" {
				titles[i] = "“" + s.Title + "”"
			}
		}
	}
	return titles
}

// notWaitingFor says that the new tasks begin without the specs that should come first.
func notWaitingFor(open []string, tasks int) string {
	if len(open) == 0 {
		return ""
	}
	said := "It does not wait for %s, which is not complete and has no task."
	switch {
	case tasks > 1 && len(open) > 1:
		said = "They do not wait for %s, which are not complete and have no tasks."
	case tasks > 1:
		said = "They do not wait for %s, which is not complete and has no task."
	case len(open) > 1:
		said = "It does not wait for %s, which are not complete and have no tasks."
	}
	return fmt.Sprintf(said, sentence.List(open, "and"))
}

// whyNotDispatched gives the reason of the spec itself, or those of the specs below it.
func (t agentTurn) whyNotDispatched(reasons []SpecError, refused *Refusal) string {
	if len(reasons) == 0 {
		return t.refuse(refused).Content
	}
	if len(reasons) == 1 && reasons[0].SpecPath == t.focusedSpec {
		return naming(reasons[0].Message, reasons[0].Missing)
	}
	lines := []string{"No task was created."}
	for _, reason := range reasons {
		lines = append(lines, t.titles([]string{reason.SpecPath})[0]+": "+naming(reason.Message, reason.Missing))
	}
	return strings.Join(lines, "\n")
}

// changeStatusInChat is /status.
func (b *Board) changeStatusInChat(ctx context.Context, t *agentTurn, words string) *agentsession.Message {
	defer b.SharesSpecs(ctx, t.places)()
	_, s, refused := t.readSpec()
	if refused != nil {
		return t.refuse(refused)
	}
	to := spec.Status(strings.ToLower(words))
	if problem := whyNotStatus(s.Status, to, words); problem != "" {
		return t.say(problem)
	}
	now, refused := b.ActOnSpec(ctx, t.places, t.focusedSpec, stepTo(s.Status, to))
	if refused != nil {
		return t.refuse(refused)
	}
	return t.say(fmt.Sprintf("The spec is %s now.", now))
}

// whyNotStatus says why a spec cannot have the status that the person wrote. It is empty
// when the lifecycle allows it.
func whyNotStatus(from, to spec.Status, words string) string {
	switch {
	case words == "":
		return sentence.All("Write the status after the command.", couldBecome(from))
	case !slices.Contains(spec.ValidStatuses(), to):
		return sentence.All(fmt.Sprintf("There is no status “%s”.", words), couldBecome(from))
	case to == from:
		return fmt.Sprintf("The spec is already %s.", to)
	case !spec.StatusMachine.Can(from, to):
		return couldBecome(from)
	}
	return ""
}

// stepTo returns the step that leads to a status. For some, more than the word in the
// header changes.
func stepTo(from, to spec.Status) SpecAction {
	switch {
	case from == spec.StatusArchived:
		return SpecActions["unarchive"]
	case to == spec.StatusArchived:
		return SpecActions["archive"]
	case to == spec.StatusComplete:
		return SpecActions["force-complete"]
	case to == spec.StatusValidated:
		return SpecActions["validate"]
	}
	return setSpecStatus(to)
}

// couldBecome says which statuses a spec can have next.
func couldBecome(from spec.Status) string {
	next := []string{}
	for _, status := range spec.NextStatuses(from) {
		next = append(next, string(status))
	}
	return fmt.Sprintf("The spec is %s and can become %s.", from, sentence.List(next, "or"))
}

// checkFormInChat is /validate, and finds what `wallfacer spec validate` finds.
func (b *Board) checkFormInChat(_ context.Context, t *agentTurn, _ string) *agentsession.Message {
	f, found := spec.Find(t.places, t.focusedSpec)
	if !found {
		return t.refuse(&Refusal{Failure: FailSpecNotFound})
	}
	tree, results, err := f.Check()
	if err != nil {
		return t.refuse(&Refusal{Failure: failSpecsNotChecked, Cause: err})
	}
	var errs, warnings []string
	for _, r := range results {
		switch {
		case r.Path != f.Path:
		case r.Severity == spec.SeverityError:
			errs = append(errs, fmt.Sprintf("Error: %s", r.Message))
		default:
			warnings = append(warnings, fmt.Sprintf("Warning: %s", r.Message))
		}
	}
	if len(errs)+len(warnings) == 0 {
		return t.say(sentence.All("The format is valid.", stillToValidate(tree.All[f.Path])))
	}
	slices.Sort(errs)
	slices.Sort(warnings)
	return t.say(strings.Join(slices.Concat(errs, warnings), "\n"))
}

// stillToValidate says how a spec whose format is valid can be dispatched, when its status
// does not allow it yet. That is what a person expects of a command called /validate.
func stillToValidate(node *spec.Node) string {
	if node == nil || node.Value == nil || !spec.StatusMachine.Can(node.Value.Status, spec.StatusValidated) {
		return ""
	}
	return fmt.Sprintf("The spec is still %s. Send /status validated to make it ready to dispatch.", node.Value.Status)
}

// finishedSpec is a spec that is complete once the agent has written what came of it.
type finishedSpec struct {
	file    spec.File
	outcome string // what it had below "Outcome" before
	status  spec.Status
}

// beginFinish is /wrapup. It leaves the outcome of the spec to the agent, when it can be finished at all.
func (b *Board) beginFinish(ctx context.Context, t *agentTurn, _ string) *agentsession.Message {
	f, s, refused := t.readSpec()
	if refused != nil {
		return t.refuse(refused)
	}
	err := errors.Join(f.CheckFinish(), b.checkNoOpenTask(ctx, f.Path, s))
	if status, ok := errors.AsType[*spec.StatusError](err); ok {
		return t.say(couldBecome(status.From))
	}
	if err != nil {
		return t.refuse(specRefusal(err))
	}
	t.finishes = &finishedSpec{file: f, outcome: s.Outcome(), status: s.Status}
	return nil
}

// finishSpec makes the spec complete when the agent has written its outcome, and returns
// what the chat says of it. The round commits the change with the outcome.
func (t agentTurn) finishSpec() (say string, change spec.Change) {
	if t.finishes == nil {
		return "", change
	}
	s, err := t.finishes.file.Read()
	if err != nil {
		return t.refuse(specRefusal(err)).Content, change
	}
	if s.Outcome() == t.finishes.outcome {
		return fmt.Sprintf("The outcome of the spec was not written, so it stays %s.", s.Status), change
	}
	change, err = t.finishes.file.Finish()
	if err != nil {
		return t.refuse(specRefusal(err)).Content, change
	}
	if t.finishes.status == spec.StatusComplete {
		return "", change
	}
	return "The spec is complete now.", change
}

// findArchived leaves /condense to the agent when there is something to condense.
func (b *Board) findArchived(_ context.Context, t *agentTurn, _ string) *agentsession.Message {
	if slices.ContainsFunc(t.places, spec.Place.HasArchived) {
		return nil
	}
	return t.say("There are no archived specs.")
}
