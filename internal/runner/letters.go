// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// A letter is what an agent writes to another task: a head of a few lines, and
// the text after them.
//
//	to: a1b2c3d4
//	asks: yes
//
//	Do you still rename Store.Get?
type letter struct {
	to   string
	asks bool
	text string
}

// notSent is why a letter was not sent, in words for the agent that wrote it.
type notSent string

func (n notSent) Error() string { return string(n) }

// readLetter takes a letter apart. The head ends with the first line that is not
// part of it, because agents forget the empty line.
func readLetter(content string) (letter, error) {
	var l letter
	rest := strings.TrimSpace(strings.TrimPrefix(content, "\uFEFF"))
head:
	for {
		line, after, _ := strings.Cut(rest, "\n")
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "to":
			l.to = strings.ToLower(strings.Trim(value, "\"'`<>"))
		case "asks":
			l.asks = slices.Contains([]string{"yes", "true", "y"}, strings.ToLower(value))
		default:
			break head
		}
		rest = after
	}
	l.text = strings.TrimSpace(rest)
	switch {
	case l.to == "":
		return l, notSent(`It does not begin with a line "to: " and the id of a task, or the name of a part.`)
	case l.text == "":
		return l, notSent("It has no text.")
	case len(l.text) > constants.MaxLetterBytes:
		return l, tooLong
	}
	return l, nil
}

const tooLong = notSent("It is longer than 16 KB. Name a file or a commit instead of its content.")

// letterMark stands before each letter at the end of an answer. An agent that
// cannot write into its folder sends letters in this way.
const letterMark = "--- message"

// splitAnswer parts an answer from the letters at its end.
func splitAnswer(text string) (answer string, letters []string) {
	parts := []string{""}
	for line := range strings.Lines(text) {
		if strings.EqualFold(strings.TrimSpace(line), letterMark) {
			parts = append(parts, "")
			continue
		}
		parts[len(parts)-1] += line
	}
	return strings.TrimSpace(parts[0]), parts[1:]
}

// stuckLetters are the files in the outboxes that were sent or refused and could not be removed yet, by
// their paths. They are known for longer than a run: each would send them again, and what an agent
// hears of a refused one starts the next run.
type stuckLetters struct {
	mu sync.Mutex
	of map[string]place.Found
}

func (s *stuckLetters) has(path string, file place.Found) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.of[path] == file
}

// set keeps a file, or forgets the one at this path when it is removed.
func (s *stuckLetters) set(path string, file place.Found, removed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if removed {
		delete(s.of, path)
		return
	}
	if s.of == nil {
		s.of = map[string]place.Found{}
	}
	s.of[path] = file
}

// An office sends what the agents of one task write: to other tasks, and to each other.
type office struct {
	taskRecord
	folder taskFolder
	asked  []store.Message        // by other tasks; the agent has read it and has not answered
	sent   int                    // in this turn
	seen   map[string]place.Found // the files of the outbox at the last look
	stuck  *stuckLetters
	failed []string      // what was not sent, and why, until the agent is told
	crew   []flow.Step   // the agents of the task that can get work from the one that writes
	handed []flow.Answer // the work for them
}

func (r *Runner) officeOf(t taskRecord, given []store.Message) *office {
	o := &office{taskRecord: t, folder: r.folderOf(t.id), seen: map[string]place.Found{}, stuck: &r.stuck}
	for _, m := range given {
		if m.Asks && m.Turn > 0 && m.From.Kind == store.FromTask {
			o.asked = append(o.asked, m)
		}
	}
	return o
}

// take sends what lies in the outbox. While the agent works, a file that it may
// still be writing stays until the next look; at the end all of them go.
func (o *office) take(end bool) {
	files, err := o.folder.List(outboxFolder)
	if err != nil {
		logger.Runner.Warn("read the outbox of a task", "task", o.id, "error", err)
	}
	for _, file := range files {
		if strings.HasPrefix(file.Name, ".") {
			continue // nothing that is meant to be sent
		}
		if !end && o.seen[file.Name] != file {
			o.seen[file.Name] = file
			continue
		}
		if err := o.takeFile(file); err != nil {
			logger.Runner.Error("a message to another task is not sent and stays in the outbox", "task", o.id, "file", file.Name, "error", err)
		}
	}
	o.sayWhatFailed()
}

// takeFile sends one file and removes it. One that cannot be removed is not sent again: only to remove
// it is tried at each look.
func (o *office) takeFile(file place.Found) error {
	name := path.Join(outboxFolder, file.Name)
	if !o.stuck.has(o.folder.Path(name), file) {
		if err := o.sendFile(name, file); err != nil {
			return err
		}
	}
	err := o.folder.Remove(name)
	o.stuck.set(o.folder.Path(name), file, err == nil)
	if err != nil {
		return fmt.Errorf("remove what was sent: %w", err)
	}
	return nil
}

// sendFile sends what is in a file, or keeps why that is not done. The name, the time and the content
// make the ID, so that the same file is not a second message after a restart.
func (o *office) sendFile(name string, file place.Found) error {
	var err error = tooLong
	if file.Size < 2*constants.MaxLetterBytes {
		content, readErr := o.folder.Read(name, 2*constants.MaxLetterBytes)
		if readErr != nil {
			return readErr
		}
		err = o.send(uuid.NewSHA1(o.id, fmt.Appendf(nil, "%s\x00%d\x00%s", file.Name, file.At.UnixNano(), content)), string(content))
	}
	if why, refused := errors.AsType[notSent](err); refused {
		o.failed = append(o.failed, file.Name+": "+string(why))
		return nil
	}
	return err
}

// send gives one letter to the agent or the task that it is for. When that task has asked
// something, the letter is the answer.
func (o *office) send(id uuid.UUID, content string) error {
	if o.sent >= constants.MaxLettersPerTurn {
		return notSent(fmt.Sprintf("You have sent %d messages in this turn, and more are not allowed.", o.sent))
	}
	l, err := readLetter(content)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(o.crew, func(s flow.Step) bool { return s.AgentSlug == l.to }) {
		o.handed = append(o.handed, flow.Answer{Agent: l.to, Text: l.text})
		o.sent++
		return nil
	}
	to, err := o.receiver(l.to)
	if err != nil {
		return err
	}
	m := store.Message{ID: id, Text: l.text, Asks: l.asks}
	question := slices.IndexFunc(o.asked, func(q store.Message) bool { return q.From.Task == to })
	if question >= 0 {
		m.Answers = o.asked[question].ID
	}
	if err := o.store.Send(o.ctx, o.id, to, m); err != nil {
		return err
	}
	if question >= 0 {
		o.asked = slices.Delete(o.asked, question, question+1)
	}
	o.sent++
	return nil
}

// receiver finds the one that a letter is for: a task by the beginning of its ID, and between a
// task and its parts one that is named. A part writes to nobody else.
func (o *office) receiver(to string) (uuid.UUID, error) {
	task, err := o.read()
	if err != nil {
		return uuid.Nil, err
	}
	if task.IsPart() {
		if to != parts.NameOfLead {
			return uuid.Nil, notSent(fmt.Sprintf("A part writes only to %q.", parts.NameOfLead))
		}
		return task.Part.Lead, nil
	}
	for _, part := range o.store.PartsOf(o.ctx, o.id) {
		if part.Part.Name == to {
			return part.ID, nil
		}
	}
	return o.neighbour(to)
}

// neighbour finds the task whose ID begins with the given one.
func (o *office) neighbour(id string) (uuid.UUID, error) {
	var found []uuid.UUID
	for _, t := range o.store.ListTasks(o.ctx, true) {
		if strings.HasPrefix(t.ID.String(), id) {
			found = append(found, t.ID)
		}
	}
	switch {
	case len(found) == 0:
		return uuid.Nil, notSent(fmt.Sprintf("No task of this workspace has the id %q.", id))
	case len(found) > 1:
		return uuid.Nil, notSent(fmt.Sprintf("Several tasks have an id that begins with %q.", id))
	case found[0] == o.id:
		return uuid.Nil, notSent("The id is that of your own task.")
	}
	return found[0], nil
}

// endTurn sends what the agent has left when it came to an answer: files, the
// letters at the end of the answer, and the answer itself to the tasks that still
// wait for one, so that none of them waits forever.
func (o *office) endTurn(turn int, text string) {
	o.take(true)
	answer, letters := splitAnswer(text)
	for i, content := range letters {
		id := uuid.NewSHA1(o.id, fmt.Appendf(nil, "turn %d\x00%d\x00%s", turn, i, content))
		if err := o.send(id, content); err != nil {
			why, refused := errors.AsType[notSent](err)
			if !refused {
				logger.Runner.Error("a message to another task is not sent", "task", o.id, "error", err)
				why = "Wallfacer could not store it."
			}
			o.failed = append(o.failed, fmt.Sprintf("message %d of your answer: %s", i+1, why))
		}
	}
	o.sayWhatFailed()
	if answer == "" {
		answer = "The task has read the question and ended its turn without a word."
	}
	for _, q := range o.asked {
		m := store.Message{
			ID: uuid.NewSHA1(q.ID, []byte("answer")), Answers: q.ID, Text: sanitize.Truncate(answer, constants.MaxLetterBytes),
		}
		o.check("the answer to another task", o.store.Send(o.ctx, o.id, q.From.Task, m))
	}
	o.asked, o.sent = nil, 0
}

// sayWhatFailed tells the agent what was not sent. It reads that with its next
// turn.
func (o *office) sayWhatFailed() {
	if len(o.failed) == 0 {
		return
	}
	text := "These messages were not sent:\n\n- " + strings.Join(o.failed, "\n- ")
	_, err := o.store.Post(o.ctx, o.id, store.Message{From: store.Sender{Kind: store.FromWallfacer}, Aside: true, Text: text})
	o.check("why messages were not sent", err)
	o.failed = nil
}

// sendWhatIsLeft sends what the agents of a store had written when the server
// stopped. It comes before any of its tasks goes on.
func (r *Runner) sendWhatIsLeft(tasks []store.Task, s *store.Store) {
	for _, task := range tasks {
		switch task.Status {
		case store.TaskStatusDone, store.TaskStatusCancelled:
		default:
			r.officeOf(r.recordIn(s, task.ID), task.Inbox).take(true)
		}
	}
}
