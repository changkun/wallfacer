// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/notes"
)

// board is where the tasks of a test are.
type board struct {
	ids   []string
	made  []notes.Proposal
	fails error
}

func (b *board) Has(id string) bool { return slices.Contains(b.ids, id) }

func (b *board) Make(_ string, p notes.Proposal) error {
	if b.fails == nil {
		b.ids, b.made = append(b.ids, p.Task), append(b.made, p)
	}
	return b.fails
}

// proposing returns a note with one proposal.
func proposing(t *testing.T) (notes.Folder, string, string) {
	t.Helper()
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Ship it."})
	n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "S.", todo{Title: "Ship", Source: "Ship it."})}})
	return f, n.ID, n.Proposals[0].ID
}

// TestAccept checks that a proposal becomes one task, however often and at how many
// places at once it is accepted, and another one when that was deleted.
func TestAccept(t *testing.T) {
	f, note, proposal := proposing(t)
	b := &board{}
	var presses sync.WaitGroup
	for range 8 {
		presses.Go(func() {
			if n, err := f.Accept(note, proposal, b); err != nil || n.Proposals[0].Task == "" || n.Proposals[0].Open() {
				t.Errorf("Accept = %+v, %v", n.Proposals, err)
			}
		})
	}
	presses.Wait()
	if len(b.made) != 1 || b.made[0].Title != "Ship" || b.made[0].Prompt != "Do it." {
		t.Fatalf("the tasks are %+v", b.made)
	}
	if n, err := f.Read(note); err != nil || n.Proposals[0].Task != b.ids[0] {
		t.Errorf("the note says %+v, %v", n.Proposals, err)
	}
	b.ids = nil // somebody deletes it
	if n, err := f.Accept(note, proposal, b); err != nil || len(b.made) != 2 || n.Proposals[0].Task != b.ids[0] || b.made[0].Task == b.made[1].Task {
		t.Errorf("after it was deleted: %+v, %v", b.made, err)
	}
}

// TestAccept_Fails checks that a proposal stays open when no task was made.
func TestAccept_Fails(t *testing.T) {
	f, note, proposal := proposing(t)
	if _, err := f.Accept(note, proposal, &board{fails: errors.New("the disk is full")}); err == nil {
		t.Error("the failure is not reported")
	}
	if n, err := f.Read(note); err != nil || !n.Proposals[0].Open() {
		t.Errorf("the note says %+v, %v", n.Proposals, err)
	}
	if _, err := f.Accept(note, "nothing", &board{}); !errors.Is(err, notes.ErrNoProposal) {
		t.Errorf("no proposal gives %v", err)
	}
	if _, err := f.Accept("nothing", proposal, &board{}); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("no note gives %v", err)
	}
}

// TestDismiss checks that a proposal can be put aside and taken back, and that accepting
// it takes it back too.
func TestDismiss(t *testing.T) {
	f, note, proposal := proposing(t)
	for _, dismissed := range []bool{true, false, true} {
		if n, err := f.Dismiss(note, proposal, dismissed); err != nil || n.Proposals[0].Dismissed != dismissed || n.Proposals[0].Open() == dismissed {
			t.Errorf("Dismiss(%v) = %+v, %v", dismissed, n.Proposals, err)
		}
	}
	if list, err := f.List(""); err != nil || list[0].Open != 0 {
		t.Errorf("the list counts it: %+v, %v", list, err)
	}
	if n, err := f.Accept(note, proposal, &board{}); err != nil || n.Proposals[0].Dismissed {
		t.Errorf("Accept = %+v, %v", n.Proposals, err)
	}
	if _, err := f.Dismiss(note, "nothing", true); !errors.Is(err, notes.ErrNoProposal) {
		t.Errorf("no proposal gives %v", err)
	}
}
