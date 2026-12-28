// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/whiteboard"
)

// The one drawing of a workspace becomes its first, also when an earlier version was started
// once more after that and has made another one.
func TestADrawingBecomesTheFirst(t *testing.T) {
	h := homeWith(t, map[string]string{"data/key/whiteboard.json": `{"elements":[1]}`, "data/other/" + aTask + "/task.json": `{"id":"` + aTask + `"}`}).migrated()
	drawings := whiteboard.Of(h.path("data/key"))
	read := func() map[string]bool {
		all, err := drawings.List()
		h.must(err)
		scenes := map[string]bool{}
		for _, d := range all {
			file, err := drawings.File(d.ID)
			h.must(err)
			rel, err := filepath.Rel(h.Config, file)
			h.must(err)
			scenes[h.read(filepath.ToSlash(rel))] = true
		}
		return scenes
	}
	if got := read(); len(got) != 1 || !got[`{"elements":[1]}`] || h.has("data/key/whiteboard.json") {
		t.Fatalf("the drawings are %v, want the one that was there", got)
	}
	if h.has("data/other/whiteboards") {
		t.Error("a workspace without a drawing got a folder for them")
	}

	h.write(map[string]string{"data/key/whiteboard.json": `{"elements":[2]}`})
	h.migrated()
	if got := read(); len(got) != 2 || !got[`{"elements":[1]}`] || !got[`{"elements":[2]}`] {
		t.Errorf("the drawings are %v, want both", got)
	}
}
