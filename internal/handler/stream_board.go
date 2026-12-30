// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
)

// eventID names a change of the board's tasks. The numbers of a store start
// again whenever it is opened, so the id also says which workspace and which
// opening the number belongs to.
func (b *Board) eventID(seq int64) string {
	return b.key + ":" + b.store.OpenID() + ":" + strconv.FormatInt(seq, 10)
}

// missed returns what has changed since the event with the given id, and false
// when that cannot be told.
func (b *Board) missed(eventID string) ([]pubsub.Sequenced[store.TaskDelta], bool) {
	_, number, _ := strings.CutLast(eventID, ":")
	seq, err := strconv.ParseInt(number, 10, 64)
	if err != nil || b.eventID(seq) != eventID {
		return nil, false
	}
	deltas, tooOld := b.store.DeltasSince(seq)
	return deltas, !tooOld
}

// boardStream sends one client the tasks of a board.
type boardStream struct {
	*Board
	out             *sse.Writer
	viewer          *store.Principal // who sees the tasks; nil for all of them
	includeArchived bool

	sent   int64             // number of the last change the client knows
	counts []taskCounts      // what it knows of all workspaces
	apps   []preview.State   // what it knows of the previews
	agents []atwork.Agent    // and of the agents that work
	wrong  *int              // how many errors in production it knows of
	desk   *desk.Desk        // whose board of a team it knows, or nil
	heard  int64             // the last change of that
	rules  *boardRules       // which it knows
	ruled  bool              // whether it knows any, or that there are none
	known  []project.Project // the projects that it knows
	shown  *workspaceState   // what it knows of the workspace itself
}

// catchUp brings the client up to date: by the changes since the event it
// received last, or else by a snapshot.
func (s *boardStream) catchUp(ctx context.Context, lastEventID string) error {
	missed, ok := s.missed(lastEventID)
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
	tasks, seq, err := s.store.ListTasksAndSeq(ctx, s.viewer, s.includeArchived)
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
	return s.out.EventID(s.eventID(seq), "snapshot", data)
}

// change passes on a change unless the client knows it already or may not see the
// task.
func (s *boardStream) change(delta pubsub.Sequenced[store.TaskDelta]) error {
	if delta.Seq <= s.sent || !s.viewer.Sees(delta.Value.Task) {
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
	return s.out.EventID(s.eventID(delta.Seq), name, data)
}

// sendTeam sends what is new on the board of the team that the workspace shows, and null
// when it shows none any more.
func (s *boardStream) sendTeam() error {
	now := s.Board.desk.Load()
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
	now := s.boardRules()
	if s.ruled && reflect.DeepEqual(s.rules, now) {
		return nil
	}
	s.rules, s.ruled = now, true
	return s.out.JSON("rules", now)
}

// sendProjects sends the projects of the workspace unless the client knows them.
func (s *boardStream) sendProjects(ctx context.Context) error {
	now, err := s.store.Projects().List()
	if err != nil {
		logger.Handler.WarnContext(ctx, "a page does not know the projects", "workspace", s.id, "error", err)
		return nil
	}
	if reflect.DeepEqual(s.known, now) {
		return nil
	}
	s.known = now
	return s.out.JSON("projects", now)
}

// taskCounts says how many tasks of a workspace are at work and how many wait for
// a person, which one that has failed does as well. A workspace without either is not mentioned.
//
//ts:export TaskCounts
type taskCounts struct {
	Workspace  string `json:"workspace"` // its id
	InProgress int    `json:"in_progress"`
	Waiting    int    `json:"waiting"`
}

// sendCounts sends the counts of all open workspaces unless the client knows
// them.
func (s *boardStream) sendCounts() error {
	counts := s.taskCounts(s.viewer)
	if s.counts != nil && slices.Equal(s.counts, counts) {
		return nil
	}
	s.counts = counts
	return s.out.JSON("counts", counts)
}

// taskCounts counts the tasks of all open workspaces that the viewer may see,
// which leaves out the workspaces of others.
func (h *Handler) taskCounts(viewer *store.Principal) []taskCounts {
	counts := []taskCounts{}
	for _, open := range h.workspace.Opened() {
		n := open.Store.CountForPrincipal(viewer)
		c := taskCounts{Workspace: open.WorkspaceID, InProgress: n.AtWork, Waiting: n.Waiting}
		if c.InProgress+c.Waiting > 0 {
			counts = append(counts, c)
		}
	}
	slices.SortFunc(counts, func(a, b taskCounts) int { return strings.Compare(a.Workspace, b.Workspace) })
	return counts
}

// sendAgents sends the agents that work in the workspace unless the client knows them. Those
// that work at something that the viewer may not see are left out.
func (s *boardStream) sendAgents(ctx context.Context) error {
	now := slices.DeleteFunc(s.runner.AtWork().In(s.id), func(a atwork.Agent) bool { return s.hides(ctx, a.Piece) })
	if s.agents != nil && reflect.DeepEqual(s.agents, now) {
		return nil
	}
	s.agents = now
	return s.out.JSON("agents", now)
}

func (s *boardStream) hides(ctx context.Context, at atwork.Piece) bool {
	switch at.Kind {
	case atwork.Task:
		id, err := uuid.Parse(at.ID)
		if err != nil {
			return true
		}
		_, sees := s.store.FindTask(ctx, s.viewer, id)
		return !sees
	case atwork.Chat:
		return s.chatHiddenFrom(ctx, at.ID)
	default:
		return false
	}
}
