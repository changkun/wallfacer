// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/coordinator/client"
	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// joinedAt returns where a computer keeps the server that it has joined.
func joinedAt(t *testing.T, server joining.Server) joining.Kept {
	t.Helper()
	kept := joining.In(filepath.Join(t.TempDir(), ".env"))
	join(t, kept, server, "e-1")
	return kept
}

// join keeps a server under the id that it gave the computer. The token is t-
// and that id.
func join(t *testing.T, kept joining.Kept, server joining.Server, id string) {
	t.Helper()
	m := joining.Membership{Server: server, ID: id, Computer: "laptop", PersonID: "p-1", Person: "Ada", Organization: "Acme"}
	if _, err := kept.Save(t.Context(), m, "t-"+id); err != nil {
		t.Fatal(err)
	}
}

// A token is good for the server that gave it. Whichever server the comments go
// to, it is shown its own and never that of the other.
// leave has a computer leave all organizations. Their servers need not be there.
func leave(t *testing.T, kept joining.Kept) {
	t.Helper()
	all, err := kept.Memberships()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		err := kept.Leave(t.Context(), m)
		if _, ok := errors.AsType[*joining.Untold](err); err != nil && !ok {
			t.Fatal(err)
		}
	}
}

func TestCommentServers_ShowEachServerItsOwnToken(t *testing.T) {
	kept := joining.In(filepath.Join(t.TempDir(), ".env"))
	signedIn := true
	servers := commentServers{
		joined:     &joinedServer{kept: kept},
		configured: "wss://comments.example/api/coordination/ws",
		latere:     func() (string, bool) { return "actor", signedIn },
	}
	wants := func(when string, want client.Access, ok bool) {
		t.Helper()
		if got, gotOK := servers.access(); got != want || gotOK != ok {
			t.Errorf("%s: %+v, %v; want %+v, %v", when, got, gotOK, want, ok)
		}
	}
	latere := client.Access{URL: "wss://comments.example/api/coordination/ws", Token: "actor", Login: "latere.ai"}
	wants("with a sign-in at latere.ai alone", latere, true)

	join(t, kept, "https://wallfacer.example.com", "e-1")
	first := client.Access{URL: "wss://wallfacer.example.com/api/coordination/ws", Token: "t-e-1", Login: "e-1"}
	wants("after joining a server", first, true)
	signedIn = false
	wants("signed out at latere.ai", first, true)

	leave(t, kept)
	join(t, kept, "http://localhost:8080", "e-2")
	wants("after joining another one", client.Access{URL: "ws://localhost:8080/api/coordination/ws", Token: "t-e-2", Login: "e-2"}, true)

	leave(t, kept)
	latere.Token = "actor"
	wants("after leaving it", latere, false)

	servers.configured = ""
	wants("with no server", client.Access{}, false)
	if servers.any() {
		t.Error("there is a server")
	}
}

// What is kept of the server can be damaged. The computer is then connected to
// none, and says that a server is there when only the token is missing.
func TestCommentServers_WithoutWhatIsKept(t *testing.T) {
	dir := t.TempDir()
	kept := joining.In(filepath.Join(dir, ".env"))
	join(t, kept, "https://wallfacer.example.com", "e-1")
	e := &Edge{sharing: &coordinationGate{servers: commentServers{joined: &joinedServer{kept: kept}}}}
	e.sharing.SetOptedIn(true)

	got := statusOf(t, e)
	want := joinedAs{Server: "https://wallfacer.example.com", PersonID: "p-1", Person: "Ada", Organization: "Acme"}
	if got.State != coordinationConnecting || got.Joined == nil || *got.Joined != want {
		t.Errorf("got %+v (%+v), want connecting as %+v", got, got.Joined, want)
	}

	secrets, err := filepath.Glob(filepath.Join(dir, "*.secret"))
	if err != nil || len(secrets) != 1 {
		t.Fatalf("the token is in %v, %v", secrets, err)
	}
	if err := os.Remove(secrets[0]); err != nil {
		t.Fatal(err)
	}
	e.sharing.servers.joined = &joinedServer{kept: kept} // as after a restart
	if got := statusOf(t, e); got.State != coordinationSignedOut || got.Joined == nil {
		t.Errorf("without the token: %+v", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "server.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, e); got.State != coordinationNoServer || got.Joined != nil {
		t.Errorf("without the server: %+v", got)
	}
}
