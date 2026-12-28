// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// aServer notes with which token a computer has left it, and answers with a status.
func aServer(t *testing.T, status int) (_ Server, left chan string) {
	t.Helper()
	left = make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/api/edge" {
			left <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return Server(srv.URL), left
}

func in(server Server, id, organization string) Membership {
	return Membership{Server: server, ID: id, Computer: "laptop", PersonID: "p-1", Person: "Ada", Organization: "Org " + organization, OrganizationID: organization}
}

func save(t *testing.T, kept Kept, m Membership, token string) Membership {
	t.Helper()
	saved, err := kept.Save(t.Context(), m, token)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// has compares what is kept with what is wanted, by the IDs and the tokens.
func has(t *testing.T, when string, kept Kept, want ...string) {
	t.Helper()
	all, err := kept.Memberships()
	if err != nil {
		t.Fatalf("%s: %v", when, err)
	}
	var got []string
	for _, m := range all {
		token, err := kept.Token(m)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		got = append(got, m.ID+" "+token)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: %v, want %v", when, got, want)
	}
}

func filesIn(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestKept(t *testing.T) {
	server, left := aServer(t, http.StatusNoContent)
	other, leftOther := aServer(t, http.StatusNoContent)
	dir := filepath.Join(t.TempDir(), "new") // before the first `wallfacer run`
	kept := In(filepath.Join(dir, ".env"))
	has(t, "before anything was kept", kept)
	want := in(server, "e-1", "o-1")
	saved := save(t, kept, want, "t-1")
	if want.Secret = saved.Secret; saved != want {
		t.Errorf("kept is %+v, want %+v", saved, want)
	}
	second := save(t, kept, in(server, "e-2", "o-2"), "t-2") // at the same server
	save(t, kept, in(other, "e-3", "o-1"), "t-3")            // the ID says nothing at another one
	has(t, "with three", In(filepath.Join(dir, ".env")), "e-1 t-1", "e-2 t-2", "e-3 t-3")

	for _, f := range filesIn(t, dir) {
		info, err := f.Info()
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 && runtime.GOOS != "windows" {
			t.Errorf("%s has the mode %o; others can read it", f.Name(), mode)
		}
		text, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "t-1") && !strings.HasSuffix(f.Name(), ".secret") {
			t.Errorf("a token is in %s as well", f.Name())
		}
	}
	if len(left)+len(leftOther) > 0 {
		t.Error("a server was told that the computer has left")
	}

	// The same organization again has the place that it had.
	save(t, kept, in(server, "e-4", "o-1"), "t-4")
	has(t, "after joining one again", kept, "e-4 t-4", "e-2 t-2", "e-3 t-3")
	if token := <-left; token != "t-1" {
		t.Errorf("the server is told that %q has left", token)
	}

	for range 2 {
		if err := kept.Leave(t.Context(), second); err != nil {
			t.Fatal(err)
		}
	}
	has(t, "after leaving one", kept, "e-4 t-4", "e-3 t-3")
	if token := <-left; token != "t-2" || len(left)+len(leftOther) > 0 {
		t.Errorf("the server is told that %q has left, and %d more", token, len(left)+len(leftOther))
	}
	all, err := kept.Memberships()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if err := kept.Leave(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	if files := filesIn(t, dir); len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
}

// Version 0.8 knew one server, whose token has a name of its own.
func TestKept_OfVersion08(t *testing.T) {
	server, left := aServer(t, http.StatusNoContent)
	dir := t.TempDir()
	for name, text := range map[string]string{
		"server.json":   `{"server":"` + string(server) + `","id":"e-1","computer":"laptop","person_id":"p-1","person":"Ada","organization":"Acme","organization_id":"o-1"}`,
		"server.secret": "t-1",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	kept := In(filepath.Join(dir, ".env"))
	has(t, "as it was", kept, "e-1 t-1")
	save(t, kept, in(server, "e-2", "o-2"), "t-2")
	has(t, "with a second one", kept, "e-1 t-1", "e-2 t-2")
	save(t, kept, in(server, "e-3", "o-1"), "t-3")
	has(t, "after joining the first again", kept, "e-3 t-3", "e-2 t-2")
	if token := <-left; token != "t-1" {
		t.Errorf("the server is told that %q has left", token)
	}
	if _, err := os.Stat(filepath.Join(dir, "server.secret")); !os.IsNotExist(err) {
		t.Errorf("the token of before is still there: %v", err)
	}
}

// A server of before version 0.8 names its organizations without an ID.
func TestKept_WithoutTheIDOfAnOrganization(t *testing.T) {
	server, left := aServer(t, http.StatusNoContent)
	kept := In(filepath.Join(t.TempDir(), ".env"))
	first := Membership{Server: server, ID: "e-1", Organization: "Acme"}
	save(t, kept, first, "t-1")
	save(t, kept, Membership{Server: server, ID: "e-2", Organization: "Guild"}, "t-2")
	save(t, kept, Membership{Server: server, ID: "e-3", Organization: "Acme", OrganizationID: "o-1"}, "t-3")
	has(t, "by the name", kept, "e-3 t-3", "e-2 t-2")
	if token := <-left; token != "t-1" {
		t.Errorf("the server is told that %q has left", token)
	}
	if first.Key() == (Membership{Server: server, ID: "e-2"}).Key() || in(server, "e-1", "o-1").Key() != in(server, "e-2", "o-1").Key() {
		t.Error("the name of an organization here does not say which it is")
	}
}

func TestKept_WhenTheServerCannotBeTold(t *testing.T) {
	server, _ := aServer(t, http.StatusInternalServerError)
	kept := In(filepath.Join(t.TempDir(), ".env"))
	save(t, kept, in(server, "e-1", "o-1"), "t-1")
	m, err := kept.Save(t.Context(), in(server, "e-2", "o-1"), "t-2")
	if _, ok := errors.AsType[*Untold](err); !ok || m.Secret == "" {
		t.Errorf("joined again: %+v, %v", m, err)
	}
	has(t, "after joining again", kept, "e-2 t-2")
	err = kept.Leave(t.Context(), m)
	if untold, ok := errors.AsType[*Untold](err); !ok || untold.Server != server || !strings.Contains(err.Error(), string(server)) {
		t.Errorf("left: %v", err)
	}
	has(t, "after leaving", kept)
}

func TestKept_FinishesWhatAPersonHasConfirmed(t *testing.T) {
	var left atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			left.Add(1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"token":"t-1","id":"e-1","organization":"Acme","organization_id":"o-1"}`)
	}))
	t.Cleanup(srv.Close)
	offer := joining.Offer{Secret: "s", Seconds: 60}
	kept := In(filepath.Join(t.TempDir(), ".env"))
	if m, err := kept.Finish(t.Context(), Server(srv.URL), offer); err != nil || m.Organization != "Acme" {
		t.Errorf("joined %+v, %v", m, err)
	}
	has(t, "after it was confirmed", kept, "e-1 t-1")

	// What cannot be kept is of no use, and the server need not think that it is there.
	if _, err := In(filepath.Join(blocked(t, "server.json"), ".env")).Finish(t.Context(), Server(srv.URL), offer); err == nil {
		t.Error("a file that cannot be written counts as written")
	}
	if left.Load() != 1 {
		t.Errorf("the server is told %d times that the computer has left", left.Load())
	}
}

// The answer of the server can come while the person gives up. Which of the two the program
// sees first is chance, so this is tried often.
func TestKept_JoinsNothingThatAPersonHasGivenUp(t *testing.T) {
	kept := In(filepath.Join(t.TempDir(), ".env"))
	for range 200 {
		ctx, giveUp := context.WithCancel(t.Context())
		server := answering(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			giveUp()
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"token":"t-1","id":"e-1","organization":"Acme","organization_id":"o-1"}`)
		})
		if _, err := kept.Finish(ctx, server, joining.Offer{Secret: "s", Seconds: 60}); !errors.Is(err, context.Canceled) {
			t.Errorf("after giving up: %v", err)
		}
		if has(t, "after giving up", kept); t.Failed() {
			return
		}
	}
}

func TestKept_ThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept := In(filepath.Join(dir, ".env"))
	if all, err := kept.Memberships(); len(all) > 0 || err == nil {
		t.Errorf("joined %v, %v", all, err)
	}
	if _, err := kept.Save(t.Context(), in("https://wallfacer.example.com", "e-1", "o-1"), "t-1"); err == nil {
		t.Error("what cannot be read is written over")
	}
	if err := kept.Leave(t.Context(), Membership{}); err == nil {
		t.Error("nothing is known to have left")
	}
	for range 2 {
		if err := kept.Forget(); err != nil {
			t.Fatal(err)
		}
	}
	has(t, "after forgetting it", kept)
}

// blocked puts a folder that is not empty where Kept keeps a file, so that the
// file can be neither written, read nor removed.
func blocked(t *testing.T, name string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, name, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestKept_SaysThatNothingWasWritten(t *testing.T) {
	dir := blocked(t, "server.json")
	kept := In(filepath.Join(dir, ".env"))
	if _, err := kept.Save(t.Context(), in("https://wallfacer.example.com", "e-1", "o-1"), "t-1"); err == nil {
		t.Error("an organization that was not written counts as kept")
	}
	if err := kept.Forget(); err == nil {
		t.Error("a file that is still there counts as forgotten")
	}
	if files := filesIn(t, dir); len(files) != 1 {
		t.Errorf("a token is left behind: %v", files)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := In(filepath.Join(file, "settings", ".env")).Save(t.Context(), Membership{}, "t-1"); err == nil {
		t.Error("a folder that cannot be made counts as made")
	}
}

// A running wallfacer takes an organization and its token once the file has changed. Without
// the token the file must not change.
func TestKept_WithoutATokenThereIsNoOrganization(t *testing.T) {
	dir := blocked(t, "server.secret")
	if err := os.WriteFile(filepath.Join(dir, "server.json"), []byte(`{"server":"http://127.0.0.1:1","id":"e-1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	kept := In(filepath.Join(dir, ".env"))
	all, err := kept.Memberships()
	if err != nil || len(all) != 1 {
		t.Fatalf("joined %v, %v", all, err)
	}
	if token, err := kept.Token(all[0]); token != "" || err == nil {
		t.Errorf("token = %q, %v", token, err)
	}
	if err := kept.Leave(t.Context(), all[0]); err == nil {
		t.Error("a token that is still there counts as forgotten")
	}
	has(t, "after leaving", kept)

	// The settings say where secrets are, so without them there is no place for one.
	dir = blocked(t, ".env")
	kept = In(filepath.Join(dir, ".env"))
	if _, err := kept.Save(t.Context(), in("https://wallfacer.example.com", "e-1", "o-1"), "t-1"); err == nil {
		t.Error("a token that was not written counts as kept")
	}
	has(t, "without a token", kept)
}
