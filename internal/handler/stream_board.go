// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"reflect"
	"slices"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
)

// boardStream sends one client the tasks of a board.
type boardStream struct {
	*Board
	out             *sse.Writer
	includeArchived bool

	sent   int64                // number of the last change the client knows
	counts []core.TaskCounts    // what it knows of all workspaces
	apps   []preview.State      // what it knows of the previews
	agents []atwork.Agent       // and of the agents that work
	desk   *desk.Desk           // whose board of a team it knows, or nil
	heard  int64                // the last change of that
	rules  *core.BoardRules     // which it knows
	ruled  bool                 // whether it knows any, or that there are none
	known  []core.ProjectHere   // the projects that it knows
	shown  *core.WorkspaceState // what it knows of the workspace itself
}

// catchUp brings the client up to date: by the changes since the event it
// received last, or else by a snapshot.
func (s *boardStream) catchUp(ctx context.Context, lastEventID string) error {
	missed, ok := s.MissedSince(lastEventID)
	if !ok {
		return s.sendSnapshot(ctx)
	}
	for _, delta := range missed {
		if err := s.change(delta); err != nil {
			return err
		}
	}
	return nil
}

func (s *boardStream) sendSnapshot(ctx context.Context) error {
	tasks, seq, err := s.Store.ListTasksAndSeq(ctx, s.includeArchived)
	if err != nil {
		return err
	}
	parts := []store.Task{}
	tasks = slices.DeleteFunc(tasks, func(t store.Task) bool {
		if t.IsPart() {
			parts = append(parts, t)
		}
		return t.IsPart()
	})
	data, err := json.Marshal(tasks, jsonopt.Answer)
	if err != nil {
		return err
	}
	// First, because only the snapshot has an id: whoever knows that has the parts too.
	if err := s.out.JSON("parts", parts); err != nil {
		return err
	}
	s.sent = seq
	return s.out.EventID(s.EventID(seq), "snapshot", data)
}

// change passes on a change unless the client knows it already.
func (s *boardStream) change(delta pubsub.Sequenced[store.TaskDelta]) error {
	if delta.Seq <= s.sent {
		return nil
	}
	name, body := "task-updated", any(delta.Value.Task)
	switch {
	case delta.Value.Deleted:
		name, body = "task-deleted", map[string]string{"id": delta.Value.Task.ID.String()}
	case delta.Value.Task.IsPart():
		name = "part-updated"
	}
	data, err := json.Marshal(body, jsonopt.Answer)
	if err != nil {
		return err
	}
	s.sent = delta.Seq
	return s.out.EventID(s.EventID(delta.Seq), name, data)
}

// sendTeam sends what is new on the board of the team that the workspace shows, and null
// when it shows none any more.
func (s *boardStream) sendTeam() error {
	now := s.Desk()
	if now != s.desk {
		s.desk, s.heard = now, -1
		if now == nil {
			return s.out.JSON("team", nil)
		}
	}
	if now == nil {
		return nil
	}
	news, last := now.News(max(0, s.heard))
	if last == s.heard {
		return nil
	}
	s.heard = last
	return s.out.JSON("team", news)
}

// sendRules sends the rules that hold for the workspace unless the client knows them, and
// null when there are none.
func (s *boardStream) sendRules() error {
	now := s.BoardRules()
	if s.ruled && reflect.DeepEqual(s.rules, now) {
		return nil
	}
	s.rules, s.ruled = now, true
	return s.out.JSON("rules", now)
}

// sendProjects sends the projects of the workspace unless the client knows them.
func (s *boardStream) sendProjects(ctx context.Context) error {
	now, err := s.ProjectsHere()
	if err != nil {
		logger.Handler.WarnContext(ctx, "a page does not know the projects", "workspace", s.ID(), "error", err)
		return nil
	}
	if reflect.DeepEqual(s.known, now) {
		return nil
	}
	s.known = now
	return s.out.JSON("projects", now)
}

// sendCounts sends the counts of all open workspaces unless the client knows
// them.
func (s *boardStream) sendCounts() error {
	counts := s.TaskCounts()
	if s.counts != nil && slices.Equal(s.counts, counts) {
		return nil
	}
	s.counts = counts
	return s.out.JSON("counts", counts)
}

// sendAgents sends the agents that work in the workspace unless the client knows them.
func (s *boardStream) sendAgents() error {
	now := s.Runner.AtWork().In(s.ID())
	if s.agents != nil && reflect.DeepEqual(s.agents, now) {
		return nil
	}
	s.agents = now
	return s.out.JSON("agents", now)
}
