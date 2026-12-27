// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/server/directory"
)

const otherRepo = "example.com/acme/secret"

// Whoever cannot read the code sees nothing that is about it, the owner of the organization
// included, and cannot find out that there is something by writing to it.
func TestBoard_IsForWhoCanReadTheCode(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	hers, his := w.join(t, ada, org).connect(), w.join(t, bob, org).connect()
	view, own := ada.watch(org), bob.watch(org)
	view.people("ada* bob*")
	own.people("ada* bob*")
	shown := func(repositories ...string) {
		t.Helper()
		his.send(coordinator.SharedWork{
			Type: coordinator.FrameWork, Workspace: "one", Name: "Secret", Shown: true, Repositories: repositories,
			Tasks: []coordinator.SharedTask{{ID: "a", Title: "Buy the competitor", Status: "waiting"}},
		})
	}
	hidden := func(repositories ...string) {
		t.Helper()
		shown(repositories...)
		at := expect[TeamWorkspace](own, "workspace").ID
		ada.ask("POST", "/api/o/"+org+"/board/remarks", about{at, "a", "What is this?"}).refused(http.StatusNotFound, "task_not_shown")
	}
	hidden(otherRepo)
	hidden(repo, otherRepo) // she can read one of the two
	hidden()                // a folder has no address, or the program of Bob is an old one

	// Had she been sent anything of these three, it would have come before this one.
	shown(repo)
	if got := expect[TeamWorkspace](view, "workspace"); got.Name != "Secret" || len(got.Tasks) != 1 {
		t.Errorf("who can read the code sees %+v", got)
	}
	expect[TeamWorkspace](own, "workspace")

	// The host lets her read the other one, and later neither.
	shown(repo, otherRepo)
	expect[TeamWorkspaceGone](view, "gone")
	hers.canRead(repo, otherRepo)
	expect[TeamWorkspace](view, "workspace")
	hers.canRead()
	expect[TeamWorkspaceGone](view, "gone")
}

// A person can look from a phone while their computer is off, but not for ever: nobody asks
// the hosts meanwhile.
func TestTeamBoard_ADayAfterTheComputerOfTheViewer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeamBoard()
		of := func(computer, person, org string) *seat {
			return b.join(directory.Edge{ID: computer, Person: directory.Person{ID: person}, Org: directory.Organization{ID: org}})
		}
		of("bobs", "bob", "acme").Show(coordinator.SharedWork{Workspace: "one", Shown: true, Repositories: []string{repo}})
		sees := func(when string, want int) {
			t.Helper()
			if work, _ := b.in("acme", "ada"); len(work) != want {
				t.Errorf("%s, there are %d workspaces, want %d", when, len(work), want)
			}
		}
		// What she can read for another organization counts there.
		of("elsewhere", "ada", "other").Reads([]string{repo})
		sees("without a computer", 0)

		laptop := of("laptop", "ada", "acme")
		laptop.Reads([]string{repo})
		sees("with a computer", 1)
		laptop.leave()
		time.Sleep(readsAfter - time.Minute)
		sees("for a day after it", 1)
		time.Sleep(time.Minute)
		sees("after that", 0)

		// Once it is back, what it says now counts.
		laptop = of("laptop", "ada", "acme")
		laptop.Reads([]string{repo})
		laptop.leave()
		of("laptop", "ada", "acme").Reads(nil)
		sees("after the host has said no", 0)
		if len(b.left) != 1 {
			t.Errorf("%d computers are remembered", len(b.left))
		}
	})
}
