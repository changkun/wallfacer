// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/store"
)

// EventID names a change of the board's tasks. The numbers of a store start
// again whenever it is opened, so the id also says which workspace and which
// opening the number belongs to.
func (b *Board) EventID(seq int64) string {
	return b.key + ":" + b.Store.OpenID() + ":" + strconv.FormatInt(seq, 10)
}

// MissedSince returns what has changed since the event with the given id, and false
// when that cannot be told.
func (b *Board) MissedSince(eventID string) ([]pubsub.Sequenced[store.TaskDelta], bool) {
	_, number, _ := strings.CutLast(eventID, ":")
	seq, err := strconv.ParseInt(number, 10, 64)
	if err != nil || b.EventID(seq) != eventID {
		return nil, false
	}
	deltas, tooOld := b.Store.DeltasSince(seq)
	return deltas, !tooOld
}

// TaskCounts says how many tasks of a workspace are at work and how many wait for
// a person, which one that has failed does as well. A workspace without either is not mentioned.
//
//ts:export TaskCounts
type TaskCounts struct {
	Workspace  string `json:"workspace"` // its id
	InProgress int    `json:"in_progress"`
	Waiting    int    `json:"waiting"`
}

// TaskCounts counts the tasks of all open workspaces.
func (a *App) TaskCounts() []TaskCounts {
	counts := []TaskCounts{}
	for _, open := range a.Workspaces.Opened() {
		n := open.Store.CountOpen()
		c := TaskCounts{Workspace: open.WorkspaceID, InProgress: n.AtWork, Waiting: n.Waiting}
		if c.InProgress+c.Waiting > 0 {
			counts = append(counts, c)
		}
	}
	slices.SortFunc(counts, func(x, y TaskCounts) int { return strings.Compare(x.Workspace, y.Workspace) })
	return counts
}
