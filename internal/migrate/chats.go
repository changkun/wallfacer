// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

const (
	messagesFile = "messages.jsonl"
	sessionFile  = "session.json"
	chatsFile    = "threads.json"
)

// convertChats converts the chats of all workspaces. Each workspace has a folder of them.
func (m *migration) convertChats() error {
	chats := filepath.Join(m.Config, "agent-sessions")
	if err := m.moveChats(filepath.Join(m.Config, "planning"), chats); err != nil {
		return err
	}
	workspaces, err := foldersIn(chats)
	if err != nil {
		return err
	}
	for _, dir := range workspaces {
		if err := m.listOnlyChat(dir); err != nil {
			return fmt.Errorf("list the one chat in %s: %w", dir, err)
		}
		each, err := foldersIn(filepath.Join(dir, "threads"))
		if err != nil {
			return err
		}
		for _, chat := range each {
			if err := errors.Join(m.config.replaceLines(filepath.Join(chat, messagesFile), convertMessage), m.nameHarness(filepath.Join(chat, sessionFile))); err != nil {
				return err
			}
		}
		if err := m.config.replaceLines(filepath.Join(dir, "usage.jsonl"), nameActivity("agent-session")); err != nil {
			return err
		}
	}
	return nil
}

// moveChats renames the folder of all chats. When both are there, the old one has nothing
// that anybody still reads.
func (m *migration) moveChats(from, to string) error {
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, m.config.move(from))
	}
	if err := wholefile.Rename(from, to); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// listOnlyChat makes a list of the only chat that a workspace had: its files were where the
// list is. The list is written last, and without one the chat is copied again.
func (m *migration) listOnlyChat(dir string) error {
	only := []string{filepath.Join(dir, messagesFile), filepath.Join(dir, sessionFile)}
	_, err := os.Stat(filepath.Join(dir, chatsFile))
	if errors.Is(err, fs.ErrNotExist) {
		err = listChat(dir, only)
	}
	for _, file := range only {
		if err == nil {
			err = m.config.move(file)
		}
	}
	return err
}

func listChat(dir string, files []string) error {
	id := uuid.NewString()
	copied := false
	for _, file := range files {
		content, err := wholefile.Read(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		to := filepath.Join(dir, "threads", id, filepath.Base(file))
		if err == nil {
			err = os.MkdirAll(filepath.Dir(to), 0o755)
		}
		if err == nil {
			err = wholefile.Write(to, content, 0o644)
		}
		if err != nil {
			return err
		}
		copied = true
	}
	if !copied {
		return nil
	}
	now := time.Now().UTC()
	return wholefile.WriteJSON(filepath.Join(dir, chatsFile), map[string]any{
		"version": 1, "threads": []any{map[string]any{"id": id, "name": "Chat 1", "created": now, "updated": now}},
	}, 0o644)
}

// convertMessage gives an answer the events that its agent has made, in place of what the
// program printed.
func convertMessage(line []byte) (*record, error) {
	if !bytes.Contains(line, []byte(`"raw_output"`)) {
		return nil, nil
	}
	var was struct {
		Events  string `json:"events"`
		Printed string `json:"raw_output"`
	}
	r, err := parse(line, &was)
	if err != nil {
		return nil, err
	}
	if was.Events == "" && was.Printed != "" {
		r.set("events", eventsOfAnswer(was.Printed))
	}
	r.drop("raw_output")
	return r, nil
}

// ofChats is the harness that chats of the first versions ran on. What they kept of an answer
// has its form, whatever the program was.
const ofChats harness.ID = "claude"

// eventsOfAnswer reads the output that was kept for an answer. A fault that Wallfacer had found stands in it in that form as well,
// with two fields of its own.
func eventsOfAnswer(printed string) string {
	var events strings.Builder
	agent := harness.Listen(ofChats, &events)
	for line := range strings.Lines(printed) {
		var fault struct {
			Result string `json:"result"`
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}
		if json.Unmarshal([]byte(line), &fault, jsonopt.Read) == nil && fault.Code != "" {
			agent.Tell(harness.Event{Kind: harness.KindError, Text: fault.Result, Code: fault.Code, Detail: fault.Detail})
			continue
		}
		_, _ = agent.Write([]byte(line)) // a listener takes everything
	}
	agent.End()
	return events.String()
}

// nameHarness has a chat say whose session it goes on with. Another harness does not know the
// session, and is told what was said before.
func (m *migration) nameHarness(file string) error {
	return m.config.replaceRecord(file, func(raw []byte) (*record, error) {
		var was struct {
			Session string `json:"session_id"`
			Harness string `json:"harness"`
		}
		r, err := parse(raw, &was)
		if err == nil && was.Session != "" && was.Harness == "" {
			r.set("harness", ofChats)
		}
		return r, err
	})
}

// replaceRecord converts a file that holds one record. One that cannot be read stays as it is,
// and so does one that is not there.
func (a *aside) replaceRecord(file string, convert func(raw []byte) (*record, error)) error {
	raw, err := wholefile.Read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	r, err := convert(raw)
	if err != nil {
		logger.Main.Warn("a file that cannot be read stays as it is", "file", file, "error", err)
		return nil
	}
	if !r.changed {
		return nil
	}
	is, err := r.file()
	if err != nil {
		return err
	}
	return a.replace(file, is)
}

// nameActivity has each account of tokens say what they were used for. The first accounts did
// not, because there was only one kind of them.
func nameActivity(only string) func(line []byte) (*record, error) {
	return func(line []byte) (*record, error) {
		if len(bytes.TrimSpace(line)) == 0 {
			return nil, nil
		}
		var was struct {
			Activity string `json:"sub_agent"`
		}
		r, err := parse(line, &was)
		if err == nil && was.Activity == "" {
			r.set("sub_agent", only)
		}
		return r, err
	}
}

// foldersIn returns the paths of the folders in one, and none when it is not there.
func foldersIn(dir string) ([]string, error) {
	entries, err := folderlist.Read(dir)
	if err != nil {
		return nil, err
	}
	var folders []string
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, filepath.Join(dir, e.Name()))
		}
	}
	return folders, nil
}
