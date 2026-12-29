// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

type wall struct {
	LandedLately int `json:"landed_lately"`
	Bricks       []struct {
		ID       uuid.UUID `json:"id"`
		Title    string    `json:"title"`
		WorkedMS int64     `json:"worked_ms"`
		LandedAt time.Time `json:"landed_at"`
	} `json:"bricks"`
}

func (a *api) wall(t *testing.T) wall {
	t.Helper()
	rec := a.do(http.MethodGet, "/tasks/wall", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[wall](t, rec)
}

func (w wall) titles() string {
	said := ""
	for _, b := range w.Bricks {
		said += b.Title + ", "
	}
	return said
}

// A brick is a task that has landed, in the archive too, and the wall is laid from the first one on.
func TestWall(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		if w := a.wall(t); w.Bricks == nil || len(w.Bricks) != 0 || w.LandedLately != 0 {
			t.Errorf("where nothing has landed the wall is %+v", w)
		}
		first := a.makes(t, "first", store.TaskStatusDone)
		time.Sleep(8 * 24 * time.Hour)
		at := time.Now()
		a.makes(t, "second", store.TaskStatusDone)
		time.Sleep(time.Hour)
		a.makes(t, "waits", store.TaskStatusWaiting)
		a.makes(t, "given up", store.TaskStatusCancelled)
		wantReply(t, a.do(http.MethodPatch, "/tasks/"+first.String(), `{"archived":true}`), http.StatusOK, "")
		w := a.wall(t)
		if w.titles() != "first, second, " || w.LandedLately != 1 || w.Bricks[0].ID != first || !w.Bricks[1].LandedAt.Equal(at) {
			t.Errorf("the wall is %+v", w)
		}
	})
}

// The bricks stay where they are on a page until so many have landed that the first ones go.
func TestWall_BeginsWithTheSameTaskForAWhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		landed := 0
		land := func(until int) wall {
			for ; landed < until; landed++ {
				time.Sleep(time.Second)
				a.makes(t, fmt.Sprintf("task %d", landed), store.TaskStatusDone)
			}
			return a.wall(t)
		}
		for _, c := range []struct{ landed, first int }{{200, 0}, {201, 100}} {
			w := land(c.landed)
			if len(w.Bricks) != c.landed-c.first || w.Bricks[0].Title != fmt.Sprintf("task %d", c.first) || w.LandedLately != c.landed {
				t.Errorf("after %d tasks there are %d bricks from %q on, and %d landed lately", c.landed, len(w.Bricks), w.Bricks[0].Title, w.LandedLately)
			}
		}
	})
}

func TestWall_OfAnotherPersonIsHidden(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.signIn(t, "alice", "")
	a.makes(t, "the work of alice", store.TaskStatusDone)
	if w := a.wall(t); w.titles() != "the work of alice, " {
		t.Errorf("the wall of alice is %+v", w)
	}
	a.signIn(t, "bob", "")
	if w := a.wall(t); len(w.Bricks) != 0 || w.LandedLately != 0 {
		t.Errorf("the wall of bob is %+v", w)
	}
}
