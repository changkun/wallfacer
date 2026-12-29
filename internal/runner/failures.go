// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/inprocess"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// What an agent run can end in, besides an answer. An [exitError] or an
// [agentError] wraps ErrLimit or errSessionLost when that was the reason.
var (
	// ErrLimit is a harness that takes no work until its account has room again.
	ErrLimit = errors.New("the limit of the account or of the conversation is reached")

	errEmptyOutput = errors.New("empty output")
	errSessionLost = errors.New("the agent does not know the session")
	errStopped     = errors.New("the agent was stopped by the person")
)

// exitError is an agent whose process ended with an exit code and no result.
type exitError struct {
	role   string
	code   int
	stderr string
	stdout string
	reason error // ErrLimit, errSessionLost or nil
}

func (e *exitError) Error() string {
	s := fmt.Sprintf("%s: the agent exited with code %d: stderr=%s", e.role, e.code, sanitize.Truncate(e.stderr, 200))
	if e.stdout != "" {
		s += " stdout=" + sanitize.Truncate(e.stdout, 200)
	}
	return s
}

func (e *exitError) Unwrap() error { return e.reason }

// printed is the end of what the program has written about its error. Its normal output is the
// record of the agent, which says something about an error only where there is nothing else.
func (e *exitError) printed() string {
	return strings.TrimSpace(lastPart(cmp.Or(strings.TrimSpace(e.stderr), e.stdout), constants.HookOutputLimit))
}

// agentError is a failure that the agent itself reported as its result.
type agentError struct {
	role   string
	text   string
	reason error // ErrLimit, errSessionLost or nil
}

func (e *agentError) Error() string {
	if e.text == "" {
		return e.role + ": the agent reported an error without a message"
	}
	return e.role + ": " + e.text
}

func (e *agentError) Unwrap() error { return e.reason }

// reasonOf returns why a run failed, as the error that says so. See [harness.Output.Reason].
func reasonOf(out *agentOutput, beside string) error {
	switch out.Reason(beside) {
	case harness.ReasonLimit:
		return ErrLimit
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
	if errors.Is(err, inprocess.ErrNoModelCredential) {
		return store.FailureCategoryModelCredential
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
	return task, task.Status == store.TaskStatusInProgress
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
		t.endTest()
	}
	category := cmp.Or(f.category, classifyFailure(f.err))
	event := failureEvent(f.err)
	if f.text != "" {
		event["error"] = f.text
	}
	if f.detail != "" {
		event["detail"] = f.detail
	}
	t.failsFor(category)
	if !f.keep {
		session := f.session
		if session == "" && task.SessionID != nil {
			session = *task.SessionID
		}
		result := event["error"]
		if e, ok := errors.AsType[*exitError](f.err); ok {
			result += "\n\n" + e.printed() // for the agent that goes on with the task
		}
		t.setResult(strings.TrimSpace(result), session, f.stop, cmp.Or(f.turns, task.Turns))
	}
	t.event(store.EventTypeError, event)
	_ = t.move(store.TaskStatusFailed, store.TriggerSystem) // logged
}

// failureEvent is an error on the timeline.
func failureEvent(err error) map[string]string {
	text, detail := failureText(err)
	event := map[string]string{"error": text}
	if detail != "" {
		event["detail"] = detail
	}
	return event
}

// failureText is an error as the user reads it, with the cause beside it where the user can do
// without. An agent's own words need no name in front of them.
func failureText(err error) (text, detail string) {
	if errors.Is(err, inprocess.ErrNoModelCredential) {
		return harness.ToposCredentialRequired, err.Error()
	}
	if missing, ok := errors.AsType[*harness.NotInstalledError](err); ok {
		return missing.Advice(), err.Error()
	}
	if e, ok := errors.AsType[*agentError](err); ok && e.text != "" {
		return e.text, ""
	}
	if e, ok := errors.AsType[*exitError](err); ok {
		return fmt.Sprintf("The agent exited with code %d.", e.code), e.printed()
	}
	return err.Error(), ""
}
