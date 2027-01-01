// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/logger"
)

// A Message is something said to a task. It waits on the task until its agent
// has answered it, and is on the timeline from the turn on that it was given in.
//
//ts:export
type Message struct {
	ID   uuid.UUID `json:"id"`
	From Sender    `json:"from"`
	Text string    `json:"text"` // may be empty when it has files
	// Files are in the folder of the task, see [Store.FilesOf].
	Files []attachment.File `json:"files,omitempty"`
	// About is set on what Wallfacer itself has to say. A task has one message
	// about each topic: what is said later takes the place of what still waits.
	About MessageTopic `json:"about,omitempty"`
	// Asks is set when the sender waits for an answer.
	Asks bool `json:"asks,omitzero"`
	// Answers is the message of this task that it answers.
	Answers uuid.UUID `json:"answers,omitzero"`
	// Aside is set on what is no part of the work, such as a question of another
	// task. A turn about it that changes no file leaves the last answer of the
	// task, its test and its review as they were.
	Aside bool      `json:"aside,omitzero"`
	Sent  time.Time `json:"sent"`
	// Turn is the turn that it was given to the agent in, 0 while it waits.
	Turn int `json:"turn,omitzero"`
	// News names what it tells of the work on its host, such as a failed check.
	// The task keeps the names, so that nothing is told twice.
	News []string `json:"news,omitempty"`
	// Comments are what the person asks for at lines of files. They belong to what is said,
	// see [Message.Said].
	Comments []comments.Asked `json:"comments,omitempty"`
}

// Said returns the text with the words of the comments.
func (m Message) Said() string { return comments.Say(m.Text, m.Comments) }

// Sender is who a message is from.
//
//ts:export
type Sender struct {
	Kind SenderKind `json:"kind"`
	// Person is the principal id of a person who is signed in.
	Person string `json:"person,omitempty"`
	// Task is the task whose agent writes, and Name what it was called then.
	Task uuid.UUID `json:"task,omitzero"`
	Name string    `json:"name,omitempty"`
	// Chat is set when the agent of a chat writes for the person, and Name is then the name of
	// the chat.
	Chat string `json:"chat,omitempty"`
	// Part is set between a task and its parts: parts.NameOfLead for the task, and the name of the
	// part for a part. The other one writes to it by this name.
	Part string `json:"part,omitempty"`
}

// SenderKind tells people from programs.
type SenderKind string

// The senders of messages.
const (
	FromPerson    SenderKind = "person"
	FromWallfacer SenderKind = "wallfacer"
	FromTask      SenderKind = "task" // the agent of another task of the workspace
)

// MessageTopic is what a message of Wallfacer is about.
type MessageTopic string

// The topics of messages.
const (
	AboutVerdict  MessageTopic = "verdict"  // an agent of the workflow sent the work back once too often
	AboutConflict MessageTopic = "conflict" // the work does not fit what others merged
	AboutCheck    MessageTopic = "check"    // a hook of the workspace failed on it
	AboutFiles    MessageTopic = "files"    // another task changes the same files
	AboutHandOver MessageTopic = "handover" // somebody else has begun with the task
	AboutParts    MessageTopic = "parts"    // what has become of the parts of the task
	AboutPlan     MessageTopic = "plan"     // the lead of a part has changed what it has to do
	AboutRestart  MessageTopic = "restart"  // the server has stopped in the middle of a turn
	AboutMerge    MessageTopic = "merge"    // the work of a part and that of its task do not fit yet
)

// ErrTaskClosed is returned for a message that nobody would read: to a task that
// was cancelled, to a routine, which has no agent of its own, and to finished work
// unless a person writes.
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

// starts reports whether the message alone makes a task in this status go on at
// once. In the backlog and while the task is under way it is read with the next
// turn.
func (m *Message) starts(status TaskStatus) bool {
	switch status {
	case TaskStatusWaiting, TaskStatusFailed, TaskStatusDone:
		return m.From.Kind == FromPerson
	default:
		return false
	}
}

// HasNews reports whether a message waits that makes the task go on by itself.
func (t *Task) HasNews() bool { return t.hasNewsIn(t.Status) }

func (t *Task) hasNewsIn(status TaskStatus) bool {
	return !t.IsStopped() && t.HeldHooks == nil && slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && m.starts(status) })
}

// calls reports whether the message has the task go on that stands still, as soon as there is
// room for one more: a question or an answer of another task, news of its parts, what keeps their
// work from being merged, and for a part whatever its lead writes.
func (m *Message) calls(t *Task) bool {
	return m.waits() && (m.Asks || m.Answers != uuid.Nil || m.About == AboutParts || m.About == AboutRestart || m.About == AboutMerge || m.isOfLead(t))
}

// isOfLead reports whether the agent has written it that has split the task of which t is a part.
func (m *Message) isOfLead(t *Task) bool { return t.IsPart() && m.From.Task == t.Part.Lead }

// IsAsked reports whether the task stands still while a message waits for it that no person has
// written and that calls it. It goes on as soon as there is room for one more,
// unless its person has stopped it, or it has had mostAlone turns in a row without them; 0 is
// no limit. A part that has failed goes on in the same way.
func (t *Task) IsAsked(mostAlone int) bool {
	stands := t.Status == TaskStatusWaiting || t.Status == TaskStatusFailed && t.IsPart()
	return stands && !t.HasLeft() && !t.IsStopped() && t.HeldHooks == nil && t.MayGoOnAlone(mostAlone) &&
		slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.calls(t) })
}

// MayGoOnAlone reports whether the task has a turn left that its person has not asked for. A
// part always has one: each comes from a turn of its lead, which has a limit itself.
func (t *Task) MayGoOnAlone(mostAlone int) bool {
	return mostAlone == 0 || t.IsPart() || t.Alone < mostAlone
}

// IsPaused reports whether something waits that the task would go on with by itself, if it had
// not had mostAlone turns in a row without its person.
func (t *Task) IsPaused(mostAlone int) bool {
	return t.Status == TaskStatusWaiting && !t.HasLeft() && !t.IsStopped() && !t.MayGoOnAlone(mostAlone) &&
		slices.ContainsFunc(t.Inbox, func(m Message) bool {
			return m.waits() && (m.Asks || m.Answers != uuid.Nil || len(m.News) > 0 || m.About == AboutMerge)
		})
}

func (t *Task) hasWord() bool {
	return slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && m.From.Kind == FromPerson })
}

// WaitingMessages returns the messages that the agent has not been given.
func (t *Task) WaitingMessages() []Message {
	return slices.DeleteFunc(slices.Clone(t.Inbox), func(m Message) bool { return !m.waits() })
}

// put adds a message. One of the same topic that waits is replaced, and one that
// the task has already changes nothing. A question that it answers is not open any
// more.
func (t *Task) put(m Message) {
	if slices.ContainsFunc(t.Inbox, func(has Message) bool { return has.ID == m.ID }) {
		return
	}
	t.Asked = slices.DeleteFunc(t.Asked, func(q Question) bool { return q.ID == m.Answers })
	if m.About != "" {
		t.dropWaiting(m.About)
	}
	if m.isOfLead(t) && t.IsStopped() {
		t.FailureCategory = "" // that it goes on is up to its lead
	}
	t.Inbox = append(t.Inbox, m)
	t.Told = append(t.Told, slices.DeleteFunc(slices.Clone(m.News), func(name string) bool { return slices.Contains(t.Told, name) })...)
	t.Comments = append(t.Comments, comments.Numbers(m.Comments)...)
}

// isNewsAgain lets the task be told once more of what was in a message that it does not read.
func (t *Task) isNewsAgain(m Message) {
	t.Told = slices.DeleteFunc(t.Told, func(name string) bool { return slices.Contains(m.News, name) })
}

func (t *Task) dropWaiting(about MessageTopic) {
	t.Inbox = slices.DeleteFunc(t.Inbox, func(m Message) bool { return m.waits() && m.About == about })
}

// goOn puts a task to work on the messages that wait. When a person has spoken, the counts of
// failed hooks and of turns without a person begin again. For a part, its lead can have it try
// again as often as before.
func (t *Task) goOn() {
	t.enter(TaskStatusInProgress)
	t.HeldHooks = nil
	if t.IsPart() && slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && (m.From.Kind == FromPerson || m.isOfLead(t)) }) {
		t.HookRounds, t.Part.Returns = 0, 0
	}
	if t.hasWord() {
		t.HookRounds, t.Alone = 0, 0
		t.hearPerson()
	} else {
		t.Alone++
	}
}

// Post gives a task a message. It is stored when this returns. A task that
// waits, has failed or is done goes to work on what a person says, and in any
// other status the message is read with the next turn. A caller that may have to say
// the same again gives the message an ID. The task takes the files into its folder.
func (s *Store) Post(ctx context.Context, id uuid.UUID, m Message, files ...attachment.Source) (Posted, error) {
	if len(files) > 0 {
		if _, err := s.GetTask(ctx, id); err != nil {
			return Posted{}, err
		}
	}
	added, err := s.FilesOf(id).Add(files)
	if err != nil {
		return Posted{}, err
	}
	m.Files = added
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	m.Sent, m.Turn = time.Now(), 0
	if m.From.Kind == FromPerson && m.From.Person == "" {
		m.From.Person, _ = actorFromContext(ctx)
	}
	posted := Posted{Message: m}
	var from TaskStatus
	err = s.mutateTask(id, func(t *Task) error {
		if t.Status == TaskStatusDone && (m.From.Kind != FromPerson || t.IsPart()) || t.Status == TaskStatusCancelled || t.IsRoutine() {
			return ErrTaskClosed
		}
		t.put(m)
		if t.Status == TaskStatusInProgress && m.From.Kind == FromPerson {
			t.Alone = 0
			t.hearPerson()
		}
		from = t.Status
		if posted.Starts = m.starts(t.Status); posted.Starts {
			t.goOn()
		}
		return nil
	})
	if err != nil {
		return Posted{}, errors.Join(err, s.FilesOf(id).Remove(added))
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
		stands := t.Status == TaskStatusWaiting || t.Status == TaskStatusFailed || t.Status == TaskStatusDone
		if !stands || len(t.WaitingMessages()) == 0 || !when(t) {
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

// ErrNotWorking is returned for a turn that is to end while no agent works.
var ErrNotWorking = errors.New("no agent works on the task")

// IsStopped reports whether the person has ended the last turn of the task. It then goes on
// only by what they do, whoever else has written to it.
func (t *Task) IsStopped() bool { return t.FailureCategory == FailureCategoryStopped }

// goesOnAfterParts reports whether the agent of the task goes on with what has become of its parts,
// as soon as there is room for it.
func (t *Task) goesOnAfterParts() bool {
	return !t.IsStopped() && slices.ContainsFunc(t.Inbox, func(m Message) bool { return m.waits() && m.About == AboutParts })
}

// StopTurn has the present turn of a task be its last until its person goes on with it, and
// those of its parts too. A task whose parts work can be stopped while its own agent does not, and
// so can one whose agent has still to go on after them.
// The caller ends the agents.
func (s *Store) StopTurn(ctx context.Context, id uuid.UUID) error {
	err := s.mutateTask(id, func(t *Task) error {
		stands := t.Status == TaskStatusWaiting || t.Status == TaskStatusFailed
		if t.Status != TaskStatusInProgress && (!stands || t.Parts.Going == 0 && !t.goesOnAfterParts()) {
			return ErrNotWorking
		}
		t.FailureCategory = FailureCategoryStopped
		return nil
	})
	if err != nil {
		return err
	}
	return s.stopParts(ctx, id)
}

// EndTurn ends the work of a task that is in progress, and returns the status
// that follows. After StopTurn it waits for its person. Otherwise the task goes on when messages came in the meantime, unless it has
// had mostAlone turns in a row without its person; 0 is no limit. It lands when its
// work was accepted before and it waits for no answer and no part. Otherwise it waits: for its
// person, for its parts, or as a part for its lead. See [Store.EndPart] for one that has done its
// work.
func (s *Store) EndTurn(ctx context.Context, id uuid.UUID, mostAlone int) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) TaskStatus { return t.goesOnOrWaits(mostAlone) })
}

// goesOnOrWaits returns what follows on a turn for the messages that have come during it. That
// another task changes the same files is read with the next turn, and is not worth one of its
// own: the agent can do nothing about it before that work is merged.
func (t *Task) goesOnOrWaits(mostAlone int) TaskStatus {
	calls := slices.ContainsFunc(t.WaitingMessages(), func(m Message) bool { return m.About != AboutFiles })
	if t.hasNewsIn(TaskStatusWaiting) || calls && t.MayGoOnAlone(mostAlone) {
		return TaskStatusInProgress
	}
	return TaskStatusWaiting
}

// EndNotPassed is EndTurn for work that an agent of the workflow has sent back as often as it
// may. What it said waits as a message for the agents, which go on when the person writes.
func (s *Store) EndNotPassed(ctx context.Context, id uuid.UUID, report string) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) TaskStatus {
		t.put(Message{ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutVerdict, Text: report, Sent: time.Now()})
		if t.hasNewsIn(TaskStatusWaiting) {
			return TaskStatusInProgress
		}
		return TaskStatusWaiting
	})
}

// endWork ends the work of a task that is in progress. end returns the status that follows from
// what the run has come to. A person who has stopped the task comes before that, and accepted work
// that has nothing to wait for lands.
func (s *Store) endWork(ctx context.Context, id uuid.UUID, end func(*Task) TaskStatus) (next TaskStatus, err error) {
	err = s.setStatus(id, func(t *Task) error {
		if err := TaskMachine.Check(t.Status, TaskStatusWaiting); err != nil {
			return err
		}
		next = end(t)
		switch {
		case t.IsStopped():
			t.Landing, next = nil, TaskStatusWaiting
		case next == TaskStatusWaiting && t.lands() && !t.WaitsForAnswer() && t.Parts.Open() == 0:
			next = TaskStatusCommitting
		}
		if next == TaskStatusInProgress {
			t.goOn()
		} else {
			t.enter(next)
		}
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

// TakeBack removes a message that still waits, and returns it. What it told of is news again.
func (s *Store) TakeBack(_ context.Context, id, message uuid.UUID) (taken Message, err error) {
	err = s.mutateTask(id, func(t *Task) error {
		i := slices.IndexFunc(t.Inbox, func(m Message) bool { return m.ID == message && m.waits() })
		if i < 0 {
			return ErrMessageGone
		}
		taken = t.Inbox[i]
		t.Inbox = slices.Delete(t.Inbox, i, i+1)
		t.isNewsAgain(taken)
		return nil
	})
	if err != nil {
		return Message{}, err
	}
	if err := s.FilesOf(id).Remove(taken.Files); err != nil {
		logger.Store.Warn("a file of a message that was taken back is still with its task", "task", id, "error", err)
	}
	return taken, nil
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
