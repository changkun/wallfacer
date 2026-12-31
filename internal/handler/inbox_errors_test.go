// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
)

// untilAsked is enough for the source to be asked, and too short for another day.
const untilAsked = time.Hour

// alsoSays adds an error that begins now to those that the source says already.
func alsoSays(t *testing.T, folder, title string) {
	t.Helper()
	path := filepath.Join(folder, "errors.jsonl")
	before, err := os.ReadFile(path)
	must(t, err)
	says(t, folder, title)
	added, err := os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, append(before, added...), 0o600))
}

// An update has nothing read, and the first source of errors has the person asked.
func TestInboxErrors_SetsUpTheFirstSource(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	connect := func(fields map[string]string) {
		t.Helper()
		wantReply(t, a.do(http.MethodPost, "/production/sources", toJSON(t, fields)), http.StatusCreated, "")
	}
	command := map[string]string{"kind": "command", "folder": folder, "command": says(t, folder)}
	is := func(takes, places string) {
		t.Helper()
		connected := places != ""
		wantReply(t, a.do(http.MethodGet, "/inbox-sources", ""), http.StatusOK,
			fmt.Sprintf(`"id":"errors","takes":%q,"label":"","places":[%s],"connected":%v`, takes, places, connected))
	}
	is("off", "")
	connect(command)
	name := toJSON(t, command["command"])
	is("ask", name)

	// Whoever has chosen something keeps it, also with the next source.
	a.chooses(t, "errors", `{"takes":"off"}`)
	a = a.restart(t)
	is("off", name)
	command["command"] += " errors.jsonl"
	connect(command)
	is("off", name+","+toJSON(t, command["command"]))
}

// Only what begins after the choice is read. The others are in the Inbox as before.
func TestInboxErrors_ReadsWhatIsNew(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, false, func(t *testing.T, a *api, folder string, _ func() []notice.Notice) {
		a.answers(`{"title":"Free the memory","text":"It is never freed."}`, nil)
		a.chooses(t, "errors", `{"takes":"off"}`)
		says(t, folder, "from before")
		time.Sleep(untilAsked)
		a.wantEvents(t)
		a.chooses(t, "errors", `{"takes":"ask"}`)
		time.Sleep(2 * time.Second) // what says writes began a second ago
		alsoSays(t, folder, "no memory left")
		time.Sleep(untilAsked)
		a.wantEvents(t, "no memory left")
		items := a.inbox(t).Items
		if len(items) != 2 || items[0].Event == nil || items[0].Event.Proposal.Title != "Free the memory" || items[1].Event != nil {
			t.Errorf("in the Inbox is %+v", items)
		}

		// One that was put aside, or that the source does not have any more, waits no longer.
		wantReply(t, a.do(http.MethodPost, "/inbox-events/ignore", toJSON(t, map[string]string{"id": items[0].Event.ID})), http.StatusNoContent, "")
		a.wantEvents(t)
		time.Sleep(untilAsked)
		a.wantEvents(t)
		alsoSays(t, folder, "no disk left")
		time.Sleep(untilAsked)
		a.wantEvents(t, "no disk left")
		says(t, folder)
		time.Sleep(untilAsked)
		a.wantEvents(t)
	})
}

// An outage does not have a hundred errors read. Those that no agent has read are in the Inbox
// as they are, and their turn comes when a day is over.
func TestInboxErrors_ReadsTenADay(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, false, func(t *testing.T, a *api, folder string, _ func() []notice.Notice) {
		asked := a.answers(`{"title":"Repair it","text":"It is wrong."}`, nil)
		time.Sleep(2 * time.Second)
		for i := range 12 {
			alsoSays(t, folder, fmt.Sprintf("error %02d", i))
			time.Sleep(time.Second)
		}
		read := func() (n int) {
			t.Helper()
			items := a.inbox(t).Items
			if len(items) != 12 {
				t.Fatalf("%d errors are in the Inbox, want 12", len(items))
			}
			for _, i := range items {
				if i.Event != nil {
					n++
				}
			}
			return n
		}
		time.Sleep(untilAsked)
		if n := read(); n != 10 || len(asked()) != 10 {
			t.Errorf("%d errors are read after %d questions, want 10", n, len(asked()))
		}
		time.Sleep(20 * time.Hour)
		if n := read(); n != 10 {
			t.Errorf("%d errors are read on the same day, want 10", n)
		}
		time.Sleep(4 * time.Hour)
		if n := read(); n != 12 || len(asked()) != 12 {
			t.Errorf("%d errors are read after a day and %d questions, want all 12", n, len(asked()))
		}
	})
}
