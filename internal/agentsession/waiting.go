// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"encoding/json/v2"
	"errors"
	"fmt"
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

// Outgoing is a message on its way to the agent. The agent answers one at a
// time in a workspace, so what is sent meanwhile waits: in the order in which it
// was sent, whichever chat it is in.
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

// waitingFile holds the messages that wait, of all chats.
const waitingFile = "waiting.json"

// ErrNotWaiting is returned for a message that the agent has, or that was taken
// back.
var ErrNotWaiting = errors.New("message: it does not wait any more")

// loadWaiting reads the messages that waited when the workspace was closed. One
// that is in its chat already was given to the agent just before.
func (m *Manager) loadWaiting() error {
	data, err := wholefile.Read(filepath.Join(m.root, waitingFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(data, &m.waiting, jsonopt.Read)
	}
	if err != nil {
		return fmt.Errorf("read the messages that wait: %w", err)
	}
	m.waiting = slices.DeleteFunc(m.waiting, m.isGiven)
	return nil
}

func (m *Manager) isGiven(o Outgoing) bool {
	conversation, err := m.storeLocked(o.Thread)
	if err != nil {
		return errors.Is(err, ErrThreadNotFound)
	}
	messages, err := conversation.Messages()
	return err == nil && slices.ContainsFunc(messages, func(msg Message) bool { return msg.ID == o.ID })
}

// saveWaiting replaces the messages that wait, once they are on disk.
func (m *Manager) saveWaiting(waiting []Outgoing) error {
	if err := wholefile.WriteJSON(filepath.Join(m.root, waitingFile), waiting, 0o600); err != nil {
		return err
	}
	m.waiting = waiting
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
	return m.saveWaiting(append(slices.Clone(m.waiting), o))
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

// Next returns the message whose turn it is. A chat that is archived, or whose
// first message was refused, lets the others go before it.
func (m *Manager) Next() (Outgoing, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]bool{}
	for _, o := range m.waiting {
		first := !seen[o.Thread]
		seen[o.Thread] = true
		i := m.indexOf(o.Thread)
		if first && o.Refused == "" && i >= 0 && !m.manifest.Threads[i].Archived {
			return o, true
		}
	}
	return Outgoing{}, false
}

// Give begins to hand a message that waits to the agent, so that nobody can take
// it back any more. It reports false when somebody has. Given or Refuse ends it.
func (m *Manager) Give(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.waitingIndex(id) < 0 {
		return false
	}
	m.giving = id
	return true
}

// Given takes a message off the ones that wait, because it is in its chat now.
func (m *Manager) Given(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.giving = ""
	return m.dropWaiting(func(o Outgoing) bool { return o.ID == id })
}

// Refuse keeps a message that could not be answered, with the reason.
func (m *Manager) Refuse(id, why string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.giving = ""
	i := m.waitingIndex(id)
	if i < 0 {
		return ErrNotWaiting
	}
	next := slices.Clone(m.waiting)
	next[i].Refused = why
	return m.saveWaiting(next)
}

// TakeBack removes a message that still waits, and the files that came with it.
func (m *Manager) TakeBack(thread, id string) (Outgoing, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.waitingIndex(id)
	if i < 0 || m.waiting[i].Thread != thread || m.giving == id {
		return Outgoing{}, ErrNotWaiting
	}
	taken := m.waiting[i]
	if err := m.dropWaiting(func(o Outgoing) bool { return o.ID == id }); err != nil {
		return Outgoing{}, err
	}
	return taken, attachment.FolderIn(m.threadDir(thread)).Remove(taken.Files)
}

// dropWaiting writes only when there is something to drop.
func (m *Manager) dropWaiting(which func(Outgoing) bool) error {
	if !slices.ContainsFunc(m.waiting, which) {
		return nil
	}
	return m.saveWaiting(slices.DeleteFunc(slices.Clone(m.waiting), which))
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
