// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/tablestest"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// steps use everything that can be done with a board on which there are two tasks.
var steps = map[string]func(b *team, first, second string) error{
	"List": func(b *team, _, _ string) error { _, err := b.List(b.Context(), b.ada); return err },
	"Look": func(b *team, _, _ string) error { _, err := b.Look(b.Context(), b.ada, b.board, 0); return err },
	"Task": func(b *team, first, _ string) error { _, err := b.Task(b.Context(), b.ada, b.board, first); return err },
	"Share": func(b *team, _, _ string) error {
		return b.Share(b.Context(), b.ada, teamboard.NewBoard{ID: uuid.NewString(), Name: "New", Keys: keys})
	},
	"Renew": func(b *team, _, _ string) error { return b.Renew(b.Context(), b.ada, b.board, keys) },
	"Show": func(b *team, _, _ string) error {
		_, err := b.Show(b.Context(), b.ada, teamboard.Found{Refused: []string{app}})
		return err
	},
	"Show, again": func(b *team, _, _ string) error {
		_, err := b.Show(b.Context(), b.ada, teamboard.Found{Keys: map[string]map[string]string{app: {b.board: keys[app]}, secret: {b.board: keys[secret]}}})
		return err
	},
	"Rename":   func(b *team, _, _ string) error { return b.Rename(b.Context(), b.ada, b.board, "New") },
	"HandOn":   func(b *team, _, _ string) error { return b.HandOn(b.Context(), b.ada, b.board, b.bob.Person) },
	"TakeDown": func(b *team, _, _ string) error { return b.TakeDown(b.Context(), b.ada, b.board) },
	"Write": func(b *team, first, _ string) error {
		_, err := b.Write(b.Context(), b.ada, b.board, teamboard.NewTask{Text: teamboard.Text{Text: "New", Needs: []string{first}}, Ask: b.bob.Person})
		return err
	},
	"Edit": func(b *team, first, second string) error {
		_, err := b.Edit(b.Context(), b.bob, b.board, second, teamboard.TextChange{Text: teamboard.Text{Text: "New", Needs: []string{first}}, Version: 1})
		return err
	},
	"Move":     func(b *team, first, second string) error { return b.Move(b.Context(), b.ada, b.board, first, second) },
	"Say":      func(b *team, first, _ string) error { return b.Say(b.Context(), b.ada, b.board, first, "What?") },
	"Withdraw": func(b *team, first, _ string) error { return b.Withdraw(b.Context(), b.ada, b.board, first) },
	"Take": func(b *team, first, _ string) error {
		return b.own(b.ada, first, teamboard.OwnerChange{Do: teamboard.Take})
	},
	"Ask": func(b *team, first, _ string) error {
		return b.own(b.ada, first, teamboard.OwnerChange{Do: teamboard.Ask, To: b.bob.Person})
	},
}

// What goes with the tasks of a board, on one that has some of it.
var otherSteps = map[string]func(b *team, first, note string, file teamboard.File) error{
	"Edit": func(b *team, first, _ string, _ teamboard.File) error {
		_, err := b.Edit(b.Context(), b.ada, b.board, first, teamboard.TextChange{Text: teamboard.Text{Text: "New"}, Version: 2})
		return err
	},
	"Withdraw": func(b *team, first, _ string, _ teamboard.File) error {
		return b.Withdraw(b.Context(), b.ada, b.board, first)
	},
	"Task": func(b *team, first, _ string, _ teamboard.File) error {
		_, err := b.Task(b.Context(), b.ada, b.board, first)
		return err
	},
	"KeepFile": func(b *team, _, _ string, _ teamboard.File) error {
		_, err := b.KeepFile(b.Context(), b.ada, b.board, uuid.New(), "b.txt", []byte("b"))
		return err
	},
	"OpenFile": func(b *team, _, _ string, file teamboard.File) error {
		_, _, err := b.OpenFile(b.Context(), b.ada, b.board, file.ID)
		return err
	},
	"PutProject": func(b *team, _, _ string, _ teamboard.File) error {
		_, err := b.PutProject(b.Context(), b.ada, b.board, teamboard.Project{ID: "p2", Name: "New"})
		return err
	},
	"HandOnProject": func(b *team, _, _ string, _ teamboard.File) error {
		return b.HandOnProject(b.Context(), b.ada, b.board, "p1", b.bob.Person)
	},
	"Notes": func(b *team, _, _ string, _ teamboard.File) error {
		_, err := b.Notes(b.Context(), b.ada, b.board)
		return err
	},
	"Note": func(b *team, _, note string, _ teamboard.File) error {
		_, err := b.Note(b.Context(), b.ada, b.board, note)
		return err
	},
	"PutNote": func(b *team, _, _ string, _ teamboard.File) error {
		_, err := b.PutNote(b.Context(), b.ada, b.board, uuid.NewString(), teamboard.NoteChange{})
		return err
	},
	"TakeNoteBack": func(b *team, _, note string, _ teamboard.File) error {
		return b.TakeNoteBack(b.Context(), b.ada, b.board, note)
	},
}

func TestWhatBelongsToTasksWhenTheStoreGoesAway(t *testing.T) {
	for name, do := range otherSteps {
		t.Run(name, func(t *testing.T) {
			goesAway(t, func(b *team) func() error {
				first, note, file := b.write(b.ada, "First"), b.share(b.ada, "Said"), b.file("a.txt", "a")
				_, err := b.Edit(b.Context(), b.ada, b.board, first, teamboard.TextChange{Text: teamboard.Text{Text: "First", Files: []teamboard.File{file}}, Version: 1})
				b.ok(err)
				_, err = b.PutProject(b.Context(), b.ada, b.board, teamboard.Project{ID: "p1", Name: "Search"})
				b.ok(err)
				return func() error { return do(b, first, note, file) }
			})
		})
	}
}

// goesAway has the store go away after each of the uses that something needs. ready prepares
// a board for it.
func goesAway(t *testing.T, ready func(b *team) (do func() error)) {
	for uses := 0; ; uses++ {
		store := &tablestest.Failing{Store: tables.NewMemory(), Uses: -1}
		b := newTeam(t, store)
		do := ready(b)
		b.dir = directory.New(store)
		b.Boards = boards.New(store, b.dir)
		store.Uses, store.Changed = uses, false
		err := do()
		if err == nil && uses > 0 {
			return // it needs no more than that
		}
		if !errors.Is(err, tablestest.ErrAway) {
			t.Fatalf("after %d uses: err = %v", uses, err)
		}
		if store.Changed {
			t.Fatalf("after %d uses: a part of it was done", uses)
		}
	}
}
