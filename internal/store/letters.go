// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"
)

// A Question is one that the agent of a task has asked another task.
//
//ts:export
type Question struct {
	ID   uuid.UUID `json:"id"` // of the message
	Task uuid.UUID `json:"task"`
	// Name is what the other task was called then.
	Name  string    `json:"name,omitempty"`
	Asked time.Time `json:"asked"`
}

// A Letter is a message on the timeline of the task that has written it.
type Letter struct {
	Message
	To Sender `json:"to"`
}

// Send gives a task what the agent of another one has written to it. The caller
// has given the message its ID: one that was sent before changes nothing, so that
// a letter can be sent again when the server stopped in between. What the sender
// asks is open until the answer comes. When nobody reads the message any more, the
// sender is told so.
func (s *Store) Send(ctx context.Context, from, to uuid.UUID, m Message) error {
	sender, err := s.GetTask(ctx, from)
	if err != nil {
		return err
	}
	receiver, err := s.GetTask(ctx, to)
	if err != nil {
		return err
	}
	m.From = sender.asSenderTo(receiver)
	m.Aside, m.Sent, m.Turn = m.Answers == uuid.Nil && m.From.Part == "", time.Now(), 0
	if err := s.InsertEvent(ctx, from, EventTypeLetter, Letter{m, receiver.asSenderTo(sender)}); err != nil {
		return err
	}
	// The question is open before the other task has it, and read until that one has
	// the answer. When the server stops in between, both are sent again.
	if m.Asks {
		if err := s.mutateTask(from, func(t *Task) error {
			if !slices.ContainsFunc(t.Asked, func(q Question) bool { return q.ID == m.ID }) {
				t.Asked = append(t.Asked, Question{ID: m.ID, Task: to, Name: receiver.Label(), Asked: m.Sent})
			}
			return nil
		}); err != nil {
			return err
		}
	}
	err = s.mutateTask(to, func(t *Task) error {
		if t.isOver() || t.IsRoutine() {
			receiver = t
			return ErrTaskClosed
		}
		t.put(m)
		return nil
	})
	if errors.Is(err, ErrTaskClosed) {
		err = s.tellThatItIsOver(ctx, receiver, m)
	}
	if err != nil || m.Answers == uuid.Nil {
		return err
	}
	return s.mutateTask(from, func(t *Task) error {
		t.Inbox = slices.DeleteFunc(t.Inbox, func(q Message) bool { return q.ID == m.Answers })
		return nil
	})
}

// WaitsForAnswer reports whether the agent of the task has asked another one
// something and has no answer yet. Its work is not finished then.
func (t *Task) WaitsForAnswer() bool { return len(t.Asked) > 0 }

// isOver reports whether nobody works on the task until a person says so. A part that has failed
// goes on when its lead writes to it.
func (t *Task) isOver() bool {
	return t.Status == TaskStatusDone || t.Status == TaskStatusFailed && !t.IsPart() || t.Status == TaskStatusCancelled
}

// tellThatItIsOver tells the task that has sent m to the task over what became of
// that one. An answer needs no such word: the work that asked is over.
func (s *Store) tellThatItIsOver(ctx context.Context, over *Task, m Message) error {
	if m.Answers != uuid.Nil {
		return nil
	}
	told := Message{
		ID: uuid.NewSHA1(m.ID, []byte("over")), From: Sender{Kind: FromWallfacer}, Aside: !m.Asks, Text: over.howItEnded(),
	}
	if m.Text != "" {
		told.Text += " Nobody reads any more what you have written to it:\n\n" + sanitize.Truncate(m.Text, 1000)
	}
	if m.Asks {
		told.Answers = m.ID
	}
	_, err := s.Post(ctx, m.From.Task, told)
	if errors.Is(err, ErrTaskClosed) || errors.Is(err, ErrTaskNotFound) {
		return nil // the sender is over too
	}
	return err
}

// howItEnded says in a sentence for an agent what became of a task.
func (t *Task) howItEnded() string {
	name := fmt.Sprintf("The task %q (%s)", t.Label(), t.ID.String()[:8])
	if t.IsPart() {
		name = fmt.Sprintf("The part %q", t.Part.Name)
	}
	switch t.Status {
	case TaskStatusFailed:
		return name + " has failed."
	case TaskStatusCancelled:
		if merged := t.mergedAs(); len(t.Merges) > 0 && merged != "" {
			return name + " was cancelled. What it had merged before stays, as commit " + merged + "."
		}
		return name + " was cancelled, and its work is not kept."
	case TaskStatusDone:
	default:
		return name + " has no agent."
	}
	if merged := t.mergedAs(); merged != "" {
		return name + " is merged, as commit " + merged + "."
	}
	return name + " is done, and has changed nothing."
}

// mergedAs names the last commits of the task on its branches, or is empty.
func (t *Task) mergedAs() string {
	landed := t.LandedCommits()
	var commits []string
	for _, folder := range slices.Sorted(maps.Keys(landed)) {
		commits = append(commits, fmt.Sprintf("%.12s in %s", landed[folder], filepath.Base(folder)))
	}
	return strings.Join(commits, " and ")
}

// SettleLetters answers for the tasks that are over: whoever has asked them
// something, or wrote to them before they had read it, is told what became of them.
// A task that lands reads nothing until then. What people have written stays.
func (s *Store) SettleLetters(ctx context.Context) error {
	type unread struct {
		over Task
		m    Message
	}
	var letters []unread
	s.mu.RLock()
	for _, t := range s.tasks {
		for _, q := range t.Asked {
			other := s.tasks[q.Task]
			switch m := (Message{ID: q.ID, From: Sender{Kind: FromTask, Task: t.ID}, Asks: true}); {
			case other == nil:
				letters = append(letters, unread{Task{ID: q.Task, Title: q.Name, Status: TaskStatusCancelled}, m})
			case other.isOver() && (!t.isOf(other.ID) || other.Status != TaskStatusFailed): // a lead that has failed can still answer
				if i := slices.IndexFunc(other.Inbox, func(has Message) bool { return has.ID == q.ID }); i >= 0 {
					m.Text = other.Inbox[i].Text
				}
				letters = append(letters, unread{deepCloneTask(other), m})
			}
		}
		if t.Status != TaskStatusDone && t.Status != TaskStatusCancelled {
			continue
		}
		for _, m := range t.Inbox {
			if m.From.Kind == FromTask && !m.Asks {
				letters = append(letters, unread{deepCloneTask(t), m})
			}
		}
	}
	s.mu.RUnlock()

	var errs error
	for _, l := range letters {
		if err := s.tellThatItIsOver(ctx, &l.over, l.m); err != nil {
			errs = errors.Join(errs, err)
			continue // it is found again
		}
		err := s.mutateTask(l.over.ID, func(t *Task) error {
			t.Inbox = slices.DeleteFunc(t.Inbox, func(m Message) bool { return m.ID == l.m.ID })
			return nil
		})
		if err != nil && !errors.Is(err, ErrTaskNotFound) {
			errs = errors.Join(errs, err)
		}
	}
	return errs
}

// TellOfFiles tells a task that works which of the files that it changes another
// one changes too. It hears of each file once. What it has not read yet is said
// together.
func (s *Store) TellOfFiles(_ context.Context, id uuid.UUID, other *Task, files []string) error {
	err := s.mutateTask(id, func(t *Task) error {
		news := map[string]string{}
		for _, file := range files {
			news[other.ID.String()+":"+file] = file
		}
		maps.DeleteFunc(news, func(name, _ string) bool { return slices.Contains(t.Told, name) })
		if t.Status != TaskStatusInProgress || len(news) == 0 {
			return errAsleep
		}
		text := fmt.Sprintf("%q (%s) also changes %s.", other.Label(), other.ID.String()[:8], someOf(slices.Sorted(maps.Values(news)), 10))
		all := slices.Sorted(maps.Keys(news))
		for _, m := range t.WaitingMessages() {
			if m.About == AboutFiles {
				text, all = m.Text+"\n\n"+text, append(m.News, all...)
			}
		}
		t.put(Message{
			ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutFiles, Aside: true, Sent: time.Now(),
			Text: text, News: all,
		})
		return nil
	})
	if errors.Is(err, errAsleep) {
		return nil
	}
	return err
}

// endTellingOfFiles drops what a task has not read about its files and those of others, once it
// changes none any more. When it goes on later, that is news again.
func (t *Task) endTellingOfFiles() {
	for _, m := range t.WaitingMessages() {
		if m.About == AboutFiles {
			t.isNewsAgain(m)
		}
	}
	t.dropWaiting(AboutFiles)
}

// someOf names the first of the files, and how many more there are.
func someOf(files []string, most int) string {
	if more := len(files) - most; more > 0 {
		return strings.Join(files[:most], ", ") + fmt.Sprintf(" and %d more", more) // utf8-safe: names, not a string
	}
	return strings.Join(files, ", ")
}

// IsCutOff reports whether a task waits because its agent was ended in the middle of its
// work. Automation leaves such work to the person.
func (t *Task) IsCutOff() bool { return t.Status == TaskStatusWaiting && t.FailureCategory != "" }

// CutOff puts a task in order whose agent has ended without a word: the questions of other
// tasks that it was given still wait for an answer.
func (s *Store) CutOff(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		for i := range t.Inbox {
			if t.Inbox[i].Asks {
				t.Inbox[i].Turn = 0
			}
		}
		return nil
	})
}
