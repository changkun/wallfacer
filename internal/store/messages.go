// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
)

// A Message is something said to a task. It waits on the task until its agent
// has answered it, and is on the timeline from the turn on that it was given in.
//
//ts:export
type Message struct {
	ID   uuid.UUID `json:"id"`
	From Sender    `json:"from"`
	Text string    `json:"text"`
	// About is set on what Wallfacer itself has to say. A task has one message
	// about each topic: what is said later takes the place of what still waits.
	About MessageTopic `json:"about,omitempty"`
	Sent  time.Time    `json:"sent"`
	// Turn is the turn that it was given to the agent in, 0 while it waits.
	Turn int `json:"turn,omitzero"`
	// News names what it tells of the work on its host, such as a failed check.
	// The task keeps the names, so that nothing is told twice.
	News []string `json:"news,omitempty"`
}

// Sender is who a message is from.
//
//ts:export
type Sender struct {
	Kind SenderKind `json:"kind"`
	// Person is the principal id of a person who is signed in.
	Person string `json:"person,omitempty"`
}

// SenderKind tells people from programs.
type SenderKind string

// The senders of messages.
const (
	FromPerson    SenderKind = "person"
	FromWallfacer SenderKind = "wallfacer"
)

// MessageTopic is what a message of Wallfacer is about.
type MessageTopic string

// The topics of messages.
const (
	AboutTest     MessageTopic = "test"     // a test of the work failed
	AboutConflict MessageTopic = "conflict" // the work does not fit what others merged
	AboutCheck    MessageTopic = "check"    // the check of the workspace failed on it
)

// ErrTaskClosed is returned for a message to a task that is over, or to a
// routine, which has no agent of its own.
var ErrTaskClosed = errors.New("no agent works on the task any more")

// Posted is what became of a message.
type Posted struct {
	Message Message
	// Starts is set when the task goes to work on the message. The caller has
	// the runner start its agent.
	Starts bool
}

// waits reports whether the agent has not been given the message yet.
func (m *Message) waits() bool { return m.Turn == 0 }

// starts reports whether the message alone makes a task in this status go on.
// In the backlog and while the task is under way it is read with the next turn.
func (m *Message) starts(status TaskStatus) bool {
	switch status {
	case TaskStatusWaiting, TaskStatusFailed:
		return m.From.Kind == FromPerson
	default:
		return false
	}
}

// HasNews reports whether a message waits that makes the task go on by itself.
// A task that has spent its limit would stop again at once.
func (t *Task) HasNews() bool { return t.hasNewsIn(t.Status) }

func (t *Task) hasNewsIn(status TaskStatus) bool {
	return !t.CostSpent() && !t.TokensSpent() &&
		slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && m.starts(status) })
}

// WaitingMessages returns the messages that the agent has not been given.
func (t *Task) WaitingMessages() []Message {
	return slices.DeleteFunc(slices.Clone(t.Inbox), func(m Message) bool { return !m.waits() })
}

// put adds a message. One of the same topic that waits is replaced.
func (t *Task) put(m Message) {
	if m.About != "" {
		t.dropWaiting(m.About)
	}
	t.Inbox = append(t.Inbox, m)
	t.Told = append(t.Told, m.News...)
}

func (t *Task) dropWaiting(about MessageTopic) {
	t.Inbox = slices.DeleteFunc(t.Inbox, func(m Message) bool { return m.waits() && m.About == about })
}

// goOn puts a task to work on the messages that wait. What a test and a review
// found out was about the work as it is now. When a person has spoken, the count
// of failed tests in a row begins again.
func (t *Task) goOn() {
	t.enter(TaskStatusInProgress)
	t.IsTestRun = false
	t.LastTestResult = ""
	t.clearReview()
	if slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && m.From.Kind == FromPerson }) {
		t.TestFailCount = 0
		t.Landing = nil // what they said may change the work that was accepted
	}
}

// Post gives a task a message. It is stored when this returns. A task that
// waits or has failed goes to work on what a person says, and in any other
// status the message is read with the next turn. A task that is over takes none.
func (s *Store) Post(ctx context.Context, id uuid.UUID, m Message) (Posted, error) {
	m.ID, m.Sent, m.Turn = uuid.New(), time.Now(), 0
	if m.From.Kind == FromPerson && m.From.Person == "" {
		m.From.Person, _ = actorFromContext(ctx)
	}
	posted := Posted{Message: m}
	var from TaskStatus
	err := s.mutateTask(id, func(t *Task) error {
		if t.Status == TaskStatusDone || t.Status == TaskStatusCancelled || t.IsRoutine() {
			return ErrTaskClosed
		}
		t.put(m)
		if t.Status == TaskStatusInProgress && m.From.Kind == FromPerson {
			t.Landing = nil // as in goOn
		}
		from = t.Status
		if posted.Starts = m.starts(t.Status); posted.Starts {
			t.goOn()
		}
		return nil
	})
	if err != nil {
		return Posted{}, err
	}
	if posted.Starts {
		s.recordChange(ctx, id, from, TaskStatusInProgress, TriggerFeedback)
	}
	return posted, nil
}

// errAsleep leaves a task as it is.
var errAsleep = errors.New("the task does not go on")

// Wake has a task go to work on the messages that wait, when it stands still
// and the condition holds at that moment. It reports whether the task does.
func (s *Store) Wake(ctx context.Context, id uuid.UUID, when func(*Task) bool) (bool, error) {
	var from TaskStatus
	err := s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusWaiting && t.Status != TaskStatusFailed || len(t.WaitingMessages()) == 0 || !when(t) {
			return errAsleep
		}
		from = t.Status
		t.goOn()
		return nil
	})
	switch {
	case errors.Is(err, errAsleep):
		return false, nil
	case err != nil:
		return false, err
	}
	s.recordChange(ctx, id, from, TaskStatusInProgress, TriggerFeedback)
	return true, nil
}

// EndTurn ends the work of a task that is in progress, and returns the status
// that follows. The task goes on when messages came in the meantime. It lands
// when its work was accepted before. Otherwise it waits for its person, and does
// so in any case when its limit is spent.
func (s *Store) EndTurn(ctx context.Context, id uuid.UUID) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) bool {
		return len(t.WaitingMessages()) > 0 && !t.CostSpent() && !t.TokensSpent()
	})
}

// EndTest is EndTurn for a test, with its verdict: "pass", "fail", or "unknown"
// when the test gave no answer. What a failed test said waits as a message for
// the agent whose work it is. By itself it does not make the task go on.
func (s *Store) EndTest(ctx context.Context, id uuid.UUID, verdict, report string) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) bool {
		t.IsTestRun = false
		t.LastTestResult = verdict
		switch verdict {
		case "pass":
			t.TestFailCount = 0
		case "fail":
			t.TestFailCount++
			t.put(Message{ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutTest, Text: report, Sent: time.Now()})
		}
		return t.hasNewsIn(TaskStatusWaiting)
	})
}

func (s *Store) endWork(ctx context.Context, id uuid.UUID, end func(*Task) (goesOn bool)) (next TaskStatus, err error) {
	err = s.mutateTask(id, func(t *Task) error {
		if err := TaskMachine.Validate(t.Status, TaskStatusWaiting); err != nil {
			return err
		}
		switch {
		case end(t):
			t.goOn()
		case t.lands():
			t.enter(TaskStatusCommitting)
		default:
			t.enter(TaskStatusWaiting)
		}
		next = t.Status
		return nil
	})
	if err != nil {
		return "", err
	}
	if next != TaskStatusInProgress {
		s.recordChange(ctx, id, TaskStatusInProgress, next, TriggerSystem)
	}
	return next, nil
}

// GiveMessages returns the messages for the turn that begins, the first sent
// first. They stay on the task until MessagesRead, so that a turn that ended
// without an answer gives them again to the next one.
func (s *Store) GiveMessages(ctx context.Context, id uuid.UUID, turn int) ([]Message, error) {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	given := task.Inbox
	for i := range given {
		if !given[i].waits() {
			continue
		}
		given[i].Turn = turn
		// The timeline is written first. When the task cannot be stored after
		// it, or the server stops in between, the timeline has the message
		// twice, with one id. The other way round it could miss it.
		if err := s.InsertEvent(ctx, id, EventTypeMessage, given[i]); err != nil {
			return nil, err
		}
	}
	return given, s.mutateTask(id, func(t *Task) error {
		for i := range t.Inbox {
			if t.Inbox[i].waits() && slices.ContainsFunc(given, func(m Message) bool { return m.ID == t.Inbox[i].ID }) {
				t.Inbox[i].Turn = turn
			}
		}
		return nil
	})
}

// MessagesRead takes the messages that the agent has answered off the task.
func (s *Store) MessagesRead(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Inbox = t.WaitingMessages()
		return nil
	})
}

// ErrMessageGone is returned for a message that the agent has been given, or
// that was taken back.
var ErrMessageGone = errors.New("the message does not wait any more")

// TakeBack removes a message that still waits. What it told of is news again.
func (s *Store) TakeBack(_ context.Context, id, message uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		i := slices.IndexFunc(t.Inbox, func(m Message) bool { return m.ID == message && m.waits() })
		if i < 0 {
			return ErrMessageGone
		}
		news := t.Inbox[i].News
		t.Inbox = slices.Delete(t.Inbox, i, i+1)
		t.Told = slices.DeleteFunc(t.Told, func(name string) bool { return slices.Contains(news, name) })
		return nil
	})
}

// WaitingSpan is the time in which a task waits for its person.
var WaitingSpan = SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"}

// recordChange writes a change of status to the timeline of a task. The change
// itself is stored by then, so an event that is lost is only logged.
func (s *Store) recordChange(ctx context.Context, id uuid.UUID, from, to TaskStatus, trigger Trigger) {
	log := func(err error) {
		if err != nil {
			logger.Store.Error("a change of status is not on the timeline", "task", id, "from", from, "to", to, "error", err)
		}
	}
	if from == TaskStatusWaiting {
		log(s.InsertEvent(ctx, id, EventTypeSpanEnd, WaitingSpan))
	}
	log(s.InsertEvent(ctx, id, EventTypeStateChange, NewStateChangeData(from, to, trigger, nil)))
	if to == TaskStatusWaiting {
		log(s.InsertEvent(ctx, id, EventTypeSpanStart, WaitingSpan))
	}
}
