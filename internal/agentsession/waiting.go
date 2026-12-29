// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Outgoing is a message on its way to the agent. The agent answers one at a time in a chat,
// so what is sent there meanwhile waits, in the order in which it was sent.
type Outgoing struct {
	ID             string `json:"id"`
	Thread         string `json:"thread"`
	Text           string `json:"text"`
	harness.Choice        // what answers it; the zero one follows the settings
	FocusedSpec    string `json:"focused_spec,omitempty"`
	FocusedTask    string `json:"focused_task,omitempty"`
	// Files came with it. They are in the folder of the chat already.
	Files []attachment.File `json:"files,omitempty"`
	// Comments are what the person asks for at lines of files.
	Comments []comments.Asked `json:"comments,omitempty"`
	Sent     time.Time        `json:"sent"`
	Sender   Sender           `json:"sender,omitzero"`
	// Refused says why it could not be answered when its turn came. It holds
	// back its chat until the person takes it back.
	Refused string `json:"refused,omitempty"`
}

// Sender is the signed-in person who sent a message, empty without one.
type Sender struct {
	Sub  string `json:"sub,omitempty"`
	Org  string `json:"org,omitempty"`
	Type string `json:"type,omitempty"`
}

// waitingFile holds the messages that have no reply yet, of all chats: those that the agent
// was given and those that wait. The chats tell which are which.
const waitingFile = "waiting.json"

// ErrNotWaiting is returned for a message that the agent has, or that was taken
// back.
var ErrNotWaiting = errors.New("message: it does not wait any more")

// loadWaiting reads the messages that waited when the workspace was closed. One that is in
// its chat already was with the agent when the server ended: nobody answers it any more, and
// the chat says so.
func (m *Manager) loadWaiting() error {
	data, err := wholefile.Read(filepath.Join(m.root, waitingFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var listed []Outgoing
	if err == nil {
		err = json.Unmarshal(data, &listed, jsonopt.Read)
	}
	if err != nil {
		return fmt.Errorf("read the messages that wait: %w", err)
	}
	for _, o := range listed {
		conversation, err := m.storeLocked(o.Thread)
		if errors.Is(err, ErrThreadNotFound) {
			continue
		}
		given := false
		if err == nil {
			given, err = conversation.stopReply(o.ID)
		}
		if err != nil {
			slog.Error("the chat of a message without a reply cannot be read or changed", "thread", o.Thread, "err", err)
		}
		if !given {
			m.waiting = append(m.waiting, o)
		}
	}
	return nil
}

// saveWaiting replaces the messages without a reply, once they are on disk.
func (m *Manager) saveWaiting(given, waiting []Outgoing) error {
	if err := wholefile.WriteJSON(filepath.Join(m.root, waitingFile), slices.Concat(given, waiting), 0o600); err != nil {
		return err
	}
	m.given, m.waiting = given, waiting
	return nil
}

// NewOutgoing makes a message of what somebody sends now.
func NewOutgoing(thread, text string) Outgoing {
	return Outgoing{ID: uuid.NewString(), Thread: thread, Text: text, Sent: time.Now().UTC()}
}

// Wait has a message wait for its turn. It is stored when this returns.
func (m *Manager) Wait(o Outgoing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.indexOf(o.Thread) < 0 {
		return ErrThreadNotFound
	}
	return m.saveWaiting(m.given, append(slices.Clone(m.waiting), o))
}

// Asked returns the comments that the agent of a chat was asked about, and those in messages
// that wait. No two of them have the same number.
func (m *Manager) Asked(thread string) ([]comments.Asked, error) {
	conversation, err := m.Store(thread)
	if err != nil {
		return nil, err
	}
	// One that is given to the agent meanwhile is found twice rather than not at all.
	var asked []comments.Asked
	for _, o := range m.Waiting(thread) {
		asked = append(asked, o.Comments...)
	}
	given, err := conversation.asked()
	return append(given, asked...), err
}

// Waiting returns the messages that wait in a chat, the first sent first.
func (m *Manager) Waiting(thread string) []Outgoing {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(m.waiting), func(o Outgoing) bool { return o.Thread != thread })
}

// Due returns the chats in which a message can be answered as soon as the agent is free
// there, the one that has waited longest first.
func (m *Manager) Due() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var due []string
	for _, o := range m.waiting {
		if _, waits := m.next(o.Thread); waits && !slices.Contains(due, o.Thread) {
			due = append(due, o.Thread)
		}
	}
	return due
}

// Next returns the message of a chat whose turn it is. There is none while the chat is
// archived, or when its first message was refused.
func (m *Manager) Next(thread string) (Outgoing, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.next(thread)
}

// next is Next for who holds the mutex.
func (m *Manager) next(thread string) (Outgoing, bool) {
	at := m.indexOf(thread)
	if at < 0 || m.manifest.Threads[at].Archived {
		return Outgoing{}, false
	}
	i := slices.IndexFunc(m.waiting, func(o Outgoing) bool { return o.Thread == thread })
	if i < 0 || m.waiting[i].Refused != "" {
		return Outgoing{}, false
	}
	return m.waiting[i], true
}

// Give begins to hand a message that waits to the agent, so that nobody can take
// it back any more. It reports false when somebody has. Given or Refuse ends it.
func (m *Manager) Give(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.waitingIndex(id) < 0 {
		return false
	}
	m.giving[id] = true
	return true
}

// Given says that the agent has a message, because it is in its chat now. It does not wait
// any more, and is remembered until Answered: a server that ends before leaves a chat in
// which nobody would know whether a reply still comes.
func (m *Manager) Given(o Outgoing) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.giving, o.ID)
	waiting := slices.DeleteFunc(slices.Clone(m.waiting), func(w Outgoing) bool { return w.ID == o.ID })
	return m.saveWaiting(append(slices.Clone(m.given), o), waiting)
}

// Answered says that the chat of a message has all that comes of it.
func (m *Manager) Answered(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dropWaiting(func(o Outgoing) bool { return o.ID == id })
}

// Refuse keeps a message that could not be answered, with the reason.
func (m *Manager) Refuse(id, why string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.giving, id)
	i := m.waitingIndex(id)
	if i < 0 {
		return ErrNotWaiting
	}
	next := slices.Clone(m.waiting)
	next[i].Refused = why
	return m.saveWaiting(m.given, next)
}

// TakeBack removes a message that still waits, and the files that came with it.
func (m *Manager) TakeBack(thread, id string) (Outgoing, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.waitingIndex(id)
	if i < 0 || m.waiting[i].Thread != thread || m.giving[id] {
		return Outgoing{}, ErrNotWaiting
	}
	taken := m.waiting[i]
	if err := m.dropWaiting(func(o Outgoing) bool { return o.ID == id }); err != nil {
		return Outgoing{}, err
	}
	return taken, attachment.FolderIn(m.threadDir(thread)).Remove(taken.Files)
}

// dropWaiting forgets messages, also those that the agent has. It writes only when there is
// something to drop.
func (m *Manager) dropWaiting(which func(Outgoing) bool) error {
	if !slices.ContainsFunc(m.waiting, which) && !slices.ContainsFunc(m.given, which) {
		return nil
	}
	return m.saveWaiting(slices.DeleteFunc(slices.Clone(m.given), which), slices.DeleteFunc(slices.Clone(m.waiting), which))
}

func (m *Manager) waitingIndex(id string) int {
	return slices.IndexFunc(m.waiting, func(o Outgoing) bool { return o.ID == id })
}

// Clear removes the messages of a chat, those that wait, and what the agent
// remembers of it.
func (m *Manager) Clear(thread string) error {
	conversation, err := m.Store(thread)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.dropWaiting(func(o Outgoing) bool { return o.Thread == thread }); err != nil {
		return err
	}
	return conversation.Clear()
}
