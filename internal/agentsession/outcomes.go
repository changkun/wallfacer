// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// changesFile has what became of the changes that a chat asked for. The messages are only added
// to, so it is not with them.
const changesFile = "changes.json"

// settled is what became of a change.
type settled struct {
	ID    string      `json:"id"`
	State ChangeState `json:"state"`
	Why   string      `json:"why,omitempty"`
	// Tell is what the agent has not been told of it yet, or empty.
	Tell string `json:"tell,omitempty"`
}

// Settle keeps what became of changes, and has the agent told with its next message.
func (s *ConversationStore) Settle(changes ...Change) error {
	if len(changes) == 0 {
		return nil
	}
	return s.changeSettled(func(all []settled) []settled {
		for _, c := range changes {
			tell := c.Said() + ": done"
			if c.State == ChangeRefused {
				tell = c.Said() + ": not done. " + c.Why
			}
			all = slices.DeleteFunc(all, func(kept settled) bool { return kept.ID == c.ID })
			all = append(all, settled{c.ID, c.State, c.Why, tell})
		}
		return all
	})
}

// Settled gives the changes of messages the state that is kept of them.
func (s *ConversationStore) Settled(messages []Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.settled()
	if err != nil {
		return err
	}
	for _, m := range messages {
		for i := range m.Changes {
			c := &m.Changes[i]
			if at := slices.IndexFunc(all, func(kept settled) bool { return kept.ID == c.ID }); at >= 0 {
				c.State, c.Why = all[at].State, all[at].Why
			}
		}
	}
	return nil
}

// News is what the agent has to be told of its changes, one to a line.
type News struct {
	Text string
	of   []string
}

// News returns what became of changes since the agent was told last.
func (s *ConversationStore) News() (News, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.settled()
	var news News
	for _, kept := range all {
		if kept.Tell != "" {
			news.of, news.Text = append(news.of, kept.ID), news.Text+"- "+kept.Tell+"\n"
		}
	}
	return news, err
}

// Told says that the agent knows the news.
func (s *ConversationStore) Told(news News) error {
	if len(news.of) == 0 {
		return nil
	}
	return s.changeSettled(func(all []settled) []settled {
		for i := range all {
			if slices.Contains(news.of, all[i].ID) {
				all[i].Tell = ""
			}
		}
		return all
	})
}

func (s *ConversationStore) changeSettled(change func([]settled) []settled) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.settled()
	if err != nil {
		return err
	}
	return wholefile.WriteJSON(filepath.Join(s.dir, changesFile), change(all), 0o644)
}

// settled reads the file. s.mu is held.
func (s *ConversationStore) settled() (all []settled, err error) {
	data, err := wholefile.Read(filepath.Join(s.dir, changesFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err == nil:
		err = json.Unmarshal(data, &all, jsonopt.Read)
	}
	if err != nil {
		return nil, fmt.Errorf("read what became of the changes of a chat: %w", err)
	}
	return all, nil
}
