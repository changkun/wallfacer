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
)

// writePageFixture builds a workspace whose artifacts/ dir holds a deck, a
// nested page, and a non-web file, plus a whitelisted file OUTSIDE the
// pages dir to probe containment.
func writePageFixture(t *testing.T) string {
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
		filepath.Join(ws, "escape.html"):    "<p>outside pages</p>",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ws
}

func servePage(t *testing.T, h *Board, relPath string) *httptest.ResponseRecorder {
	t.Helper()
	ticket := h.pageTickets.issue(h.pagesRoot(), time.Now())
	req := httptest.NewRequest(http.MethodGet, "/page/"+ticket+"/"+relPath, nil)
	req.SetPathValue("ticket", ticket)
	req.SetPathValue("path", relPath)
	rec := httptest.NewRecorder()
	h.ServePage(rec, req)
	return rec
}

func TestServePage_ServesHTMLWithType(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	rec := servePage(t, h, "deck.html")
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
		t.Errorf("body missing page contents: %q", rec.Body.String())
	}
}

func TestServePage_NestedPath(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	rec := servePage(t, h, "sub/r.html")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "nested") {
		t.Fatalf("nested page not served: status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestServePage_RejectsTraversalOutOfRoot(t *testing.T) {
	t.Parallel()
	// escape.html has a whitelisted extension but lives outside artifacts/, so
	// only os.OpenRoot containment (not the content-type policy) can stop it.
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	rec := servePage(t, h, "../escape.html")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal returned %d, want 404; body=%q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "outside artifacts") {
		t.Fatal("traversal leaked a file outside the pages root")
	}
}

func TestServePage_RejectsNonWebExtension(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	rec := servePage(t, h, "notes.go")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("non-web file returned %d, want 404", rec.Code)
	}
}

func TestServePage_MissingFileIs404(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	if rec := servePage(t, h, "nope.html"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing file returned %d, want 404", rec.Code)
	}
}

func TestServePage_NoWorkspaceIs404(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	if rec := servePage(t, h, "deck.html"); rec.Code != http.StatusNotFound {
		t.Fatalf("no-workspace returned %d, want 404", rec.Code)
	}
}

func TestListPages_ListsWebFilesOnly(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	req := httptest.NewRequest(http.MethodGet, "/api/pages", nil)
	rec := httptest.NewRecorder()
	h.ListPages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp struct {
		Pages []PageFile `json:"pages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	paths := map[string]PageFile{}
	for _, a := range resp.Pages {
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
	ticket, path, _ := strings.Cut(strings.TrimPrefix(paths["deck.html"].URL, "/page/"), "/")
	if got := h.pageTickets.folder(ticket, time.Now()); path != "deck.html" || got != h.pagesRoot() {
		t.Errorf("deck url = %q, whose ticket reads %q", paths["deck.html"].URL, got)
	}
}

// TestListPages_NewestFirst pins the listing order documented on
// ListPages: most recently modified first. The fixture deliberately gives
// the lexically last file the newest mtime, so a walk-order or ascending sort
// would fail here.
func TestListPages_NewestFirst(t *testing.T) {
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

	h := newStaticWorkspaceHandler(t, []string{ws})
	req := httptest.NewRequest(http.MethodGet, "/api/pages", nil)
	rec := httptest.NewRecorder()
	h.ListPages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var resp struct {
		Pages []PageFile `json:"pages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := make([]string, 0, len(resp.Pages))
	for _, a := range resp.Pages {
		got = append(got, a.Path)
	}
	want := []string{"c.html", "b.html", "a.html"}
	if !slices.Equal(got, want) {
		t.Errorf("listing order = %v, want %v (newest first)", got, want)
	}
}

func TestListPages_EmptyWhenNoDir(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{t.TempDir()}) // no artifacts/ subdir
	req := httptest.NewRequest(http.MethodGet, "/api/pages", nil)
	rec := httptest.NewRecorder()
	h.ListPages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"pages":[]`) {
		t.Errorf("expected empty pages array, got %q", rec.Body.String())
	}
}

// TestPageTickets holds what a ticket opens and for how long, and that the
// addresses in a list stay the same while a ticket is young.
func TestPageTickets(t *testing.T) {
	t.Parallel()
	var tickets pageTickets
	start := time.Now()
	first := tickets.issue("/w/a/artifacts", start)
	if again := tickets.issue("/w/a/artifacts", start.Add(pageTicketLife/2-time.Second)); again != first {
		t.Error("a young ticket was replaced")
	}
	if other := tickets.issue("/w/b/artifacts", start); other == first {
		t.Error("two folders share a ticket")
	}
	next := tickets.issue("/w/a/artifacts", start.Add(pageTicketLife/2))
	if next == first {
		t.Error("an old ticket was given out again")
	}
	for _, tt := range []struct {
		name, ticket string
		at           time.Duration
		want         string
	}{
		{"the first one, just before its end", first, pageTicketLife - time.Second, "/w/a/artifacts"},
		{"the first one, at its end", first, pageTicketLife, ""},
		{"the next one, at the same time", next, pageTicketLife, "/w/a/artifacts"},
		{"an invented one", "deck.html", 0, ""},
		{"none", "", 0, ""},
	} {
		if got := tickets.folder(tt.ticket, start.Add(tt.at)); got != tt.want {
			t.Errorf("%s reads %q, want %q", tt.name, got, tt.want)
		}
	}
	tickets.issue("/w/c/artifacts", start.Add(2*pageTicketLife))
	if len(tickets.open) != 1 {
		t.Errorf("%d tickets are kept, want only the one that is valid", len(tickets.open))
	}
}

// TestServePage_WithoutATicket holds that nothing but a ticket opens a file.
func TestServePage_WithoutATicket(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, []string{writePageFixture(t)})
	wantResponse(t, callRoute(t, h.ServePage, http.MethodGet, "/", "", "ticket", "invented", "path", "deck.html"), http.StatusNotFound, "not valid any more")
}
