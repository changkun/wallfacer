// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A seat is the place of a computer at a server, which keeps what arrives.
type seat struct {
	reach chan coordinator.Sender
	reads chan []string
	shown chan coordinator.SharedWork
	took  chan coordinator.RemarkTaken
}

func (s seat) Reach(to coordinator.Sender)    { s.reach <- to }
func (s seat) Reads(repositories []string)    { s.reads <- repositories }
func (s seat) Show(w coordinator.SharedWork)  { s.shown <- w }
func (s seat) Took(r coordinator.RemarkTaken) { s.took <- r }

// teamServer is a server that a computer joins.
func teamServer(t *testing.T) (joining.Server, seat) {
	t.Helper()
	return serverHearing(t, func(*http.Request) {})
}

// serverHearing is a server that calls hears with each request before it takes the computer in.
func serverHearing(t *testing.T, hears func(*http.Request)) (joining.Server, seat) {
	t.Helper()
	s := seat{make(chan coordinator.Sender, 16), make(chan []string, 16), make(chan coordinator.SharedWork, 16), make(chan coordinator.RemarkTaken, 16)}
	coord := coordinator.NewCoordinator(coordinator.NewRegistry())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hears(r)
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
