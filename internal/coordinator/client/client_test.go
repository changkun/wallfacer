// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/coordinator"
)

// acceptHarness stands up the real coordinator accept handler behind a
// context-injected principal (the seam auth middleware uses), so the connector
// is exercised against the genuine server side without a JWKS server.
func acceptHarness(t *testing.T, sub, org string) (wsURL string, reg *coordinator.Registry) {
	t.Helper()
	reg = coordinator.NewRegistry()
	coord := coordinator.NewCoordinator(reg)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithIdentity(r.Context(), &auth.Identity{Sub: sub, OrgID: org})
		coord.HandleWS(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), reg
}

// testRemote is the repository the instances of these tests serve.
const testRemote = "github.com/o/r"

// connected counts the instances the coordinator knows.
func connected(reg *coordinator.Registry) int { return len(reg.InstancesForRemote(testRemote)) }

func manifestFor(id string) func() coordinator.Manifest {
	return func() coordinator.Manifest {
		return coordinator.NewManifest(id, "wallfacer/test",
			[]coordinator.WorkspaceRef{{Remote: testRemote, Readable: true}}, []string{"presence"})
	}
}

// runConnector starts a connector with a cancellable context registered for
// cleanup, so no goroutine outlives the test.
func runConnector(t *testing.T, cfg Config) {
	t.Helper()
	c := NewConnector(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go c.Run(ctx)
}

// signedInAt is the access of an instance that is signed in at one server.
func signedInAt(url string) func() (Access, bool) {
	return func() (Access, bool) { return Access{URL: url, Token: "tok", Login: "u_1"}, true }
}

func TestConnectorRegistersWhenEnabled(t *testing.T) {
	url, reg := acceptHarness(t, "u_1", "org_1")
	runConnector(t, Config{
		Access:   signedInAt(url),
		OptedIn:  func() bool { return true },
		Manifest: manifestFor("inst_client"),
	})

	waittest.For(t, 3*time.Second, func() bool { return connected(reg) == 1 })
	if got := reg.InstancesForRemote(testRemote)[0]; got.ID() != "inst_client" || got.Principal.OrgID != "org_1" {
		t.Fatalf("registered %+v, want inst_client of org_1", got)
	}
}

func TestConnectorAnnouncesTheWorkspacesOfNow(t *testing.T) {
	const second = "github.com/o/second"
	url, reg := acceptHarness(t, "u_1", "org_1")
	var remote atomic.Value
	remote.Store(testRemote)
	c := NewConnector(Config{
		Access:  signedInAt(url),
		OptedIn: func() bool { return true },
		Manifest: func() coordinator.Manifest {
			return coordinator.NewManifest("inst_client", "wallfacer/test",
				[]coordinator.WorkspaceRef{{Remote: remote.Load().(string), Readable: true}}, []string{"presence"})
		},
	})

	// Without a connection there is nobody to tell.
	c.Announce()
	if err := c.Send(c.cfg.Manifest()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("Send without a connection = %v, want ErrNotConnected", err)
	}

	go c.Run(t.Context())
	waittest.For(t, 3*time.Second, c.Connected)
	remote.Store(second)
	c.Announce()
	waittest.For(t, 3*time.Second, func() bool {
		return len(reg.InstancesForRemote(second)) == 1 && connected(reg) == 0
	})
}

// What is for the server of one login does not go to that of another.
func TestConnectorSendsAsALogin(t *testing.T) {
	url, _ := acceptHarness(t, "u_1", "org_1")
	begun := make(chan bool, 1)
	var c *Connector
	c = NewConnector(Config{
		Access:    signedInAt(url),
		OptedIn:   func() bool { return true },
		Manifest:  manifestFor("inst_client"),
		OnConnect: func() { begun <- c.Connected() },
	})
	if err := c.SendAs("u_1", c.cfg.Manifest()); !errors.Is(err, ErrNotConnected) {
		t.Errorf("without a connection: %v", err)
	}
	go c.Run(t.Context())
	if !<-begun {
		t.Error("a connection that has begun takes no frames")
	}
	if err := c.SendAs("u_1", c.cfg.Manifest()); err != nil {
		t.Errorf("to its own server: %v", err)
	}
	if err := c.SendAs("u_2", c.cfg.Manifest()); !errors.Is(err, ErrNotConnected) {
		t.Errorf("to that of another login: %v", err)
	}
}

func TestConnectorWaitsForTheOptIn(t *testing.T) {
	url, reg := acceptHarness(t, "u_1", "org_1")
	var optedIn atomic.Bool
	runConnector(t, Config{
		Access:   signedInAt(url),
		OptedIn:  optedIn.Load,
		Manifest: manifestFor("inst_client"),
	})

	// The gate must keep the connector from dialing at all.
	time.Sleep(400 * time.Millisecond)
	if connected(reg) != 0 {
		t.Fatalf("opted-out connector dialed: %d connected, want 0", connected(reg))
	}

	// It is asked again while it waits, so no restart is needed.
	optedIn.Store(true)
	waittest.For(t, 2*disabledRecheck, func() bool { return connected(reg) == 1 })
}

func TestConnectorGateBlocksWhenSignedOut(t *testing.T) {
	url, reg := acceptHarness(t, "u_1", "org_1")
	runConnector(t, Config{
		Access:   func() (Access, bool) { return Access{URL: url}, false }, // opted in but not signed in
		OptedIn:  func() bool { return true },
		Manifest: manifestFor("inst_client"),
	})

	time.Sleep(400 * time.Millisecond)
	if connected(reg) != 0 {
		t.Fatalf("signed-out connector dialed: %d connected, want 0", connected(reg))
	}
}

func TestConnectorTearsDownOnOptOut(t *testing.T) {
	url, reg := acceptHarness(t, "u_1", "org_1")
	var optedIn atomic.Bool
	optedIn.Store(true)
	runConnector(t, Config{
		Access:       signedInAt(url),
		OptedIn:      optedIn.Load,
		Manifest:     manifestFor("inst_client"),
		PingInterval: 100 * time.Millisecond,
	})

	waittest.For(t, 3*time.Second, func() bool { return connected(reg) == 1 })

	// Flip the opt-in off: the live connection must tear down promptly and the
	// instance leave the registry (clean close, not a 60 s liveness wait).
	optedIn.Store(false)
	waittest.For(t, 3*time.Second, func() bool { return connected(reg) == 0 })
}

// A connection can be dead without being closed, for example after the computer
// slept. The pings notice it, and the connector dials again.
func TestConnectorReplacesASilentConnection(t *testing.T) {
	var accepted atomic.Int32
	over := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		accepted.Add(1)
		<-over // answers no ping, because it reads nothing
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(over) })
	runConnector(t, Config{
		Access:       signedInAt("ws" + strings.TrimPrefix(srv.URL, "http")),
		OptedIn:      func() bool { return true },
		Manifest:     manifestFor("inst_client"),
		PingInterval: 20 * time.Millisecond,
		BaseBackoff:  time.Millisecond,
	})
	waittest.For(t, 5*time.Second, func() bool { return accepted.Load() >= 2 })
}

// TestConnectorFlagsAuthRejection covers the silent-failure that hid the
// coordination "503 / invalid audience" bug: a coordinator that refuses the
// token with 401 must leave AuthRejected() set (and never Connected()), so the
// status surface can show a fixable auth error instead of an endless spinner.
func TestConnectorFlagsAuthRejection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "invalid audience", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	c := NewConnector(Config{
		Access:      signedInAt(wsURL),
		OptedIn:     func() bool { return true },
		Manifest:    manifestFor("inst_client"),
		BaseBackoff: 10 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go c.Run(ctx)

	waittest.For(t, 3*time.Second, c.AuthRejected)
	if c.Connected() {
		t.Fatal("Connected() = true after a 401 dial")
	}
}

func TestJitterFullRange(t *testing.T) {
	c := NewConnector(Config{Rand: func() float64 { return 0 }})
	if got := c.jitter(10 * time.Second); got != 0 {
		t.Errorf("jitter at rand=0 = %v, want 0", got)
	}
	c = NewConnector(Config{Rand: func() float64 { return 0.5 }})
	if got := c.jitter(10 * time.Second); got != 5*time.Second {
		t.Errorf("jitter at rand=0.5 = %v, want 5s", got)
	}
}

// Whoever signs in at another server, or as somebody else, is connected as that
// without a restart, and also when the connection before was refused. A token
// that is renewed ends nothing.
func TestConnectorFollowsTheLogin(t *testing.T) {
	first, atFirst := acceptHarness(t, "u_1", "org_1")
	second, atSecond := acceptHarness(t, "u_2", "org_2")
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(refusing.Close)

	var access atomic.Value
	var asked, forgotten atomic.Int32
	access.Store(Access{URL: "ws" + strings.TrimPrefix(refusing.URL, "http"), Token: "old", Login: "refused"})
	c := NewConnector(Config{
		Access:      func() (Access, bool) { asked.Add(1); return access.Load().(Access), true },
		Forget:      func() { forgotten.Add(1) },
		OptedIn:     func() bool { return true },
		Manifest:    manifestFor("inst_client"),
		BaseBackoff: time.Hour,
		MaxBackoff:  time.Hour,
		Rand:        func() float64 { return 0.99 },
	})
	go c.Run(t.Context())
	waittest.For(t, 5*time.Second, c.AuthRejected)

	// A server that is away has refused nobody.
	access.Store(Access{URL: "ws://127.0.0.1:1", Token: "tok", Login: "away"})
	waittest.For(t, 5*time.Second, func() bool { return !c.AuthRejected() })

	access.Store(Access{URL: first, Token: "tok", Login: "first"})
	waittest.For(t, 5*time.Second, func() bool { return connected(atFirst) == 1 })
	held, forgot := atFirst.InstancesForRemote(testRemote)[0], forgotten.Load()
	access.Store(Access{URL: first, Token: "renewed", Login: "first"})
	before := asked.Load()
	waittest.For(t, 5*time.Second, func() bool { return asked.Load() > before+1 })
	if now := atFirst.InstancesForRemote(testRemote); len(now) != 1 || now[0].Conn != held.Conn {
		t.Error("the connection ended with the token that was renewed")
	}
	if forgotten.Load() != forgot {
		t.Error("what arrived was forgotten with the token that was renewed")
	}

	access.Store(Access{URL: second, Token: "tok", Login: "second"})
	waittest.For(t, 5*time.Second, func() bool { return connected(atSecond) == 1 && connected(atFirst) == 0 })
	if forgotten.Load() != forgot+1 {
		t.Errorf("what arrived before was forgotten %d times, want once", forgotten.Load()-forgot)
	}
}

// The comments on a repository come as one frame, which can be far more than a frame is by
// default allowed to have.
func TestConnectorTakesALargeFrame(t *testing.T) {
	url, reg := acceptHarness(t, "u_1", "org_1")
	got := make(chan int, 1)
	var calls atomic.Int32
	runConnector(t, Config{
		Access: signedInAt(url), OptedIn: func() bool { return true }, Manifest: manifestFor("inst_large"),
		OnInbound: func(b []byte) { got <- len(b) }, OnConnect: func() { calls.Add(1) }, BaseBackoff: time.Millisecond,
	})
	waittest.For(t, 5*time.Second, func() bool { return connected(reg) == 1 })
	body := strings.Repeat("a", 300<<10)
	if err := reg.InstancesForRemote(testRemote)[0].Conn.Send(map[string]string{"type": "spec-comment", "body": body}); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, 5*time.Second, func() bool { return len(got) == 1 || calls.Load() > 1 })
	if calls.Load() != 1 || len(got) != 1 || <-got < len(body) {
		t.Fatalf("%d connections, want one that takes the frame", calls.Load())
	}
}
