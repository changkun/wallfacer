// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/speccomment"
)

// A still is a coordinator on a network in memory, which holds nothing back: whoever sends
// waits until the other side reads.
type still struct {
	*testing.T
	reg      *Registry
	store    CommentStore
	comments *CommentService
	coord    *Coordinator
}

func newStill(t *testing.T) *still {
	s := &still{T: t, reg: NewRegistry(), store: NewMemCommentStore()}
	s.comments, s.coord = NewCommentService(s.store, s.reg), NewCoordinator(s.reg)
	s.coord.SetCommentService(s.comments)
	return s
}

// connect connects a computer of somebody in org_1, which reads nothing by itself.
func (s *still) connect(sub string) *websocket.Conn {
	s.Helper()
	conn, _ := connectOverPipe(s.T, func(w http.ResponseWriter, r *http.Request) {
		s.coord.HandleWS(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: sub, OrgID: "org_1"})))
	})
	conn.SetReadLimit(LargestFrame)
	writeFrame(s.T, conn, servingManifest(testRepo))
	synctest.Wait() // it is known, and what is there already is on its way
	return conn
}

func (s *still) connected(sub string) bool {
	synctest.Wait()
	return slices.ContainsFunc(s.reg.InstancesForRemote(testRepo), func(i Instance) bool { return i.Principal.Sub == sub })
}

// writes has alice begin threads, and bob read them.
func (s *still) writes(alice, bob *websocket.Conn, texts ...string) {
	s.Helper()
	for _, text := range texts {
		writeFrame(s.T, alice, opOverTheWire(createEvent("specs/x.md", text, "")))
		for _, conn := range []*websocket.Conn{alice, bob} {
			if ev := readEvent(s.T, conn); ev.Op != speccomment.OpCreate || ev.Thread.Comments[0].Body != text {
				s.Fatalf("after a comment there is %s of %+v", ev.Op, ev.Thread)
			}
		}
	}
}

// A computer that has gone to sleep is connected for some time, and takes nothing. Nobody else
// waits for it, and once it is back it has everything.
func TestSender_NobodyWaitsForAComputerThatReadsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStill(t)
		alice, bob, asleep := s.connect("alice"), s.connect("bob"), s.connect("carol")
		readEvent(t, alice)
		readEvent(t, bob)
		begun := time.Now()
		var texts []string
		for i := range 60 {
			texts = append(texts, fmt.Sprintf("comment %02d", i))
		}
		s.writes(alice, bob, texts...)
		if took := time.Since(begun); took != 0 || !s.connected("carol") {
			t.Fatalf("the comments took %s, with the third computer connected: %v", took, s.connected("carol"))
		}

		// All of it is still there for it.
		if ev := readEvent(t, asleep); ev.Op != speccomment.OpSync {
			t.Errorf("the first frame is %+v", ev)
		}
		for _, text := range texts {
			if ev := readEvent(t, asleep); ev.Thread.Comments[0].Body != text {
				t.Fatalf("there is %+v, want %s", ev.Thread, text)
			}
		}
	})
}

// So much waits for a computer and not more, and no longer than a frame may take.
func TestSender_EndsTheConnectionOfOneThatReadsNothing(t *testing.T) {
	large := make([]string, 90)
	for i := range large {
		large[i] = fmt.Sprintf("%02d%s", i, strings.Repeat("<", 19_000)) // six bytes each in a frame
	}
	for name, c := range map[string]struct {
		texts []string
		after time.Duration
	}{
		"too much waits":     {large, 0},
		"a frame is too old": {[]string{"hello"}, writeTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newStill(t)
				alice, bob := s.connect("alice"), s.connect("bob")
				readEvent(t, alice)
				readEvent(t, bob)
				s.connect("carol")
				s.writes(alice, bob, c.texts...)
				answerPings(t, alice)
				answerPings(t, bob)
				if c.after > 0 {
					time.Sleep(c.after - time.Second)
					if !s.connected("carol") {
						t.Error("the connection has ended before")
					}
					time.Sleep(2 * time.Second)
				}
				if s.connected("carol") {
					t.Error("the connection of the computer that reads nothing goes on")
				}
				if !s.connected("alice") || !s.connected("bob") {
					t.Error("the connection of another computer has ended")
				}

				back, got := s.connect("carol"), 0
				for got < len(c.texts) {
					ev := readEvent(t, back)
					got += len(ev.Threads)
					if ev.Thread != nil {
						got++
					}
				}
			})
		})
	}
}
