// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
)

// connectWhile connects an instance that may stay while allowed says so.
func connectWhile(t *testing.T, allowed *atomic.Bool) (*websocket.Conn, *Registry, CommentStore) {
	t.Helper()
	reg, store := NewRegistry(), NewMemCommentStore()
	coord := NewCoordinator(reg)
	coord.SetCommentService(NewCommentService(store, reg))
	allowed.Store(true)
	peer := Peer{Principal: member, Still: func(context.Context) bool { return allowed.Load() }}
	conn, _ := connectOverPipe(t, func(w http.ResponseWriter, r *http.Request) { coord.Serve(w, r, peer) })
	writeFrame(t, conn, servingManifest(testRepo))
	readEvent(t, conn) // the threads that are there
	return conn, reg, store
}

func connected(reg *Registry) bool {
	synctest.Wait()
	return len(reg.InstancesForRemote(testRepo)) == 1
}

// The connection of somebody who was removed is still open. A change that comes
// over it is refused like a request would be.
func TestServe_TakesNoChangeOnceTheRightHasEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var allowed atomic.Bool
		conn, reg, store := connectWhile(t, &allowed)
		allowed.Store(false)
		create := createEvent("specs/x.md", "too late", "")
		create.Type = FrameSpecComment
		writeFrame(t, conn, create)
		answerPings(t, conn)
		if connected(reg) {
			t.Error("the instance is still connected")
		}
		if threads, err := store.ThreadsForRepo(t.Context(), member.OrgID, testRepo); err != nil || len(threads) != 0 {
			t.Errorf("stored = %+v (%v), want nothing", threads, err)
		}
	})
}

func TestServe_EndsAConnectionThatOnlyListens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var allowed atomic.Bool
		conn, reg, _ := connectWhile(t, &allowed)
		answerPings(t, conn)
		time.Sleep(10 * pingInterval)
		if !connected(reg) {
			t.Fatal("the instance was dropped while it was allowed")
		}
		allowed.Store(false)
		time.Sleep(pingInterval)
		if connected(reg) {
			t.Error("the instance is still connected")
		}
	})
}
