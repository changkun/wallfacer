// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace"
)

// writeArtifactFixture builds a workspace whose artifacts/ dir holds a deck, a
// nested artifact, and a non-web file, plus a whitelisted file OUTSIDE the
// artifacts dir to probe containment.
func writeArtifactFixture(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	art := filepath.Join(ws, "artifacts")
	if err := os.MkdirAll(filepath.Join(art, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(art, "deck.html"):     "<title>DECK</title><h1>slides</h1>",
		filepath.Join(art, "sub", "r.html"): "<p>nested</p>",
		filepath.Join(art, "notes.go"):      "package main // not a web file",
		filepath.Join(ws, "escape.html"):    "<p>outside artifacts</p>",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func serveArtifact(t *testing.T, h *Board, relPath string) *httptest.ResponseRecorder {
	t.Helper()
	ticket := h.artifactTickets.issue(h.artifactsRoot(t.Context()), time.Now())
	req := httptest.NewRequest(http.MethodGet, "/artifact/"+ticket+"/"+relPath, nil)
	req.SetPathValue("ticket", ticket)
	req.SetPathValue("path", relPath)
	rec := httptest.NewRecorder()
	h.ServeArtifact(rec, req)
	return rec
}

func TestServeArtifact_ServesHTMLWithType(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	rec := serveArtifact(t, h, "deck.html")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("content-type = %q, want text/html; charset=utf-8", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("cache-control = %q, want no-store", cc)
	}
	for name, want := range map[string]string{
		"X-Content-Type-Options":      "nosniff",
		"Referrer-Policy":             "no-referrer",
		"Access-Control-Allow-Origin": "*",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	policy := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(policy, "sandbox allow-scripts") || strings.Contains(policy, "allow-same-origin") {
		t.Errorf("policy = %q, want a sandbox without the origin of the console", policy)
	}
	if !strings.Contains(rec.Body.String(), "DECK") {
		t.Errorf("body missing artifact contents: %q", rec.Body.String())
	}
}

func TestServeArtifact_NestedPath(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	rec := serveArtifact(t, h, "sub/r.html")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "nested") {
		t.Fatalf("nested artifact not served: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestServeArtifact_RejectsTraversalOutOfRoot(t *testing.T) {
	t.Parallel()
	// escape.html has a whitelisted extension but lives outside artifacts/, so
	// only os.OpenRoot containment (not the content-type policy) can stop it.
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	rec := serveArtifact(t, h, "../escape.html")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal returned %d, want 404; body=%q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "outside artifacts") {
		t.Fatal("traversal leaked a file outside the artifacts root")
	}
}

func TestServeArtifact_RejectsNonWebExtension(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	rec := serveArtifact(t, h, "notes.go")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("non-web file returned %d, want 404", rec.Code)
	}
}

func TestServeArtifact_MissingFileIs404(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	if rec := serveArtifact(t, h, "nope.html"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing file returned %d, want 404", rec.Code)
	}
}

func TestServeArtifact_NoWorkspaceIs404(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, nil)}}
	if rec := serveArtifact(t, h, "deck.html"); rec.Code != http.StatusNotFound {
		t.Fatalf("no-workspace returned %d, want 404", rec.Code)
	}
}

func TestListArtifacts_ListsWebFilesOnly(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	req := httptest.NewRequest(http.MethodGet, "/api/artifacts", nil)
	rec := httptest.NewRecorder()
	h.ListArtifacts(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp struct {
		Artifacts []ArtifactInfo `json:"artifacts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	paths := map[string]ArtifactInfo{}
	for _, a := range resp.Artifacts {
		paths[a.Path] = a
	}
	if _, ok := paths["deck.html"]; !ok {
		t.Errorf("deck.html not listed; got %v", paths)
	}
	if _, ok := paths["sub/r.html"]; !ok {
		t.Errorf("nested sub/r.html not listed; got %v", paths)
	}
	if _, ok := paths["notes.go"]; ok {
		t.Error("non-web notes.go should not be listed")
	}
	ticket, path, _ := strings.Cut(strings.TrimPrefix(paths["deck.html"].URL, "/artifact/"), "/")
	if got := h.artifactTickets.folder(ticket, time.Now()); path != "deck.html" || got != h.artifactsRoot(t.Context()) {
		t.Errorf("deck url = %q, whose ticket reads %q", paths["deck.html"].URL, got)
	}
}

// TestListArtifacts_NewestFirst pins the listing order documented on
// ListArtifacts: most recently modified first. The fixture deliberately gives
// the lexically last file the newest mtime, so a walk-order or ascending sort
// would fail here.
func TestListArtifacts_NewestFirst(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	art := filepath.Join(ws, "artifacts")
	if err := os.MkdirAll(art, 0o755); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	// name -> age rank: "a" oldest, "c" newest, so newest-first is c, b, a.
	ages := map[string]time.Duration{"a.html": 0, "b.html": time.Minute, "c.html": 2 * time.Minute}
	for name, age := range ages {
		p := filepath.Join(art, name)
		if err := os.WriteFile(p, []byte("<p>"+name+"</p>"), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := base.Add(age)
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}

	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{ws})}}
	req := httptest.NewRequest(http.MethodGet, "/api/artifacts", nil)
	rec := httptest.NewRecorder()
	h.ListArtifacts(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp struct {
		Artifacts []ArtifactInfo `json:"artifacts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := make([]string, 0, len(resp.Artifacts))
	for _, a := range resp.Artifacts {
		got = append(got, a.Path)
	}
	want := []string{"c.html", "b.html", "a.html"}
	if !slices.Equal(got, want) {
		t.Errorf("listing order = %v, want %v (newest first)", got, want)
	}
}

func TestListArtifacts_EmptyWhenNoDir(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{t.TempDir()})}} // no artifacts/ subdir
	req := httptest.NewRequest(http.MethodGet, "/api/artifacts", nil)
	rec := httptest.NewRecorder()
	h.ListArtifacts(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"artifacts":[]`) {
		t.Errorf("expected empty artifacts array, got %q", rec.Body.String())
	}
}

// TestArtifactTickets holds what a ticket opens and for how long, and that the
// addresses in a list stay the same while a ticket is young.
func TestArtifactTickets(t *testing.T) {
	t.Parallel()
	var tickets artifactTickets
	start := time.Now()
	first := tickets.issue("/w/a/artifacts", start)
	if again := tickets.issue("/w/a/artifacts", start.Add(artifactTicketLife/2-time.Second)); again != first {
		t.Error("a young ticket was replaced")
	}
	if other := tickets.issue("/w/b/artifacts", start); other == first {
		t.Error("two folders share a ticket")
	}
	next := tickets.issue("/w/a/artifacts", start.Add(artifactTicketLife/2))
	if next == first {
		t.Error("an old ticket was given out again")
	}
	for _, tt := range []struct {
		name, ticket string
		at           time.Duration
		want         string
	}{
		{"the first one, just before its end", first, artifactTicketLife - time.Second, "/w/a/artifacts"},
		{"the first one, at its end", first, artifactTicketLife, ""},
		{"the next one, at the same time", next, artifactTicketLife, "/w/a/artifacts"},
		{"an invented one", "deck.html", 0, ""},
		{"none", "", 0, ""},
	} {
		if got := tickets.folder(tt.ticket, start.Add(tt.at)); got != tt.want {
			t.Errorf("%s reads %q, want %q", tt.name, got, tt.want)
		}
	}
	tickets.issue("/w/c/artifacts", start.Add(2*artifactTicketLife))
	if len(tickets.open) != 1 {
		t.Errorf("%d tickets are kept, want only the one that is valid", len(tickets.open))
	}
}

// TestServeArtifact_WithoutATicket holds that nothing but a ticket opens a file.
func TestServeArtifact_WithoutATicket(t *testing.T) {
	t.Parallel()
	h := &Board{Handler: &Handler{workspace: workspace.NewStatic(nil, []string{writeArtifactFixture(t)})}}
	wantResponse(t, callRoute(t, h.ServeArtifact, http.MethodGet, "/", "", "ticket", "invented", "path", "deck.html"), http.StatusNotFound, "not valid any more")
}
