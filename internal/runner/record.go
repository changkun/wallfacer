// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// taskRecord writes what happens to a task into the store that holds it. Its
// context has no end: what happened is on record whether or not the work that
// led to it ran out of time.
//
// Events tell a person how a task got where it is, and nothing is decided from
// them. One that the store refuses is logged here, and the task goes on.
type taskRecord struct {
	ctx   context.Context
	store *store.Store
	id    uuid.UUID
}

func (r *Runner) record(taskID uuid.UUID) taskRecord {
	return r.recordIn(r.taskStore(taskID), taskID)
}

// recordIn is record for a store that the workspaces do not list yet.
func (r *Runner) recordIn(s *store.Store, taskID uuid.UUID) taskRecord {
	return taskRecord{context.WithoutCancel(r.shutdownCtx), s, taskID}
}

// check logs a write that the store refused.
func (t taskRecord) check(what string, err error) {
	if err != nil {
		logger.Runner.Error("the store refused "+what, "task", t.id, "error", err)
	}
}

// read returns the task as it is now.
func (t taskRecord) read() (*store.Task, error) { return t.store.GetTask(t.ctx, t.id) }

func (t taskRecord) setTurns(turns int) {
	t.check("the turns", t.store.UpdateTaskTurns(t.ctx, t.id, turns))
}

func (t taskRecord) setResult(result, session, stop string, turns int) {
	t.check("the result", t.store.UpdateTaskResult(t.ctx, t.id, result, session, stop, turns))
}

// stepBegins stores that an agent works, stepEnds how that has ended, and stepsStopped that the
// server ended while agents worked.
func (t taskRecord) stepBegins(s store.StepRun) {
	t.check("that an agent works", t.store.BeginStep(t.ctx, t.id, s))
}

func (t taskRecord) stepEnds(turn int, how store.StepOutcome) {
	t.check("that an agent has ended", t.store.EndStep(t.ctx, t.id, turn, how))
}

func (t taskRecord) stepsStopped() {
	t.check("which agents have stopped", t.store.StopSteps(t.ctx, t.id))
}

// hookBegins stores that a hook runs, and returns the name of the run, and hookEnds how it has ended.
func (t taskRecord) hookBegins(run store.HookRun) (string, error) {
	return t.store.BeginHook(t.ctx, t.id, run)
}

func (t taskRecord) hookEnds(run string, end hookEnd) {
	t.check("how a hook has ended", t.store.EndHook(t.ctx, t.id, run, end.HookEnd))
}

// filesUnchanged stores whether the work of the task has changed no file.
func (t taskRecord) filesUnchanged(is bool) {
	t.check("whether files have changed", t.store.SetUnchanged(t.ctx, t.id, is))
}

func (t taskRecord) setTestResult(verdict string) {
	t.check("the verdict of a test", t.store.SetTestResult(t.ctx, t.id, verdict))
}

// setSession stores the conversation, for a turn whose answer is not the result.
func (t taskRecord) setSession(session string, turns int) {
	t.check("the session", t.store.UpdateTaskSession(t.ctx, t.id, session, turns))
}

func (t taskRecord) setEnvironment(env store.ExecutionEnvironment) {
	t.check("the environment", t.store.UpdateTaskEnvironment(t.ctx, t.id, env))
}

// workChanged stores that nobody has judged the work as it is now.
func (t taskRecord) workChanged() {
	t.check("that the work has changed", t.store.WorkChanged(t.ctx, t.id))
}

// hooksPassed stores that no hook has anything against the work.
func (t taskRecord) hooksPassed() {
	t.check("that the hooks have passed", t.store.HooksPassed(t.ctx, t.id))
}

// putBack undoes what an agent has changed that should only read, also after it was stopped.
func (t taskRecord) putBack(was asItWas) error { return was.putBack(t.ctx) }

// cutOff stores that the agent has ended without a word.
func (t taskRecord) cutOff() {
	t.check("that an agent was cut off", t.store.CutOff(t.ctx, t.id))
}

// sharesFiles tells the task which of its files another one changes too.
func (t taskRecord) sharesFiles(other *store.Task, files []string) {
	t.check("that two tasks change the same files", t.store.TellOfFiles(t.ctx, t.id, other, files))
}

func (t taskRecord) event(kind store.EventType, data any) {
	t.check("an event", t.store.InsertEvent(t.ctx, t.id, kind, data))
}

// note adds a line to the task's timeline.
func (t taskRecord) note(text string) {
	t.event(store.EventTypeSystem, map[string]string{"result": text})
}

// span marks the beginning of a phase and returns what marks its end.
func (t taskRecord) span(phase, label string) (end func()) {
	data := store.SpanData{Phase: phase, Label: label}
	t.event(store.EventTypeSpanStart, data)
	return func() { t.event(store.EventTypeSpanEnd, data) }
}

// landedIn stores what a folder has got of the work.
func (t taskRecord) landedIn(folder string, got store.LandedCommits) error {
	return t.store.LandedIn(t.ctx, t.id, folder, got)
}

// testedOn stores what the work is built on that a test is about to see, by
// repository.
func (t taskRecord) testedOn(on map[string]string) {
	t.check("what the test sees", t.store.SetTestedOn(t.ctx, t.id, on))
}

// endTest forgets a test and its verdict.
func (t taskRecord) endTest() {
	t.check("the end of a test", t.store.UpdateTaskTestRun(t.ctx, t.id, false, ""))
}

// failsFor stores why the task cannot go on.
func (t taskRecord) failsFor(category store.FailureCategory) {
	t.check("the failure category", t.store.SetTaskFailureCategory(t.ctx, t.id, category))
}

// messagesRead takes the messages off the task that its agent was given and
// has in its conversation.
func (t taskRecord) messagesRead() {
	t.check("that messages were read", t.store.MessagesRead(t.ctx, t.id))
}

// saveTurn stores what an agent printed in a turn. The event for what it wrote
// to stderr also carries the given fields.
func (t taskRecord) saveTurn(turn int, res *agentResult, fields map[string]string) {
	t.check("the output of a turn", t.store.SaveTurnOutput(t.ctx, t.id, turn, store.TurnOutput{Stdout: res.RawStdout, Stderr: res.RawStderr, Events: res.Events}))
	if len(res.RawStderr) == 0 {
		return
	}
	data := map[string]string{"stderr_file": fmt.Sprintf("turn-%04d.stderr.txt", turn), "turn": strconv.Itoa(turn)}
	maps.Copy(data, fields)
	t.event(store.EventTypeSystem, data)
}

// move changes the task's status and records the change. The event is written
// only for a change that is stored.
func (t taskRecord) move(to store.TaskStatus, trigger store.Trigger) error {
	return t.change(to, trigger, t.store.UpdateTaskStatus)
}

// force is move without the rules on which status may follow which, for a task
// that a restart or a sync left in between.
func (t taskRecord) force(to store.TaskStatus, trigger store.Trigger) error {
	return t.change(to, trigger, t.store.ForceUpdateTaskStatus)
}

func (t taskRecord) change(to store.TaskStatus, trigger store.Trigger, set func(context.Context, uuid.UUID, store.TaskStatus) error) error {
	task, err := t.read()
	if err == nil {
		err = set(t.ctx, t.id, to)
	}
	if err != nil {
		logger.Runner.Error("the task keeps its status", "task", t.id, "to", to, "error", err)
		return err
	}
	t.event(store.EventTypeStateChange, store.NewStateChangeData(task.Status, to, trigger, nil))
	return nil
}
