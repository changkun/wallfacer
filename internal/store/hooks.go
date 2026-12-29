// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
)

// HookRun is one run of a hook for a task.
//
//ts:export
type HookRun struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"` // what the hook was called at that time
	Kind   hooks.Kind   `json:"kind"`
	Moment hooks.Moment `json:"moment"`
	Of     string       `json:"of"`     // what ran, see [hooks.Hook.Of]
	Folder string       `json:"folder"` // empty when it is about all of the work
	// Trees are the files that the outcome is about, as the tree of git, by folder: those that
	// it ran on, with what it has changed in them when that stays.
	Trees map[string]string `json:"trees"`
	// Answers are those of the agents that work in the run, which a command has none of. The
	// output of each is its answer.
	Answers []HookAnswer `json:"answers,omitempty"`
	Started time.Time    `json:"started"`
	// Queued is set while it waits for its turn after a landing or a release. Until then it has
	// Started when it was put there.
	Queued bool      `json:"queued,omitzero"`
	Ended  time.Time `json:"ended,omitzero"`
	// Outcome is empty while the hook runs.
	Outcome hooks.Outcome `json:"outcome,omitempty"`
	// Commit and Version are what it runs for after the work is with others: the commit that
	// others have, and the release.
	Commit  string `json:"commit,omitempty"`
	Version string `json:"version,omitempty"`
}

// HookAnswer is the part of one agent in a run.
//
//ts:export
type HookAnswer struct {
	Turn int `json:"turn"` // of the task, in which it works
	// Model is what it has run on, once it has ended.
	Model   string        `json:"model,omitempty"`
	Outcome hooks.Outcome `json:"outcome,omitempty"`
}

// HookEnd is what a run has come to.
type HookEnd struct {
	Outcome hooks.Outcome
	// Outputs are what the command has printed, or the answer of each agent.
	Outputs []string
	Answers []HookAnswer
	Trees   map[string]string // nil when the files are as they were
}

// ErrHookRunNotFound is returned for a run that the task has not, or no more.
var ErrHookRunNotFound = errors.New("the task has no such run of a hook")

// mostHookRuns is how many runs a task keeps, the last ones.
const mostHookRuns = 40

const hookPrefix = "hooks/"

func hookKey(run string, output int) string {
	if output == 0 {
		return hookPrefix + run + ".log"
	}
	return fmt.Sprintf("%s%s-%d.log", hookPrefix, run, output)
}

func (r HookRun) outputs() int { return max(1, len(r.Answers)) }

// repeats reports whether r is an earlier run of the same hook at the same moment and place.
func (r HookRun) repeats(next HookRun) bool {
	return r.Moment == next.Moment && r.Of == next.Of && r.Folder == next.Folder
}

// HasPassed reports whether what run is about to do has passed on the same files already,
// at whatever moment that was.
func (t *Task) HasPassed(run HookRun) bool {
	return slices.ContainsFunc(t.Hooks, func(r HookRun) bool {
		return r.Outcome == hooks.Passed && r.Of == run.Of && r.Folder == run.Folder && maps.Equal(r.Trees, run.Trees)
	})
}

// HookOn returns the last run of the same hook at the same moment and place, when it was on the
// same files.
func (t *Task) HookOn(run HookRun) (HookRun, bool) {
	at := slices.IndexFunc(t.Hooks, func(r HookRun) bool { return r.repeats(run) && maps.Equal(r.Trees, run.Trees) })
	if at < 0 {
		return HookRun{}, false
	}
	return t.Hooks[at], true
}

// NotPassed returns the first hook that ran when the work was done and has not passed it.
func (t *Task) NotPassed() (HookRun, bool) {
	at := slices.IndexFunc(t.Hooks, func(r HookRun) bool { return r.Moment == hooks.Done && r.Outcome != hooks.Passed })
	if at < 0 {
		return HookRun{}, false
	}
	return t.Hooks[at], true
}

// BeginHook stores that a hook runs, in the place of its last run in the same folder, and
// returns the ID of the run. A task that has mostHookRuns loses the oldest for another one.
func (s *Store) BeginHook(_ context.Context, id uuid.UUID, run HookRun) (string, error) {
	run.ID, run.Started = uuid.NewString(), time.Now().UTC()
	var gone HookRun
	err := s.mutateTask(id, func(t *Task) error {
		gone = t.takeRun(run)
		return nil
	})
	if err != nil {
		return "", err
	}
	if gone.ID != "" {
		s.dropHookOutputs(id, gone)
	}
	return run.ID, nil
}

// takeRun adds a run, and returns the one that is gone for it, if any.
func (t *Task) takeRun(run HookRun) (gone HookRun) {
	if at := slices.IndexFunc(t.Hooks, run.repeats); at >= 0 {
		gone, t.Hooks[at] = t.Hooks[at], run
		return gone
	}
	if len(t.Hooks) == mostHookRuns {
		gone = slices.MinFunc(t.Hooks, func(a, b HookRun) int { return a.Started.Compare(b.Started) })
		t.Hooks = withoutRuns(t.Hooks, []string{gone.ID})
	}
	t.Hooks = append(t.Hooks, run)
	return gone
}

// StartHook stores that a run begins now which was stored before, see [Following].
func (s *Store) StartHook(_ context.Context, id uuid.UUID, run string) error {
	return s.mutateTask(id, func(t *Task) error { return startRun(t.Hooks, run) })
}

// DropHooks forgets runs that never came to run.
func (s *Store) DropHooks(_ context.Context, id uuid.UUID, runs []string) error {
	if len(runs) == 0 {
		return nil
	}
	return s.mutateTask(id, func(t *Task) error {
		t.Hooks = withoutRuns(t.Hooks, runs)
		return nil
	})
}

func (s *Store) dropHookOutputs(id uuid.UUID, gone ...HookRun) {
	for _, r := range gone {
		for n := range r.outputs() {
			if err := s.backend.DeleteBlob(id, hookKey(r.ID, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				// Nothing reads it any more, and it goes with the task.
				logger.Store.Warn("the output of an earlier run is still there", "task", id, "error", err)
			}
		}
	}
}

// EndHook stores what a run has come to.
func (s *Store) EndHook(_ context.Context, id uuid.UUID, run string, end HookEnd) error {
	for n, output := range end.Outputs {
		if err := s.backend.SaveBlob(id, hookKey(run, n), []byte(output)); err != nil {
			return fmt.Errorf("save the output of a hook: %w", err)
		}
	}
	return s.mutateTask(id, func(t *Task) error { return endRun(t.Hooks, run, end) })
}

// KeepHooks takes the runs at a moment off the task that are not of one of these. A hook that
// is not set any more says nothing about the work, and neither does one in a folder that the
// task has not changed.
func (s *Store) KeepHooks(_ context.Context, id uuid.UUID, at hooks.Moment, these []HookRun) error {
	var gone []HookRun
	err := s.mutateTask(id, func(t *Task) error {
		t.Hooks = slices.DeleteFunc(t.Hooks, func(r HookRun) bool {
			old := r.Moment == at && !slices.ContainsFunc(these, r.repeats)
			if old {
				gone = append(gone, r)
			}
			return old
		})
		return nil
	})
	if err != nil {
		return err
	}
	for _, r := range gone {
		s.dropHookOutputs(id, r)
	}
	return nil
}

// HookOutput returns what a run has printed once it has ended, or the answer of one of its
// agents, by its place in the run.
func (s *Store) HookOutput(ctx context.Context, id uuid.UUID, run string, answer int) ([]byte, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(t.Hooks, func(r HookRun) bool { return r.ID == run })
	if at < 0 || answer < 0 || answer >= t.Hooks[at].outputs() {
		return nil, ErrHookRunNotFound
	}
	return s.backend.ReadBlob(id, hookKey(run, answer))
}

// EndHooksFailed is EndTurn for work on which hooks have failed when it was done. The report
// waits as a message for the agent, which goes on with it at once. When that has been the case
// most times in a row without a word from the person, the task waits for them, and its work
// does not land by itself.
func (s *Store) EndHooksFailed(ctx context.Context, id uuid.UUID, report string, most int) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) bool {
		t.put(Message{ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutCheck, Text: report, Sent: time.Now()})
		t.HookRounds++
		if t.HookRounds < most || t.hasNewsIn(TaskStatusWaiting) {
			return true
		}
		t.Landing = nil
		return false
	})
}

// HeldHooks are hooks that a repository brings and that the person has not allowed yet, so that
// a task can go no further.
//
//ts:export
type HeldHooks struct {
	Moment hooks.Moment `json:"moment"` // at which the task stands
	Folder string       `json:"folder"` // whose repository has them
}

// HoldForHooks is EndTurn for a task that waits until its person has answered to the hooks of a
// repository. Work that was accepted before waits to be accepted again, because its hooks have
// not run. What the person has written meanwhile has the task go on.
func (s *Store) HoldForHooks(ctx context.Context, id uuid.UUID, held HeldHooks) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) bool {
		if held.Moment != hooks.Made && t.hasNewsIn(TaskStatusWaiting) {
			return true
		}
		t.HeldHooks, t.Landing = &held, nil
		return false
	})
}

// HoldLanding is StopLanding for work whose hooks the person has not allowed yet.
func (s *Store) HoldLanding(ctx context.Context, id uuid.UUID, folder, why string) error {
	return s.stopLanding(ctx, id, LandingStop{Problem: ProblemHooks, Text: why}, &HeldHooks{Moment: hooks.Landing, Folder: folder})
}

// GoOnFromHooks has a task go on that waited for its person to allow hooks, at the moment where
// it stood, and returns that. Accepted work keeps its place in the line. It returns
// ErrNotWaiting for a task that does not wait for that.
func (s *Store) GoOnFromHooks(_ context.Context, id uuid.UUID) (at hooks.Moment, to TaskStatus, err error) {
	err = s.setStatus(id, func(t *Task) error {
		if t.Status != TaskStatusWaiting || t.HeldHooks == nil {
			return ErrNotWaiting
		}
		at, to, t.HeldHooks = t.HeldHooks.Moment, TaskStatusInProgress, nil
		if at == hooks.Landing && t.Landing != nil {
			to, t.Landing.Stop = TaskStatusCommitting, nil
		}
		t.enter(to)
		return nil
	})
	return at, to, err
}

// CheckAgain puts a task that waits to work on its hooks alone. A person wants it, so how often
// they have failed counts from here.
func (s *Store) CheckAgain(_ context.Context, id uuid.UUID) error {
	return s.setStatus(id, func(t *Task) error {
		if err := TaskMachine.Validate(t.Status, TaskStatusInProgress); err != nil {
			return err
		}
		t.HookRounds, t.HeldHooks = 0, nil
		t.enter(TaskStatusInProgress)
		return nil
	})
}

// HooksPassed stores that nothing is left of what hooks had against the work when it was done.
func (s *Store) HooksPassed(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.HookRounds = 0
		t.dropWaiting(AboutCheck)
		return nil
	})
}
