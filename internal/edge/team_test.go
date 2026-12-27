// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A seat is the place of a computer at a server, which keeps what arrives.
type seat struct {
	reach chan func(any) error
	reads chan []string
	shown chan coordinator.SharedWork
	took  chan coordinator.RemarkTaken
}

func (s seat) Reach(send func(any) error)     { s.reach <- send }
func (s seat) Reads(repositories []string)    { s.reads <- repositories }
func (s seat) Show(w coordinator.SharedWork)  { s.shown <- w }
func (s seat) Took(r coordinator.RemarkTaken) { s.took <- r }

// teamServer is a server that a computer joins.
func teamServer(t *testing.T) (joining.Server, seat) {
	t.Helper()
	s := seat{make(chan func(any) error, 16), make(chan []string, 16), make(chan coordinator.SharedWork, 16), make(chan coordinator.RemarkTaken, 16)}
	coord := coordinator.NewCoordinator(coordinator.NewRegistry())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coord.Serve(w, r, coordinator.Peer{Seat: s})
	}))
	t.Cleanup(server.Close)
	return joining.Server(server.URL), s
}

func arrives[T any](t *testing.T, at <-chan T) (what T) {
	t.Helper()
	select {
	case what = <-at:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing arrives at the server")
	}
	return what
}

// Of two workspaces the server gets the one that is shown to its organization, after a
// start in which nobody has opened either, and only its tasks take what is said there.
func TestTeam_SeesWhatIsShownToIt(t *testing.T) {
	server, at := teamServer(t)
	s := newWorkspaceServer(t)
	_, own := s.add("first", store.TaskStatusWaiting)
	_, seen := s.add("second", store.TaskStatusWaiting)
	kept := joining.In(filepath.Join(s.configDir, ".env"))
	join(t, kept, server, "e-1")
	s.list[0].ShownTo = organizationOf(joining.Membership{Server: "https://another.example.com", ID: "e-1"})
	s.list[1].ShownTo = organizationOf(joining.Membership{Server: server, ID: "e-1"})
	s.start()
	if w := arrives(t, at.shown); w.Workspace != "second" || !w.Shown || len(w.Tasks) != 1 || w.Tasks[0].Status != "waiting" {
		t.Errorf("the server gets %+v", w)
	}

	send := arrives(t, at.reach)
	for _, r := range []coordinator.TaskRemark{
		{ID: "0190a7f0-0000-7000-8000-000000000001", Workspace: "first", Task: path.Base(own), Person: "p-2", Name: "Bob", Text: "Hello"},
		{ID: "0190a7f0-0000-7000-8000-000000000002", Workspace: "second", Task: path.Base(seen), Person: "p-2", Name: "Bob", Text: "Hello"},
	} {
		r.Type = coordinator.FrameRemark
		if err := send(r); err != nil {
			t.Fatal(err)
		}
		if got, want := arrives(t, at.took), (coordinator.RemarkTaken{Type: coordinator.FrameRemarkTaken, ID: r.ID, Taken: r.Workspace == "second"}); got != want {
			t.Errorf("the computer answers %+v, want %+v", got, want)
		}
	}
	if w := arrives(t, at.shown); len(w.Tasks) != 1 || len(w.Tasks[0].Remarks) != 1 || w.Tasks[0].Remarks[0].Name != "Bob" {
		t.Errorf("the server gets %+v", w)
	}

	if w := s.ask(http.MethodDelete, "/api/workspaces/second"); w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := arrives(t, at.shown); w.Workspace != "second" || w.Shown {
		t.Errorf("the server gets %+v", w)
	}
}

// What is for one organization goes to no other, also in the moment after a computer
// has joined another server, when it is still connected to the one before.
func TestTeam_GetsNothingForAnother(t *testing.T) {
	server, at := teamServer(t)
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
	others := teamOver(gate, connector, begun, nil)
	work := coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: "one"}
	if err := others.Show("another", work); !errors.Is(err, client.ErrNotConnected) {
		t.Errorf("another organization is shown it: %v", err)
	}
	before := others.Organization()
	if err := others.Show(before, work); err != nil {
		t.Errorf("the organization is not shown it: %v", err)
	}
	arrives(t, at.shown)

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

// A computer asks its server how the organization ships, unless its person has switched
// the connection to it off.
func TestTeam_AsksHowTheOrganizationShips(t *testing.T) {
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; r.URL.Path != "/api/edge/shipping" || r.Header.Get("Authorization") == "" {
			t.Errorf("the server is asked for %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"shipping":{"land":"pull","check":"","release":"none","command":""}}`))
	}))
	t.Cleanup(server.Close)
	gate := &coordinationGate{servers: commentServers{joined: &joinedServer{kept: joinedAt(t, joining.Server(server.URL))}}}
	for _, on := range []bool{false, true} {
		gate.SetOptedIn(on)
		way, said, err := teamOver(gate, nil, nil, nil).Shipping(t.Context())
		if err != nil || said != on || (way.Land == shipchoice.LandPull) != on || (asked == 1) != on {
			t.Errorf("connected %v: %+v, %v, %v after %d questions", on, way, said, err, asked)
		}
	}
}
