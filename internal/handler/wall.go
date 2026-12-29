// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// wall is what has been built in a workspace.
//
//ts:export Wall
type wall struct {
	// LandedLately counts the tasks that landed in the last seven days.
	LandedLately int `json:"landed_lately"`
	// Bricks are the tasks that landed last, the first of them first.
	Bricks []wallBrick `json:"bricks"`
}

// wallBrick is a task that has landed.
//
//ts:export WallBrick
type wallBrick struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	WorkedMS int64     `json:"worked_ms"` // by the agents
	LandedAt time.Time `json:"landed_at"`
}

const (
	// wallBlock is how many tasks land until the wall begins with another one. A page lays the
	// bricks from the first one on, so all of them move when that is another.
	wallBlock = 100
	lately    = 7 * 24 * time.Hour
)

// GetWall answers GET …/tasks/wall with the last tasks that landed and still count as done.
func (b *Board) GetWall(w http.ResponseWriter, r *http.Request) {
	landed := slices.DeleteFunc(b.landedSince(r.Context(), principalFromRequest(r), time.Time{}), func(t store.Task) bool {
		return t.Status != store.TaskStatusDone
	})
	slices.Reverse(landed)
	answer := wall{Bricks: []wallBrick{}}
	since := time.Now().Add(-lately)
	first := max(0, (len(landed)-1)/wallBlock-1) * wallBlock
	for i, t := range landed {
		at := lastLanding(&t)
		if at.After(since) {
			answer.LandedLately++
		}
		if i >= first {
			answer.Bricks = append(answer.Bricks, wallBrick{ID: t.ID, Title: t.Label(), WorkedMS: t.WorkedMS, LandedAt: at})
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}
