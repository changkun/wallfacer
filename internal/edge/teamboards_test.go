// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// inTeam starts a wallfacer that a member of a team has joined it with, whose one
// workspace has a clone of the repository in host.
func inTeam(t *testing.T, team *servertest.Team, m servertest.Member, host string) (s *workspaceServer, folder string) {
	t.Helper()
	s = newWorkspaceServer(t)
	folder, _ = s.add("app", "backlog")
	testrepo.Init(t, folder)
	testrepo.Behind(t, folder, "git@example.com:acme/app.git", host, testrepo.Write)
	c := m.Computer()
	if _, err := s.kept().Save(t.Context(), joining.Membership{Server: joining.Server(team.URL), Account: c.Account}, c.Token); err != nil {
		t.Fatal(err)
	}
	s.start()
	return s, folder
}

// A computer shows its server the keys that it finds, as soon as it connects and when
// somebody else has shared a board, and gives the board of its person new keys.
func TestKeysOfABoard(t *testing.T) {
	team, ada := servertest.New(t)
	bob := team.Add("Bob")
	host := testrepo.New(t, "a.md", "A")
	hers, folder := inTeam(t, team, ada, host)
	inTeam(t, team, bob, host)

	id, err := hers.boards().Share(t.Context(), "App", map[string]string{coordinator.RepoKey(computer.New().Repository(folder)): folder})
	if err != nil {
		t.Fatal(err)
	}
	testwait.For(t, func() bool {
		return bob.Ask(http.MethodGet, "/boards/"+id, nil, nil) == http.StatusOK
	})

	before, err := boardkey.Find(t.Context(), computer.New().Repository(folder))
	if err != nil {
		t.Fatal(err)
	}
	reads := newReadable(computer.New(), hers.workspaces)
	shower := keyShower{boards: hers.boards(), reads: reads}
	if err := shower.renew(t.Context(), teamboard.Board{ID: id, Repositories: []string{"example.com/acme/other"}}); err == nil {
		t.Error("a board gets new keys without one of its repositories")
	}
	if err := shower.renew(t.Context(), teamboard.Board{ID: id, Repositories: []string{coordinator.RepoKey(computer.New().Repository(folder))}}); err != nil {
		t.Fatal(err)
	}
	after, err := boardkey.Find(t.Context(), computer.New().Repository(folder))
	if err != nil || after.Boards[id] == before.Boards[id] || after.Boards[id] == "" {
		t.Errorf("the key was %s and is %s, %v", before.Boards[id], after.Boards[id], err)
	}
}
