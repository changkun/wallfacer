// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonlines"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Message is a single entry in the agent-session conversation log.
//
//ts:export ChatMessage
type Message struct {
	ID          string    `json:"id,omitempty"`           // of what a person sent
	Role        string    `json:"role"`                   // "user", "assistant", or "system" for what Wallfacer says
	Content     string    `json:"content"`                // message text
	Timestamp   time.Time `json:"timestamp"`              // when the message was recorded
	FocusedSpec string    `json:"focused_spec,omitempty"` // spec path focused at the time (spec-mode)
	FocusedTask string    `json:"focused_task,omitempty"` // task ID focused at the time (task-mode)
	// Events is what the agent did for its reply, see [harness.ReadEvents].
	Events string `json:"events,omitempty"`
	// Files came with what a person sent.
	Files []attachment.File `json:"files,omitempty"`
	// Comments are what the person asks for at lines of files.
	Comments []comments.Asked `json:"comments,omitempty"`
	// PlanRound, when non-zero, identifies the plan git commit this
	// assistant message produced — the commit carries a matching
	// `Plan-Round: N` trailer and a `<primary-path>(plan): …` subject.
	// Zero means the round wrote nothing to specs/ (or the message is
	// from a user). Undo affordances key off this field.
	PlanRound int `json:"plan_round,omitzero"`
	// Tasks are those that a command of the person has made.
	Tasks []string `json:"tasks,omitempty"`
	// NewSpecs are those that the message, or the agent with this reply, has made.
	NewSpecs []NewSpec `json:"new_specs,omitempty"`
	// Changes are those that the agent asks for in Content. What became of them is kept apart,
	// see [ConversationStore.Settled]. One of before they were read has none here.
	Changes []Change `json:"changes,omitempty"`
	// News is set on what stands above an answer that nobody has asked for: the tasks that it is
	// about.
	News []TaskNews `json:"news,omitempty"`
}

// Said is the text with what the person asks for at lines of files.
func (m Message) Said() string { return comments.Say(m.Content, m.Comments) }

// ResumeInfo is what the next message of a chat goes on with.
type ResumeInfo struct {
	SessionID   string     `json:"session_id"`             // the conversation, as its harness calls it
	Harness     harness.ID `json:"harness,omitempty"`      // the one that has it, empty without a conversation
	LastActive  time.Time  `json:"last_active"`            // last interaction timestamp
	FocusedSpec string     `json:"focused_spec,omitempty"` // last focused spec path (spec-mode)
	FocusedTask string     `json:"focused_task,omitempty"` // last focused task ID (task-mode)
	// Told is what the session was told beside the messages. A session without it is told
	// everything with the next one.
	Told Told `json:"told,omitempty"`
	// Steps are the commands that Wallfacer has carried out since the agent last answered,
	// one to a line with what came of it. The agent is told with the next message.
	Steps string `json:"steps,omitempty"`
	// Heard is nil until the first answer that was written since chats hear of their tasks.
	Heard *Heard `json:"heard,omitempty"`
	// Choice is what the person chose to answer their last message.
	Choice harness.Choice `json:"choice,omitzero"`
}

// KnownTo returns the session that a harness can go on with, or nothing when it has none:
// the conversation is then told to it again, see [ConversationStore.BuildHistoryContext].
func (i ResumeInfo) KnownTo(id harness.ID) string {
	if i.Harness != id {
		return ""
	}
	return i.SessionID
}

// ConversationStore persists agent-session chat messages and session state
// to ~/.latere/agent-sessions/<fingerprint>/. Messages are stored as
// newline-delimited JSON for append efficiency; session info is stored
// as a single JSON file written atomically.
type ConversationStore struct {
	dir string
	mu  sync.Mutex
}

const (
	messagesFile = "messages.jsonl"
	sessionFile  = "session.json"
)

// NewConversationStore creates a store rooted at dir. The directory is
// created if it does not exist. The conversations of the server are those of a [Manager],
// which gives each one its directory.
func NewConversationStore(dir string) (*ConversationStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &ConversationStore{dir: dir}, nil
}

// Files is where the files are that came with the messages.
func (s *ConversationStore) Files() attachment.Folder { return attachment.FolderIn(s.dir) }

// Board is the file with the tasks of the project of the chat, which its agent reads. It is
// written anew for each message, see [ConversationStore.WriteBoard].
func (s *ConversationStore) Board() string { return filepath.Join(s.dir, "board.json") }

// WriteBoard replaces the file. An agent may be reading it.
func (s *ConversationStore) WriteBoard(board []byte) error {
	return wholefile.Write(s.Board(), board, 0o644)
}

// AppendMessage appends a message to the JSONL conversation log.
func (s *ConversationStore) AppendMessage(msg Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return jsonlines.Append(filepath.Join(s.dir, messagesFile), msg)
}

// maxMessageBytes is the longest message that is read. One of an agent carries everything
// that the agent did for it, which can be some megabytes.
const maxMessageBytes = 32 * 1024 * 1024

// Messages reads all messages from the JSONL log in order. One that cannot be read, or is
// too long, is left out with a warning.
func (s *ConversationStore) Messages() ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return jsonlines.Read[Message](filepath.Join(s.dir, messagesFile), maxMessageBytes, func(line int, why error) {
		slog.Warn("a chat is shown without a message that cannot be read", "file", filepath.Join(s.dir, messagesFile), "line", line, "error", why)
	})
}

const replyStopped = "The reply was stopped before it was complete."

// Note is what Wallfacer itself says in a chat, about the subject of a message.
func Note(content, focusedSpec, focusedTask string) Message {
	return Message{
		Role:        "system",
		Content:     content,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: focusedSpec,
		FocusedTask: focusedTask,
	}
}

// Stopped is what a chat says under a reply that did not come to its end.
func Stopped(focusedSpec, focusedTask string) Message {
	return Note(replyStopped, focusedSpec, focusedTask)
}

// stopReply says that the reply to a message was stopped, unless there is one. It reports
// false when the message is not in the chat.
func (s *ConversationStore) stopReply(to string) (asked bool, err error) {
	messages, err := s.Messages()
	at := slices.IndexFunc(messages, func(m Message) bool { return m.ID == to })
	if err != nil || at < 0 {
		return false, err
	}
	if slices.ContainsFunc(messages[at:], func(m Message) bool { return m.Role == "assistant" || m.Content == replyStopped }) {
		return true, nil
	}
	return true, s.AppendMessage(Stopped(messages[at].FocusedSpec, messages[at].FocusedTask))
}

// Clear removes the messages with their files and what became of their changes, and the session,
// starting a fresh conversation.
func (s *ConversationStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	errs := []error{os.RemoveAll(string(s.Files()))}
	for _, name := range []string{messagesFile, sessionFile, changesFile} {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SaveSession atomically writes the session info file.
func (s *ConversationStore) SaveSession(info ResumeInfo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return wholefile.WriteJSON(filepath.Join(s.dir, sessionFile), info, 0o644)
}

// LoadSession reads the session info file. Returns a zero-value
// ResumeInfo and nil error if the file does not exist.
func (s *ConversationStore) LoadSession() (ResumeInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := wholefile.Read(filepath.Join(s.dir, sessionFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ResumeInfo{}, nil
		}
		return ResumeInfo{}, err
	}
	var info ResumeInfo
	if err := json.Unmarshal(data, &info, jsonopt.Read); err != nil {
		return ResumeInfo{}, err
	}
	return info, nil
}

// asked returns the comments that the agent was asked about.
func (s *ConversationStore) asked() (asked []comments.Asked, err error) {
	messages, err := s.Messages()
	for _, m := range messages {
		asked = append(asked, m.Comments...)
	}
	return asked, err
}

// BuildHistoryContext creates a text summary of prior conversation messages
// that can be prepended to a prompt when starting a fresh session (e.g. after
// a stale session is cleared). Returns empty string if no history exists.
func (s *ConversationStore) BuildHistoryContext() string {
	msgs, err := s.Messages()
	if err != nil || len(msgs) == 0 {
		return ""
	}

	// Cap to last 20 messages to avoid blowing the context window.
	if len(msgs) > 20 {
		msgs = msgs[len(msgs)-20:]
	}

	var b strings.Builder
	b.WriteString("[Previous conversation context — session was reset]\n\n")
	for _, m := range msgs {
		switch m.Role {
		case "user":
			b.WriteString("User: ")
		case "system":
			b.WriteString("Wallfacer: ")
		default:
			b.WriteString("Assistant: ")
		}
		content := s.Files().Tell(sanitize.Truncate(m.Said(), 500), m.Files)
		b.WriteString(content)
		b.WriteString("\n\n")
	}
	return b.String()
}
