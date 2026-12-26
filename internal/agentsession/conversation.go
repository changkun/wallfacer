// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/atomicfile"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Message is a single entry in the agent-session conversation log.
//
//ts:export ChatMessage
type Message struct {
	ID          string    `json:"id,omitempty"`           // of what a person sent
	Role        string    `json:"role"`                   // "user" or "assistant"
	Content     string    `json:"content"`                // message text
	Timestamp   time.Time `json:"timestamp"`              // when the message was recorded
	FocusedSpec string    `json:"focused_spec,omitempty"` // spec path focused at the time (spec-mode)
	FocusedTask string    `json:"focused_task,omitempty"` // task ID focused at the time (task-mode)
	RawOutput   string    `json:"raw_output,omitempty"`   // raw NDJSON output (assistant only)
	// Files came with what a person sent.
	Files []attachment.File `json:"files,omitempty"`
	// PlanRound, when non-zero, identifies the plan git commit this
	// assistant message produced — the commit carries a matching
	// `Plan-Round: N` trailer and a `<primary-path>(plan): …` subject.
	// Zero means the round wrote nothing to specs/ (or the message is
	// from a user). Undo affordances key off this field.
	PlanRound int `json:"plan_round,omitzero"`
}

// ResumeInfo is what the next message of a chat goes on with.
type ResumeInfo struct {
	SessionID   string     `json:"session_id"`             // the conversation, as its harness calls it
	Harness     harness.ID `json:"harness,omitempty"`      // the one that has it; earlier versions do not say
	LastActive  time.Time  `json:"last_active"`            // last interaction timestamp
	FocusedSpec string     `json:"focused_spec,omitempty"` // last focused spec path (spec-mode)
	FocusedTask string     `json:"focused_task,omitempty"` // last focused task ID (task-mode)
}

// KnownTo returns the session that a harness can go on with, or nothing when it has none:
// the conversation is then told to it again, see [ConversationStore.BuildHistoryContext].
func (i ResumeInfo) KnownTo(id harness.ID) string {
	if i.Harness != "" && i.Harness != id {
		return ""
	}
	return i.SessionID
}

// ConversationStore persists agent-session chat messages and session state
// to ~/.wallfacer/agent-sessions/<fingerprint>/. Messages are stored as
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
// created if it does not exist. Prior callers that used a
// (configDir, fingerprint) pair now compose the path themselves — most
// code should go through [Manager] so that the multi-thread
// layout (threads/<id>/) is used.
func NewConversationStore(dir string) (*ConversationStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &ConversationStore{dir: dir}, nil
}

// Files is where the files are that came with the messages.
func (s *ConversationStore) Files() attachment.Folder { return attachment.FolderIn(s.dir) }

// AppendMessage appends a message to the JSONL conversation log.
func (s *ConversationStore) AppendMessage(msg Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	line, err := json.Marshal(msg, jsonopt.Write)
	if err != nil {
		return err
	}
	line = append(line, '\n')

	f, err := os.OpenFile(filepath.Join(s.dir, messagesFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(line)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// Messages reads all messages from the JSONL log in order.
// Malformed lines are skipped with a log warning.
func (s *ConversationStore) Messages() ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(filepath.Join(s.dir, messagesFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	return readMessages(f, maxMessageBytes)
}

// maxMessageBytes caps the size of a single JSONL record. A single assistant
// message carries the entire raw NDJSON stream for that round in its raw_output
// field, which can easily exceed the default 64 KiB Scanner token limit; 32 MiB
// covers even lengthy agent transcripts. A record over the cap is skipped, not
// fatal.
const maxMessageBytes = 32 * 1024 * 1024

// readMessages parses newline-delimited Message records from r. Malformed lines
// are skipped with a warning. A record longer than maxLen is skipped (drained to
// the next newline) rather than halting the read: bufio.Scanner cannot resume
// after ErrTooLong, so a single oversized record would otherwise truncate the
// entire rest of the history.
func readMessages(r io.Reader, maxLen int) ([]Message, error) {
	var msgs []Message
	// 1 MiB read buffer keeps ReadLine fragment churn low for ordinary records
	// while still allowing lines far larger than the buffer via isPrefix.
	br := bufio.NewReaderSize(r, 1024*1024)
	lineNum := 0
	for {
		lineNum++
		line, oversized, err := readLogicalLine(br, maxLen)
		switch {
		case oversized:
			slog.Warn("conversation: skipping oversized record",
				"line", lineNum, "file", messagesFile, "limit_bytes", maxLen)
		case len(line) > 0:
			var m Message
			if uerr := json.Unmarshal(line, &m, jsonopt.Read); uerr != nil {
				slog.Warn("conversation: skipping malformed line",
					"line", lineNum, "file", messagesFile, "err", uerr)
			} else {
				msgs = append(msgs, m)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return msgs, nil
			}
			return msgs, err
		}
	}
}

// readLogicalLine reads one newline-terminated line from br using ReadLine, so a
// line larger than the read buffer is assembled from fragments without buffering
// the whole oversized record up front (unlike ReadBytes/ReadString). If the line
// exceeds maxLen, it is drained to the newline and (nil, true, nil) is returned.
// On the final line without a trailing newline the line is returned with a nil
// error; io.EOF is reported on the subsequent call.
func readLogicalLine(br *bufio.Reader, maxLen int) (line []byte, oversized bool, err error) {
	var buf []byte
	for {
		frag, isPrefix, e := br.ReadLine()
		if e != nil {
			if len(buf) > 0 {
				return buf, oversized, nil
			}
			return nil, oversized, e
		}
		if !oversized && len(buf)+len(frag) > maxLen {
			oversized = true
			buf = nil
		}
		if !oversized {
			buf = append(buf, frag...)
		}
		if !isPrefix {
			return buf, oversized, nil
		}
	}
}

// Clear removes the message log, the files and the session file, starting a fresh
// conversation.
func (s *ConversationStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	errs := []error{os.RemoveAll(string(s.Files()))}
	for _, name := range []string{messagesFile, sessionFile} {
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
	return atomicfile.WriteJSON(filepath.Join(s.dir, sessionFile), info, 0o644)
}

// LoadSession reads the session info file. Returns a zero-value
// ResumeInfo and nil error if the file does not exist.
func (s *ConversationStore) LoadSession() (ResumeInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(filepath.Join(s.dir, sessionFile))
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
		if m.Role == "user" {
			b.WriteString("User: ")
		} else {
			b.WriteString("Assistant: ")
		}
		content := s.Files().Tell(sanitize.Truncate(m.Content, 500), m.Files)
		b.WriteString(content)
		b.WriteString("\n\n")
	}
	return b.String()
}

// ExtractSessionID scans NDJSON output for the first session_id or thread_id
// field. Returns empty string if not found.
func ExtractSessionID(raw []byte) string {
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			SessionID string `json:"session_id"`
			ThreadID  string `json:"thread_id"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) == nil {
			if obj.SessionID != "" {
				return obj.SessionID
			}
			if obj.ThreadID != "" {
				return obj.ThreadID
			}
		}
	}
	return ""
}

// ExtractResultText scans NDJSON output for the response text.
// It checks both the "result" line (type=result) and "assistant" lines
// (type=assistant with message.content[].text). Returns the result text
// if found, otherwise concatenated assistant message text.
func ExtractResultText(raw []byte) string {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")

	// First pass: look for a "result" line (most reliable).
	for _, line := range slices.Backward(lines) {
		line := strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) == nil && obj.Type == "result" && obj.Result != "" {
			return obj.Result
		}
	}

	// Fallback: extract text from assistant message content blocks.
	var text strings.Builder
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) == nil && obj.Type == "assistant" {
			for _, c := range obj.Message.Content {
				if c.Type == "text" && c.Text != "" {
					text.WriteString(c.Text)
				}
			}
		}
	}
	return text.String()
}

// HasResult reports whether raw holds the line that ends an agent's answer.
func HasResult(raw []byte) bool {
	for line := range bytes.Lines(raw) {
		var obj struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &obj, jsonopt.Read) == nil && obj.Type == "result" {
			return true
		}
	}
	return false
}

// IsStaleSessionError checks if the NDJSON error result indicates a missing
// or expired session by inspecting the structured error fields.
func IsStaleSessionError(raw []byte) bool {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for _, line := range slices.Backward(lines) {
		line := strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			Type    string   `json:"type"`
			IsError bool     `json:"is_error"`
			Subtype string   `json:"subtype"`
			Errors  []string `json:"errors"`
			Result  string   `json:"result"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) != nil || obj.Type != "result" || !obj.IsError {
			continue
		}
		// Check errors array and result text for session-related failures.
		for _, e := range obj.Errors {
			if strings.Contains(e, "session") {
				return true
			}
		}
		if strings.Contains(obj.Result, "session ID") {
			return true
		}
	}
	return false
}

// IsErrorResult checks if the NDJSON output contains an error result.
func IsErrorResult(raw []byte) bool {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for _, line := range slices.Backward(lines) {
		line := strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var obj struct {
			Type    string `json:"type"`
			IsError bool   `json:"is_error"`
		}
		if json.Unmarshal([]byte(line), &obj, jsonopt.Read) == nil && obj.Type == "result" {
			return obj.IsError
		}
	}
	return false
}
