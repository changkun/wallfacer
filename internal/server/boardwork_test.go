// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// adds sends a file as a page does, which gives it no ID.
func (b *browser) adds(path string, content []byte) answer {
	b.t.Helper()
	req, err := http.NewRequestWithContext(b.t.Context(), "POST", b.base+path, bytes.NewReader(content))
	if err != nil {
		b.t.Fatal(err)
	}
	req.Header.Set("Origin", b.base)
	return send(b.t, &b.Client, req)
}

// Files of others are served from the place of the console, and must not act for it.
func TestSharedBoard_Files(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	hers, his := w.join(t, ada, org), w.join(t, bob, org)
	board := hers.share("App")
	his.opens(board)
	at := "/api/o/" + org + "/boards/" + board
	page := "<html><script>alert(1)</script></html>"
	f := read[teamboard.File](ada.adds(at+"/files?name=page.html", []byte(page)))
	if f.ID == uuid.Nil || f.Name != "page.html" || f.Type != "text/plain; charset=utf-8" {
		t.Errorf("the file is %+v", f)
	}
	k := read[teamboard.Task](ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: teamboard.Text{Text: "Look", Files: []teamboard.File{f}}}))
	if d := read[teamboard.Detail](bob.ask("GET", at+"/tasks/"+k.ID, nil)); len(d.Wrote.Files) != 1 || d.Wrote.Files[0] != f {
		t.Errorf("the task has %+v", d.Wrote.Files)
	}
	for _, got := range []answer{bob.ask("GET", at+"/files/"+f.ID.String(), nil).ok(), his.ask("GET", "/api/edge/boards/"+board+"/files/"+f.ID.String(), nil).ok()} {
		if string(got.body) != page || got.header.Get("Content-Type") != f.Type || got.header.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.HasSuffix(got.header.Get("Content-Security-Policy"), "; sandbox") {
			t.Errorf("it is served as %q with %v", got.body, got.header)
		}
	}

	bob.ask("GET", at+"/files/"+uuid.NewString(), nil).refused(http.StatusNotFound, "not_found")
	bob.ask("GET", at+"/files/none", nil).refused(http.StatusNotFound, "not_found")
	ada.adds(at+"/files?id=none", nil).refused(http.StatusBadRequest, "invalid_body")
	most := make([]byte, attachment.MostBytes+1)
	ada.adds(at+"/files?name=a", most).refused(http.StatusRequestEntityTooLarge, "attached_file_too_large")
	ada.adds(at+"/files?name=a", most[1:]).ok()
	carol := w.arrive(t, "carol")
	carol.ask("GET", at+"/files/"+f.ID.String(), nil).refused(http.StatusNotFound, "not_found")
	carol.adds(at+"/files?name=a", nil).refused(http.StatusNotFound, "not_found")
}

func TestSharedBoard_ProjectsAndNotes(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	hers, his := w.join(t, ada, org), w.join(t, bob, org)
	board := hers.share("App")
	his.opens(board)
	at := "/api/edge/boards/" + board
	hers.ask("PUT", at+"/projects", teamboard.Project{ID: "p1", Name: "Search"}).ok()
	his.ask("PUT", at+"/projects", teamboard.Project{ID: "p1", Name: "Find"}).refused(http.StatusConflict, "changed_since")
	his.ask("PUT", at+"/projects", teamboard.Project{ID: "p2"}).refused(http.StatusBadRequest, "project_invalid")
	if v := read[teamboard.View](ada.ask("GET", "/api/o/"+org+"/boards/"+board, nil)); len(v.Projects) != 1 || v.Projects[0].Name != "Search" {
		t.Errorf("a page shows the projects %+v", v.Projects)
	}

	// A long note in any script fits.
	note := at + "/notes/" + uuid.NewString()
	text := teamboard.NoteText{Title: "Said", Text: strings.Repeat("語", teamboard.LongestNote)}
	hers.ask("PUT", note, teamboard.NoteChange{NoteText: text}).ok()
	if n := read[teamboard.Note](his.ask("GET", note, nil)); n.NoteText.Text != text.Text || n.SharedBy != ada.me().ID {
		t.Errorf("the note of %s has %d bytes", n.SharedBy, len(n.Text))
	}
	if all := read[teamboard.NoteVersions](his.ask("GET", at+"/notes", nil)); len(all.Notes) != 1 {
		t.Errorf("the notes are %+v", all)
	}
	text.Text += "x"
	his.ask("PUT", note, teamboard.NoteChange{NoteText: text, Version: 1}).refused(http.StatusBadRequest, "note_invalid")
	his.ask("PUT", note, teamboard.NoteChange{Version: 7}).refused(http.StatusConflict, "changed_since")
	his.ask("DELETE", note, nil).refused(http.StatusForbidden, "note_not_shared_by_you")
	// Notes are read on the computers. No page asks for them.
	bob.ask("GET", strings.Replace(note, "/api/edge", "/api/o/"+org, 1), nil).refused(http.StatusNotFound, "unknown_endpoint")
	hers.ask("DELETE", note, nil).ok()
	his.ask("GET", note, nil).refused(http.StatusNotFound, "not_found")
}
