// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// What an agent run can end in, besides an answer. An [exitError] or an
// [agentError] wraps errLimit or errSessionLost when that was the reason.
var (
	errEmptyOutput = errors.New("empty output")
	errLimit       = errors.New("the limit of the account or of the conversation is reached")
	errSessionLost = errors.New("the agent does not know the session")
	errStopped     = errors.New("the agent was stopped because its task is cancelled")
)

// exitError is an agent whose process ended with an exit code and no result.
type exitError struct {
	role   string
	code   int
	stderr string
	stdout string
	reason error // errLimit, errSessionLost or nil
}

func (e *exitError) Error() string {
	s := fmt.Sprintf("%s: the agent exited with code %d: stderr=%s", e.role, e.code, truncate(e.stderr, 200))
	if e.stdout != "" {
		s += " stdout=" + truncate(e.stdout, 200)
	}
	return s
}

func (e *exitError) Unwrap() error { return e.reason }

// agentError is a failure that the agent itself reported as its result.
type agentError struct {
	role   string
	text   string
	reason error // errLimit, errSessionLost or nil
}

func (e *agentError) Error() string {
	if e.text == "" {
		return e.role + ": the agent reported an error without a message"
	}
	return e.role + ": " + e.text
}

func (e *agentError) Unwrap() error { return e.reason }

// reasonIn returns the reason that what a failed agent printed gives.
func reasonIn(output string) error {
	switch harness.ReasonOf(output) {
	case harness.ReasonLimit:
		return errLimit
	case harness.ReasonSessionLost:
		return errSessionLost
	default:
		return nil
	}
}

// classifyFailure returns the category that a failed run is stored under. The
// category decides whether the task is tried again.
func classifyFailure(err error) store.FailureCategory {
	if errors.Is(err, errStopped) {
		return store.FailureCategoryUnknown // a retry would undo the cancellation
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return store.FailureCategoryTimeout
	}
	if _, ok := errors.AsType[*agentError](err); ok {
		return store.FailureCategoryAgentError
	}
	if _, ok := errors.AsType[*exitError](err); ok || errors.Is(err, errEmptyOutput) {
		return store.FailureCategoryContainerCrash
	}
	return store.FailureCategoryUnknown
}

// failure is why a task ends as failed, and what is left of its run.
type failure struct {
	err      error
	category store.FailureCategory // empty: the one of err
	text     string                // the sentence to show; empty: the one of err
	detail   string                // for a developer, beside the text
	keep     bool                  // the task has an answer, which stays its result

	session string // empty: the one on record stays
	stop    string
	turns   int // 0: the number on record stays
}

// underWay returns the task when a failure is one of the task: while it is
// worked on, and the server does not stop.
func (r *Runner) underWay(t taskRecord) (*store.Task, bool) {
	if r.shutdownCtx.Err() != nil {
		return nil, false
	}
	task, err := t.read()
	if err != nil {
		t.check("a failure", err)
		return nil, false
	}
	return task, task.Status == store.TaskStatusInProgress || task.Status == store.TaskStatusCommitting
}

// failTask is the one way in which a task fails, and the last thing that a run
// writes. The reason is on the task's record before its status changes, because
// the status is what others react to: once the task has failed, the automation
// may start it again.
//
// A task that is not under way any more, such as a cancelled one, stays as it
// is. So does every task while the server stops: that ended the agent, and the
// next start hands the task to its user.
func (r *Runner) failTask(t taskRecord, f failure) {
	logger.Runner.Error("task failed", "task", t.id, "error", f.err)
	task, ok := r.underWay(t)
	if !ok {
		return
	}
	if task.IsTestRun {
		t.check("the end of a test", t.store.UpdateTaskTestRun(t.ctx, t.id, false, ""))
	}
	category := cmp.Or(f.category, classifyFailure(f.err))
	text := cmp.Or(f.text, failureText(f.err))
	t.check("the failure category", t.store.SetTaskFailureCategory(t.ctx, t.id, category))
	if !f.keep {
		session := f.session
		if session == "" && task.SessionID != nil {
			session = *task.SessionID
		}
		t.setResult(text, session, f.stop, cmp.Or(f.turns, task.Turns))
	}
	event := map[string]string{"error": text}
	if f.detail != "" {
		event["detail"] = f.detail
	}
	t.event(store.EventTypeError, event)
	_ = t.move(store.TaskStatusFailed, store.TriggerSystem) // logged
}

// failureText is an error as the user reads it. An agent's own words need no
// name in front of them.
func failureText(err error) string {
	if e, ok := errors.AsType[*agentError](err); ok && e.text != "" {
		return e.text
	}
	return err.Error()
}
