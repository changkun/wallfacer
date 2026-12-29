// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speccomment"
)

// commentHarness is teamHarness for a single person.
func commentHarness(t *testing.T, p Principal) (url string, reg *Registry, store CommentStore) {
	t.Helper()
	of, reg, store := teamHarness(t)
	return of(p), reg, store
}

// teamHarness is acceptHarness with the comment capability attached. of returns
// the address at which a person connects. Its cleanup waits until every
// connection's handler has returned.
func teamHarness(t *testing.T) (of func(Principal) string, reg *Registry, store CommentStore) {
	t.Helper()
	reg, store = NewRegistry(), NewMemCommentStore()
	coord := NewCoordinator(reg)
	coord.SetCommentService(NewCommentService(store, reg))
	var open sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.Add(1)
		defer open.Done()
		who := r.URL.Query()
		ctx := auth.WithIdentity(r.Context(), &auth.Identity{Sub: who.Get("sub"), OrgID: who.Get("org")})
		coord.HandleWS(w, r.WithContext(ctx))
	}))
	t.Cleanup(func() {
		srv.Close()
		open.Wait()
	})
	return func(p Principal) string {
		return "ws" + strings.TrimPrefix(srv.URL, "http") + "?" + url.Values{"sub": {p.Sub}, "org": {p.OrgID}}.Encode()
	}, reg, store
}

func writeRaw(t *testing.T, conn *websocket.Conn, typ websocket.MessageType, data string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, typ, []byte(data)); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func readEvent(t *testing.T, conn *websocket.Conn) speccomment.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read frame: %v", err)
	}
	var ev speccomment.Event
	if err := json.Unmarshal(data, &ev, jsonopt.Read); err != nil || typ != websocket.MessageText || ev.Type != FrameSpecComment {
		t.Fatalf("frame = %v %s (%v), want a spec-comment text frame", typ, data, err)
	}
	return ev
}

func servingManifest(remotes ...string) Manifest {
	var refs []WorkspaceRef
	for _, r := range remotes {
		refs = append(refs, WorkspaceRef{Remote: r, Readable: true})
	}
	return NewManifest("inst_a", "v1", refs, []string{"comments"})
}

func TestCoordinator_HandshakeNeedsAnIdentity(t *testing.T) {
	coord := NewCoordinator(NewRegistry())
	tests := []struct {
		name  string
		ident *auth.Identity
	}{{"no identity", nil}, {"an identity without a subject", &auth.Identity{OrgID: "org_1"}}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/coordination/ws", nil)
			if tt.ident != nil {
				req = req.WithContext(auth.WithIdentity(req.Context(), tt.ident))
			}
			rec := httptest.NewRecorder()
			coord.HandleWS(rec, req)
			if rec.Code != http.StatusUnauthorized || strings.TrimSpace(rec.Body.String()) != "unauthorized" {
				t.Errorf("answer = %d %q, want 401 unauthorized", rec.Code, rec.Body.String())
			}
		})
	}

	// An identified caller that does not ask for a WebSocket.
	req := httptest.NewRequest(http.MethodGet, "/api/coordination/ws", nil)
	req = req.WithContext(auth.WithIdentity(req.Context(), &auth.Identity{Sub: "u_1"}))
	rec := httptest.NewRecorder()
	coord.HandleWS(rec, req)
	if rec.Code != http.StatusUpgradeRequired {
		t.Errorf("plain GET: status = %d, want 426", rec.Code)
	}
}

// TestCoordinator_HandshakeNeedsAManifest holds that a connection whose first
// frame is no usable manifest is closed with a policy violation that says so.
func TestCoordinator_HandshakeNeedsAManifest(t *testing.T) {
	url, _, _ := commentHarness(t, member)
	tests := []struct {
		name  string
		typ   websocket.MessageType
		frame string
	}{
		{"binary frame", websocket.MessageBinary, `{"type":"manifest","instance_id":"inst_a"}`},
		{"not JSON", websocket.MessageText, "hello"},
		{"no type", websocket.MessageText, `{"instance_id":"inst_a"}`},
		{"another type", websocket.MessageText, `{"type":"presence","instance_id":"inst_a"}`},
		{"fields of the wrong shape", websocket.MessageText, `{"type":"manifest","instance_id":["inst_a"]}`},
		{"no instance id", websocket.MessageText, `{"type":"manifest"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := dial(t, url)
			defer closeConn(conn)
			writeRaw(t, conn, tt.typ, tt.frame)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			_, _, err := conn.Read(ctx)
			if got := websocket.CloseStatus(err); got != websocket.StatusPolicyViolation || !strings.Contains(err.Error(), "manifest required") {
				t.Errorf("close = %v (%v), want a policy violation, manifest required", got, err)
			}
		})
	}
}

// TestCoordinator_BadFramesKeepTheConnection holds that a frame which cannot
// be read, or a manifest for another instance, changes nothing and leaves the
// connection usable.
func TestCoordinator_BadFramesKeepTheConnection(t *testing.T) {
	url, reg, _ := commentHarness(t, member)
	conn := dial(t, url)
	defer closeConn(conn)
	writeFrame(t, conn, servingManifest())

	other := servingManifest("github.com/forged/repo")
	other.InstanceID = "inst_b"
	writeRaw(t, conn, websocket.MessageBinary, `{"type":"manifest","instance_id":"inst_a"}`)
	writeRaw(t, conn, websocket.MessageText, "not json")
	writeRaw(t, conn, websocket.MessageText, `{"type":"manifest","instance_id":7}`)
	writeRaw(t, conn, websocket.MessageText, `{"type":"spec-comment","thread":"no"}`)
	writeRaw(t, conn, websocket.MessageText, `{"type":"spec-comment","op":"delete","repo":"r"}`)
	writeFrame(t, conn, other)

	// The frames are read in order, so once this one is answered all of the
	// above have been handled.
	writeFrame(t, conn, servingManifest(testRepo))
	if ev := readEvent(t, conn); ev.Op != speccomment.OpSync || ev.Repo != testRepo {
		t.Fatalf("first frame = %+v, want the sync of %s", ev, testRepo)
	}
	if got := reg.InstancesForRemote(testRepo); len(got) != 1 || got[0].ID() != "inst_a" {
		t.Errorf("instances serving %s = %+v, want inst_a alone", testRepo, got)
	}
	if got := reg.InstancesForRemote("github.com/forged/repo"); len(got) != 0 {
		t.Errorf("a manifest for another instance was taken: %+v", got)
	}
}

// TestCoordinator_CommentsOverTheSocket follows a comment from one instance's
// frame to the store and back to the instances that serve the repository, as
// the connection's own identity, and to an instance that starts serving it.
func TestCoordinator_CommentsOverTheSocket(t *testing.T) {
	url, _, store := commentHarness(t, member)
	author := dial(t, url)
	defer closeConn(author)
	writeFrame(t, author, servingManifest(testRepo))
	if ev := readEvent(t, author); ev.Op != speccomment.OpSync || ev.Repo != testRepo || len(ev.Threads) != 0 {
		t.Fatalf("on connect = %+v, want an empty sync of %s", ev, testRepo)
	}

	create := createEvent("specs/x.md", "over the wire", "u_forged")
	create.Type = FrameSpecComment
	writeFrame(t, author, create)
	ev := readEvent(t, author)
	if ev.Op != speccomment.OpCreate || ev.Thread == nil || ev.Thread.AuthorSub != "u_1" || ev.Thread.OrgID != "org_1" {
		t.Fatalf("answer = %+v, want the thread as created by u_1 in org_1", ev)
	}
	stored, err := store.ThreadsForRepo(t.Context(), "org_1", testRepo)
	if err != nil || len(stored) != 1 || stored[0].ID != ev.Thread.ID || stored[0].Comments[0].Body != "over the wire" {
		t.Fatalf("stored = %+v (%v), want the thread that was sent back", stored, err)
	}

	// A second instance serves the repository only from its second manifest on.
	peer := dial(t, url)
	defer closeConn(peer)
	first, second := servingManifest(), servingManifest(testRepo)
	first.InstanceID, second.InstanceID = "inst_b", "inst_b"
	writeFrame(t, peer, first)
	writeFrame(t, peer, second)
	if ev := readEvent(t, peer); ev.Op != speccomment.OpSync || len(ev.Threads) != 1 || ev.Threads[0].ID != stored[0].ID {
		t.Errorf("after the workspace change = %+v, want a sync with the stored thread", ev)
	}
}

// TestCoordinator_ComputersWithTheSameID holds that every connection gets what
// is for it, whoever else is connected with the same id: a copy of the folder
// with the settings has it as well, and so has whoever read it somewhere.
func TestCoordinator_ComputersWithTheSameID(t *testing.T) {
	of, _, _ := teamHarness(t)
	connect := func(p Principal) *websocket.Conn {
		conn := dial(t, of(p))
		t.Cleanup(func() { closeConn(conn) })
		writeFrame(t, conn, servingManifest(testRepo))
		readEvent(t, conn) // the threads that are there
		return conn
	}
	desk, laptop, stranger := connect(member), connect(member), connect(Principal{Sub: "u_2", OrgID: "org_2"})
	for _, w := range []struct {
		text      string
		from      *websocket.Conn
		receivers []*websocket.Conn
	}{
		{"from the desk", desk, []*websocket.Conn{desk, laptop}},
		{"from the laptop", laptop, []*websocket.Conn{desk, laptop}},
		{"of another organization", stranger, []*websocket.Conn{stranger}},
	} {
		writeFrame(t, w.from, opOverTheWire(createEvent("specs/x.md", w.text, "")))
		for _, conn := range w.receivers {
			if ev := readEvent(t, conn); ev.Op != speccomment.OpCreate || ev.Thread.Comments[0].Body != w.text {
				t.Errorf("after a comment %s there is %+v", w.text, ev)
			}
		}
	}
}

// TestCoordinator_CommentFramesWithoutTheCapability holds that a comment frame
// is ignored when no comment service is attached.
func TestCoordinator_CommentFramesWithoutTheCapability(t *testing.T) {
	url, reg := acceptHarness(t, member)
	conn := dial(t, url)
	writeFrame(t, conn, servingManifest())
	create := createEvent("specs/x.md", "hi", "")
	create.Type = FrameSpecComment
	writeFrame(t, conn, create)
	writeFrame(t, conn, servingManifest(testRepo))
	waittest.For(t, 5*time.Second, func() bool { return len(reg.InstancesForRemote(testRepo)) == 1 })
	closeConn(conn)
	waittest.For(t, 5*time.Second, func() bool { return len(reg.InstancesForRemote(testRepo)) == 0 })
}

// pipeListener accepts the server ends of in-memory connections, so a test can
// run a WebSocket under a synthetic clock.
type pipeListener struct {
	conns  chan net.Conn
	done   chan struct{}
	client *losingConn // the client's end of the last connection
}

// losingConn is a connection whose outgoing bytes can be made to vanish, as
// they do when the network drops them, and whose incoming ones can take their time.
type losingConn struct {
	net.Conn
	losing atomic.Bool
	slow   atomic.Int64 // the nanoseconds for 4 KiB
}

func (c *losingConn) Read(p []byte) (int, error) {
	time.Sleep(time.Duration(c.slow.Load()))
	return c.Conn.Read(p[:min(len(p), 4<<10)])
}

func (c *losingConn) Write(p []byte) (int, error) {
	if c.losing.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *pipeListener) Close() error   { close(l.done); return nil }
func (l *pipeListener) Addr() net.Addr { return &net.UnixAddr{Name: "pipe", Net: "pipe"} }

func (l *pipeListener) dial(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	l.client = &losingConn{Conn: client}
	l.conns <- server
	return l.client, nil
}

// connectOverPipe connects to handle over a network in memory, for a test on a
// synthetic clock. Everything that it starts ends with the test.
func connectOverPipe(t *testing.T, handle http.HandlerFunc) (*websocket.Conn, *pipeListener) {
	t.Helper()
	ln := &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
	srv := &http.Server{Handler: handle}
	go func() { _ = srv.Serve(ln) }()
	transport := &http.Transport{DialContext: ln.dial}
	conn, _, err := websocket.Dial(t.Context(), "ws://coordinator/", &websocket.DialOptions{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.CloseNow()
		transport.CloseIdleConnections()
		_ = srv.Close()
	})
	return conn, ln
}

// answerPings reads from conn until it ends, which is what answers pings.
func answerPings(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	go func() {
		for {
			if _, _, err := conn.Read(t.Context()); err != nil {
				return
			}
		}
	}()
}

// TestCoordinator_SilentPeerIsDropped holds the liveness rule on a synthetic
// clock: a peer that answers pings stays registered however long it says
// nothing, and one that stops answering is dropped once a ping has gone
// unanswered for livenessTimeout.
func TestCoordinator_SilentPeerIsDropped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := NewRegistry()
		coord := NewCoordinator(reg)
		conn, ln := connectOverPipe(t, func(w http.ResponseWriter, r *http.Request) {
			coord.HandleWS(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: "u_1", OrgID: "org_1"})))
		})
		writeFrame(t, conn, servingManifest(testRepo))
		answerPings(t, conn)
		registered := func() bool { synctest.Wait(); return len(reg.InstancesForRemote(testRepo)) == 1 }

		time.Sleep(10*livenessTimeout + time.Second)
		if !registered() {
			t.Fatal("a peer that answers pings was dropped")
		}

		// From here on no answer arrives. The next ping goes out in just under
		// one interval, and the peer has livenessTimeout from then.
		ln.client.losing.Store(true)
		time.Sleep(pingInterval + livenessTimeout - 2*time.Second)
		if !registered() {
			t.Error("the peer was dropped before the liveness timeout")
		}
		time.Sleep(2 * time.Second)
		if registered() {
			t.Error("a silent peer is still registered after the liveness timeout")
		}
	})
}

func TestCoordinator_InstanceIDThatCannotBeKept(t *testing.T) {
	id, err := LoadOrCreateInstanceID(filepath.Join(t.TempDir(), "missing"))
	if err == nil || !strings.Contains(err.Error(), "persist instance id") || !errors.Is(err, fs.ErrNotExist) || id != "" {
		t.Errorf("LoadOrCreateInstanceID = %q, %v; want no id and the reason", id, err)
	}
}

func TestCoordinator_RemoteWithoutARepository(t *testing.T) {
	for _, raw := range []string{"https://github.com/", "https:///owner/repo", "git@github.com:", "git@github.com:.git"} {
		if got := NormalizeRemoteURL(raw); got != "" {
			t.Errorf("NormalizeRemoteURL(%q) = %q, want no key", raw, got)
		}
	}
}
