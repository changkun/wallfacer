// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"github.com/coder/websocket"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/auth"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// acceptHarness stands up the accept handler behind a context-injected
// principal (the same seam auth middleware uses, without a real JWKS server) and
// returns the ws:// dial URL plus the registry the handler feeds.
func acceptHarness(t *testing.T, p Principal) (string, *Registry) {
	t.Helper()
	reg := NewRegistry()
	coord := NewCoordinator(reg)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithIdentity(r.Context(), &authkit.Identity{Sub: p.Sub, OrgID: p.OrgID})
		coord.HandleWS(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), reg
}

// testRemote is the repository the instances of these tests serve.
const testRemote = "github.com/o/r"

var servesTestRemote = []WorkspaceRef{{Remote: testRemote}}

// serving counts the connected instances that serve testRemote.
func serving(reg *Registry) int { return len(reg.InstancesForRemote(testRemote)) }

func closeConn(c *websocket.Conn) { _ = c.Close(websocket.StatusNormalClosure, "") }

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

func writeFrame(t *testing.T, conn *websocket.Conn, v any) {
	t.Helper()
	b, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func TestAcceptRegistersManifest(t *testing.T) {
	url, reg := acceptHarness(t, Principal{Sub: "u_1", OrgID: "org_1"})
	conn := dial(t, url)
	defer closeConn(conn)

	m := NewManifest("inst_a", "laptop", "wallfacer/v1",
		servesTestRemote,
		[]string{"presence", "comments"})
	writeFrame(t, conn, m)

	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 1 })

	got := reg.InstancesForRemote(testRemote)[0]
	if got.Principal.Sub != "u_1" || got.Principal.OrgID != "org_1" {
		t.Errorf("principal = %+v, want {u_1 org_1}", got.Principal)
	}
	if got.ID() != "inst_a" {
		t.Errorf("instance id = %q, want inst_a", got.ID())
	}
}

func TestAcceptDerivesPrincipalFromContextNotManifest(t *testing.T) {
	// The handler's identity is u_real; the manifest carries no principal field,
	// but even a hand-rolled frame trying to smuggle one must not win.
	url, reg := acceptHarness(t, Principal{Sub: "u_real", OrgID: "org_real"})
	conn := dial(t, url)
	defer closeConn(conn)

	// A raw manifest frame with extra principal/org keys the struct ignores.
	writeFrame(t, conn, map[string]any{
		"type":        FrameManifest,
		"instance_id": "inst_b",
		"principal":   "u_forged",
		"org":         "org_forged",
		"workspaces":  servesTestRemote,
	})

	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 1 })
	if got := reg.InstancesForRemote(testRemote)[0].Principal; got != (Principal{Sub: "u_real", OrgID: "org_real"}) {
		t.Errorf("principal = %+v, want the one of the token", got)
	}
}

func TestAcceptManifestUpdate(t *testing.T) {
	url, reg := acceptHarness(t, Principal{Sub: "u_1", OrgID: "org_1"})
	conn := dial(t, url)
	defer closeConn(conn)

	writeFrame(t, conn, NewManifest("inst_a", "laptop", "v1", servesTestRemote, []string{"comments"}))
	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 1 })

	// Workspace-set change: re-send the manifest with a new remote.
	writeFrame(t, conn, NewManifest("inst_a", "laptop", "v1",
		[]WorkspaceRef{{Remote: "github.com/o/r2"}}, []string{"presence"}))

	waittest.For(t, 2*time.Second, func() bool { return len(reg.InstancesForRemote("github.com/o/r2")) == 1 })
	if n := serving(reg); n != 0 {
		t.Fatalf("%d instances still serve the repository that was closed", n)
	}
}

func TestAcceptLeaveOnClose(t *testing.T) {
	url, reg := acceptHarness(t, Principal{Sub: "u_1", OrgID: "org_1"})
	conn := dial(t, url)
	writeFrame(t, conn, NewManifest("inst_a", "laptop", "v1", servesTestRemote, nil))
	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 1 })

	closeConn(conn)
	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 0 })
}

func TestAcceptRejectsNonManifestFirstFrame(t *testing.T) {
	url, reg := acceptHarness(t, Principal{Sub: "u_1", OrgID: "org_1"})
	conn := dial(t, url)
	defer closeConn(conn)

	writeFrame(t, conn, map[string]any{"type": FrameSpecComment, "instance_id": "inst_a", "workspaces": servesTestRemote})

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("read = %v, want the connection closed for its first frame", err)
	}
	if n := serving(reg); n != 0 {
		t.Fatalf("%d instances registered without a manifest", n)
	}
}

func TestAcceptIgnoresUnknownFrameType(t *testing.T) {
	url, reg := acceptHarness(t, Principal{Sub: "u_1", OrgID: "org_1"})
	conn := dial(t, url)
	defer closeConn(conn)

	writeFrame(t, conn, NewManifest("inst_a", "laptop", "v1", servesTestRemote, nil))
	waittest.For(t, 2*time.Second, func() bool { return serving(reg) == 1 })

	// An unknown frame type must not drop the connection: the frame after it is
	// still read.
	writeFrame(t, conn, map[string]any{"type": "totally-unknown-future-type"})
	writeFrame(t, conn, NewManifest("inst_a", "laptop", "v1", []WorkspaceRef{{Remote: "github.com/o/r2"}}, nil))
	waittest.For(t, 2*time.Second, func() bool { return len(reg.InstancesForRemote("github.com/o/r2")) == 1 })
}
