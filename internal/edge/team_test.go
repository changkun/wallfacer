// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/store"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A seat is the place of a computer at a server, which keeps what arrives.
type seat struct{ shown chan coordinator.SharedWork }

func (s seat) Reach(func(any) error)         {}
func (s seat) Show(w coordinator.SharedWork) { s.shown <- w }
func (s seat) Took(coordinator.RemarkTaken)  {}

// teamServer is a server that computers join. What they show arrives at the channel.
func teamServer(t *testing.T) (joining.Server, <-chan coordinator.SharedWork) {
	t.Helper()
	shown := make(chan coordinator.SharedWork, 16)
	coord := coordinator.NewCoordinator(coordinator.NewRegistry())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coord.Serve(w, r, coordinator.Peer{Seat: seat{shown}})
	}))
	t.Cleanup(server.Close)
	return joining.Server(server.URL), shown
}

func arrives(t *testing.T, shown <-chan coordinator.SharedWork) coordinator.SharedWork {
	t.Helper()
	select {
	case w := <-shown:
		return w
	case <-time.After(10 * time.Second):
		t.Fatal("nothing arrives at the server")
		return coordinator.SharedWork{}
	}
}

// Of two workspaces the server gets the one that is shown to its organization, after a
// start in which nobody has opened either.
func TestTeam_SeesWhatIsShownToIt(t *testing.T) {
	server, shown := teamServer(t)
	s := newWorkspaceServer(t)
	s.add("first", store.TaskStatusWaiting)
	s.add("second", store.TaskStatusWaiting)
	kept := joining.In(filepath.Join(s.configDir, ".env"))
	join(t, kept, server, "e-1")
	s.list[0].ShownTo = organizationOf(joining.Membership{Server: "https://another.example.com", ID: "e-1"})
	s.list[1].ShownTo = organizationOf(joining.Membership{Server: server, ID: "e-1"})
	s.start()
	if w := arrives(t, shown); w.Workspace != "second" || !w.Shown || len(w.Tasks) != 1 || w.Tasks[0].Status != "waiting" {
		t.Errorf("the server gets %+v", w)
	}
	if w := s.ask(http.MethodDelete, "/api/workspaces/second"); w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := arrives(t, shown); w.Workspace != "second" || w.Shown {
		t.Errorf("the server gets %+v", w)
	}
}

// What is for one organization goes to no other, also in the moment after a computer
// has joined another server, when it is still connected to the one before.
func TestTeam_GetsNothingForAnother(t *testing.T) {
	server, shown := teamServer(t)
	kept := joinedAt(t, server)
	gate := &coordinationGate{servers: commentServers{joined: &joinedServer{kept: kept}}}
	begun := make(chan struct{}, 1)
	connector := client.NewConnector(client.Config{
		Access: gate.servers.access, OptedIn: func() bool { return true },
		Manifest:  func() coordinator.Manifest { return coordinator.NewManifest("laptop", "v1", nil, nil) },
		OnConnect: func() { begun <- struct{}{} },
	})
	go connector.Run(t.Context())
	<-begun
	others := teamOver(gate, connector, begun)
	work := coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: "one"}
	if err := others.Show("another", work); !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("another organization is shown it: %v", err)
	}
	before := others.Organization()
	if err := others.Show(before, work); err != nil {
		t.Errorf("the organization is not shown it: %v", err)
	}
	arrives(t, shown)

	join(t, kept, "https://another.example.com", "e-2")
	now := others.Organization()
	if now == before || now == "" {
		t.Errorf("the organization is still %q", now)
	}
	if err := others.Show(now, work); !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("the server before is shown what is for the next: %v", err)
	}
	if err := kept.Delete(); err != nil {
		t.Fatal(err)
	}
	if now := others.Organization(); now != "" {
		t.Errorf("after leaving, the organization is %q", now)
	}
}
