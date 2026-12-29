// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/store"
)

func TestEvidence(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "Export\n\n## Acceptance\n\n1. It opens", "criteria": "It is dark\nIt is fast"}))
	id := decode[store.Task](t, rec).ID
	shown := func() []evidence.Entry {
		t.Helper()
		rec := a.get(id, "/evidence")
		wantReply(t, rec, http.StatusOK, "")
		return decode[struct{ Requirements []evidence.Entry }](t, rec).Requirements
	}
	nothing := []evidence.Entry{
		{Given: 1, Says: "It is dark", By: evidence.None}, {Given: 2, Says: "It is fast", By: evidence.None}, {Given: 3, Says: "It opens", By: evidence.None},
	}
	if got := shown(); !slices.Equal(got, nothing) {
		t.Errorf("before the work it answers %+v, want that nothing was checked", got)
	}

	dark := evidence.Entry{Given: 1, Says: "It is dark", By: evidence.Picture, File: "dark.png"}
	must(t, a.s.KeepEvidence(t.Context(), id, []evidence.Entry{dark, nothing[1], nothing[2]}, map[string][]byte{"dark.png": []byte(png)}))
	if got := shown(); got[0] != dark || a.task(t, id).Evidence != (evidence.Count{Shown: 1, NotChecked: 2}) {
		t.Errorf("it answers %+v and counts %+v", got, a.task(t, id).Evidence)
	}
	picture := a.get(id, "/evidence/dark.png")
	wantReply(t, picture, http.StatusOK, png)
	if got := picture.Header(); got.Get("Content-Type") != "image/png" || got.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("the picture has the headers %v", got)
	}
	for _, name := range []string{"light.png", "..%2Ftask.json", "%2Fetc%2Fhosts"} {
		wantReply(t, a.get(id, "/evidence/"+name), http.StatusNotFound, "attached_file_not_found")
	}

	light := dark
	light.File = "light.png"
	must(t, a.s.KeepEvidence(t.Context(), id, []evidence.Entry{light}, map[string][]byte{"light.png": []byte(png)}))
	wantReply(t, a.get(id, "/evidence/dark.png"), http.StatusNotFound, "attached_file_not_found")
	wantReply(t, a.get(id, "/evidence/light.png"), http.StatusOK, png)
	wantReply(t, a.do(http.MethodGet, "/tasks/"+strings.Repeat("0", 8)+"-0000-0000-0000-000000000000/evidence", ""), http.StatusNotFound, "task_not_found")

	// Work that begins again goes on with its files, or without them and what was shown for them.
	must(t, a.s.ResetTaskForRetry(t.Context(), id, "again", false))
	if got := shown(); len(got) != 2 || got[0] != light {
		t.Errorf("work that goes on has %+v, want what was shown for the requirements it has now", got)
	}
	must(t, a.s.ResetTaskForRetry(t.Context(), id, "again", true))
	if got := shown(); !slices.Equal(got, nothing[:2]) || a.task(t, id).Evidence != (evidence.Count{}) {
		t.Errorf("work that is given up has %+v and counts %+v", got, a.task(t, id).Evidence)
	}
	wantReply(t, a.get(id, "/evidence/light.png"), http.StatusNotFound, "")
}
