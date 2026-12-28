// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/notes"
)

// reads waits until somebody has a note with this title and text.
func (m *mate) reads(t *testing.T, title, text string) (n notes.Note) {
	t.Helper()
	waittest.For(t, waitLimit, func() bool {
		list := m.listNotes(t, "")
		i := slices.IndexFunc(list, func(e notes.Entry) bool { return e.Title == title })
		if i < 0 {
			return false
		}
		n = m.readNote(t, list[i].ID)
		return n.Text == text
	})
	return n
}

func (m *mate) noteTitles(t *testing.T) string {
	t.Helper()
	var all []string
	for _, e := range m.listNotes(t, "") {
		all = append(all, e.Title)
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

// hearsOfNotes waits until a page is told that the notes here are those of a revision.
func (c *boardClient) hearsOfNotes(t *testing.T, revision int64) {
	t.Helper()
	for {
		select {
		case got := <-c.team:
			if strings.Contains(got, fmt.Sprintf(`"notes_at":%d,`, revision)) {
				return
			}
		case <-time.After(waitLimit):
			t.Fatalf("the page does not hear of the notes of revision %d", revision)
		}
	}
}

// TestTeamBoard_Notes checks that a note is shared when its author says so, that both write in
// it, that the rest is up to the author, and that it is gone for others when it is taken back.
func TestTeamBoard_Notes(t *testing.T) {
	o := newOffice(t)
	board := o.shareWithBob()
	ada, bob := o.hers, o.his
	page := bob.connect(t, "", "")
	private := ada.note(t, map[string]any{"title": "Private", "text": "Nobody reads this."})
	mine := ada.note(t, map[string]any{"title": "Planning", "text": "Ship it.", "transcript": "Chen: The secret."})

	rec := ada.do(http.MethodPost, "/notes/"+mine.ID+"/share", "")
	wantReply(t, rec, http.StatusOK, `"sent":true`)
	if got := ada.listNotes(t, "?q=planning"); len(got) != 1 || got[0].Shared == nil || got[0].Shared.From != "" {
		t.Errorf("the list of Ada has %+v", got)
	}
	bob.news <- struct{}{}
	his := bob.reads(t, "Planning", "Ship it.")
	if his.Transcript || !his.IsCopy() || his.Shared.From != ada.ID {
		t.Errorf("Bob has %+v, shared as %+v", his, his.Shared)
	}
	if got := bob.noteTitles(t); got != "Planning" {
		t.Errorf("Bob has the notes %s", got)
	}
	page.hearsOfNotes(t, ada.board(board).NotesAt)
	if told := bob.listNotes(t, "?q=secret"); len(told) > 0 {
		t.Errorf("what was said is at Bob: %+v", told)
	}

	for _, refused := range [][2]string{
		{http.MethodPost, "/write-up"}, {http.MethodPost, "/sound"}, {http.MethodDelete, ""},
	} {
		wantReply(t, bob.do(refused[0], "/notes/"+his.ID+refused[1], "{}"), http.StatusForbidden, "note_shared_by_other")
	}
	wantReply(t, bob.do(http.MethodPost, "/notes/"+his.ID+"/transcript", `{"text":"Chen: Yes."}`), http.StatusForbidden, "note_shared_by_other")
	wantReply(t, bob.do(http.MethodDelete, "/notes/"+his.ID+"/share", ""), http.StatusForbidden, "note_not_shared_by_you")

	// What he writes gets to her without a question of hers in between.
	before := ada.board(board).NotesAt
	wantReply(t, bob.do(http.MethodPut, "/notes/"+his.ID, body(t, map[string]any{"title": "Planning", "text": "Ship it on Monday.", "version": his.Version})), http.StatusOK, "")
	waittest.For(t, waitLimit, func() bool { return ada.board(board).NotesAt > before })
	ada.news <- struct{}{}
	hers := ada.reads(t, "Planning", "Ship it on Monday.")
	if hers.ID != mine.ID || !hers.Transcript {
		t.Errorf("Ada has %+v", hers)
	}

	// So does the project of the note.
	reports := ada.project(t, "Reports", "")
	before = ada.board(board).NotesAt
	wantReply(t, ada.do(http.MethodPost, "/projects/"+reports.ID+"/work", body(t, map[string]any{"notes": []string{mine.ID}})), http.StatusNoContent, "")
	waittest.For(t, waitLimit, func() bool { return ada.board(board).NotesAt > before })
	bob.news <- struct{}{}
	waittest.For(t, waitLimit, func() bool { return bob.readNote(t, his.ID).Project == reports.ID })

	wantReply(t, ada.do(http.MethodDelete, "/notes/"+mine.ID+"/share", ""), http.StatusNoContent, "")
	bob.news <- struct{}{}
	waittest.For(t, waitLimit, func() bool { return bob.noteTitles(t) == "" })
	if n := ada.readNote(t, mine.ID); n.Shared != nil || n.Text != "Ship it on Monday." {
		t.Errorf("Ada has %+v", n)
	}
	wantReply(t, ada.do(http.MethodPost, "/notes/gone/share", ""), http.StatusNotFound, "note_not_found")
	if got := ada.noteTitles(t); got != "Planning, Private" || ada.readNote(t, private.ID).Shared != nil {
		t.Errorf("Ada has the notes %s", got)
	}
}

// TestTeamBoard_DeleteNote checks that a shared note is deleted for everybody or not at all.
func TestTeamBoard_DeleteNote(t *testing.T) {
	o := newOffice(t)
	o.shareWithBob()
	ada, bob := o.hers, o.his
	mine := ada.note(t, map[string]any{"title": "Planning", "text": "Ship it."})
	wantReply(t, ada.do(http.MethodPost, "/notes/"+mine.ID+"/share", ""), http.StatusOK, "")
	bob.news <- struct{}{}
	bob.reads(t, "Planning", "Ship it.")

	o.Down(true)
	wantReply(t, ada.do(http.MethodDelete, "/notes/"+mine.ID, ""), http.StatusServiceUnavailable, "team_server_unavailable")
	ada.readNote(t, mine.ID)
	wantReply(t, ada.do(http.MethodDelete, "/notes/"+mine.ID+"/share", ""), http.StatusServiceUnavailable, "team_server_unavailable")
	o.Down(false)

	wantReply(t, ada.do(http.MethodDelete, "/notes/"+mine.ID, ""), http.StatusNoContent, "")
	wantReply(t, ada.do(http.MethodGet, "/notes/"+mine.ID, ""), http.StatusNotFound, "")
	bob.news <- struct{}{}
	waittest.For(t, waitLimit, func() bool { return bob.noteTitles(t) == "" })

	// Who has left the server has nobody to ask.
	other := ada.note(t, map[string]any{"title": "Budget"})
	wantReply(t, ada.do(http.MethodPost, "/notes/"+other.ID+"/share", ""), http.StatusOK, "")
	ada.becomes(t, &ada.of)
	wantReply(t, ada.do(http.MethodDelete, "/notes/"+other.ID, ""), http.StatusNoContent, "")
}

// TestTeamBoard_WriteUp checks that the others get what an agent has written in a shared note.
func TestTeamBoard_WriteUp(t *testing.T) {
	o := newOffice(t)
	board := o.shareWithBob()
	ada := o.hers
	ada.api.writes(t)
	mine := ada.note(t, map[string]any{"title": "Planning", "text": "Ship it."})
	wantReply(t, ada.do(http.MethodPost, "/notes/"+mine.ID+"/share", ""), http.StatusOK, "")
	before := ada.board(board).NotesAt
	ada.news <- struct{}{}
	ada.connect(t, "", "").hearsOfNotes(t, before)
	wantReply(t, ada.do(http.MethodPost, "/notes/"+mine.ID+"/write-up", ""), http.StatusAccepted, "")
	waittest.For(t, waitLimit, func() bool { return ada.board(board).NotesAt > before })
	o.his.news <- struct{}{}
	waittest.For(t, waitLimit, func() bool { return len(o.his.listNotes(t, "?q=short")) == 1 })
}

// TestNotes_NoTeam checks that there is nobody to share a note with in a workspace of one's own.
func TestNotes_NoTeam(t *testing.T) {
	lone := newOffice(t).hers
	n := lone.note(t, map[string]any{"title": "Planning"})
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		wantReply(t, lone.do(method, "/notes/"+n.ID+"/share", ""), http.StatusNotFound, "team_board_not_shown")
	}
	wantReply(t, lone.do(http.MethodDelete, "/notes/"+n.ID, ""), http.StatusNoContent, "")
}
