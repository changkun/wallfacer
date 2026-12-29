// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

func TestStaleCandidates_FlagsChangedAffects(t *testing.T) {
	t.Parallel()
	repo := initGitTestRepo(t)
	h, ws := newTestHandlerWithWorkspacesFromRepo(t, repo)

	// A code file under internal/x/, committed now (commit date = today).
	if err := os.MkdirAll(filepath.Join(ws, "internal/x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "internal/x/foo.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ws, "add", "internal/x/foo.go")
	runGit(t, ws, "commit", "-m", "add foo.go")

	// A complete spec that affects foo.go, last updated long before the commit.
	writeFanoutSpec(t, ws, "done.md", "complete", "shipped", nil, []string{"internal/x/foo.go"})
	runGit(t, ws, "add", "specs/")
	runGit(t, ws, "commit", "-m", "seed spec")

	got := fetchStaleCandidates(t, h)
	if len(got) != 1 || got[0].Path != "specs/done.md" {
		t.Fatalf("candidates = %+v, want only specs/done.md", got)
	}

	// Bump the spec's updated date past every commit; it is no longer flagged.
	done := filepath.Join(ws, "specs/done.md")
	text, err := os.ReadFile(done)
	if err != nil {
		t.Fatal(err)
	}
	text = regexp.MustCompile(`(?m)^updated: .*$`).ReplaceAll(text, []byte("updated: 2099-01-01"))
	if err := os.WriteFile(done, text, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := fetchStaleCandidates(t, h); len(got) != 0 {
		t.Errorf("after updated bump, candidates = %+v, want none", got)
	}
}

func TestDismissAllStaleCandidates(t *testing.T) {
	t.Parallel()
	repo := initGitTestRepo(t)
	h, ws := newTestHandlerWithWorkspacesFromRepo(t, repo)

	if err := os.MkdirAll(filepath.Join(ws, "internal/x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "internal/x/foo.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, ws, "add", "internal/x/foo.go")
	runGit(t, ws, "commit", "-m", "add foo.go")
	writeFanoutSpec(t, ws, "done.md", "complete", "shipped", nil, []string{"internal/x/foo.go"})
	runGit(t, ws, "add", "specs/")
	runGit(t, ws, "commit", "-m", "seed spec")

	if got := fetchStaleCandidates(t, h); len(got) != 1 {
		t.Fatalf("precondition: want 1 candidate, got %d", len(got))
	}

	req := httptest.NewRequest(http.MethodPost, "/api/specs/dismiss-stale-candidates", nil)
	w := httptest.NewRecorder()
	h.DismissAllStaleCandidates(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Dismissed int `json:"dismissed"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp, jsonopt.Read)
	if resp.Dismissed != 1 {
		t.Errorf("dismissed = %d, want 1", resp.Dismissed)
	}
	// Status unchanged; the candidate no longer flags (updated bumped past the commit).
	s, _ := spec.ParseFile(filepath.Join(ws, "specs/done.md"))
	if s.Status != spec.StatusComplete {
		t.Errorf("status = %q, want complete (dismiss must not change status)", s.Status)
	}
	if got := fetchStaleCandidates(t, h); len(got) != 0 {
		t.Errorf("after dismiss-all, candidates = %+v, want none", got)
	}
}

func fetchStaleCandidates(t *testing.T, h *Board) []spec.StaleCandidate {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/specs/stale-candidates", nil)
	w := httptest.NewRecorder()
	h.StaleCandidates(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Candidates []spec.StaleCandidate `json:"candidates"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.Candidates
}
