// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// TestContractRoutes_AllRegisteredInMux asks the server for every route of the
// contract. Routes itself panics on a route without an endpoint and on an
// endpoint without a route.
func TestContractRoutes_AllRegisteredInMux(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer s.Close()

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	h := newHandler(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()

	mux := New(h, calendar.NewBook(t.TempDir())).Routes(reg, IndexViewData{}, testFS(t), nil)

	// Substitute path parameters with concrete values so the mux can match the
	// pattern. We only need the matched pattern string — we do not execute handlers.
	dummyID := uuid.New().String()
	dummyFile := "turn-0001.json"

	for _, route := range apicontract.Routes {
		t.Run(fmt.Sprintf("%s %s", route.Method, route.Pattern), func(t *testing.T) {
			path := route.Pattern
			path = strings.ReplaceAll(path, "{id}", dummyID)
			path = strings.ReplaceAll(path, "{filename}", dummyFile)
			path = strings.ReplaceAll(path, "{path...}", "a/b.html")
			path = strings.ReplaceAll(path, "{slug...}", "guide/board")

			req := httptest.NewRequest(route.Method, path, nil)
			_, matchedPattern := mux.Handler(req)

			if matchedPattern == "" {
				t.Errorf("route %q (%s %s) is not registered in the mux",
					route.Name, route.Method, route.Pattern)
				return
			}
			wantPattern := route.FullPattern()
			if matchedPattern != wantPattern {
				t.Errorf("route %q: mux matched %q, want %q",
					route.Name, matchedPattern, wantPattern)
			}
		})
	}
}

// TestIdeateRoutesRemoved guards against reintroduction of the retired
// idea-agent / brainstorm HTTP surface. The /api/ideate status, trigger, and
// cancel endpoints were removed with the idea-agent subsystem; any of them
// returning anything other than 404/405 means a handler was wired back in.
//
// See specs/local/remove-idea-agent-subsystem.md for the rationale —
// brainstorming is now an ordinary scheduled routine.
func TestIdeateRoutesRemoved(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer s.Close()

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	h := newHandler(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(h, calendar.NewBook(t.TempDir())).Routes(reg, IndexViewData{}, testFS(t), nil)

	retiredRoutes := []struct {
		method string
		path   string
	}{
		{"GET", "/api/ideate"},
		{"POST", "/api/ideate"},
		{"DELETE", "/api/ideate"},
	}
	for _, rt := range retiredRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := httptest.NewRequest(rt.method, rt.path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s returned %d, want 404 or 405 (route should be retired; Allow=%q)",
					rt.method, rt.path, w.Code, w.Header().Get("Allow"))
			}
		})
	}
}

// TestRefineRoutesRemoved is the guard against accidental reintroduction of
// the retired refinement subsystem's HTTP endpoints. Any of the five routes
// returning anything other than 404 means a handler has been wired back in.
//
// See specs/local/refinement-into-plan/retire-refine-subsystem.md for the
// rationale — task-mode planning (Send to Plan) replaces these routes.
func TestRefineRoutesRemoved(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer s.Close()

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	h := newHandler(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(h, calendar.NewBook(t.TempDir())).Routes(reg, IndexViewData{}, testFS(t), nil)

	dummyID := uuid.New().String()
	retiredRoutes := []struct {
		method string
		path   string
	}{
		{"POST", "/api/tasks/" + dummyID + "/refine"},
		{"DELETE", "/api/tasks/" + dummyID + "/refine"},
		{"GET", "/api/tasks/" + dummyID + "/refine/logs"},
		{"POST", "/api/tasks/" + dummyID + "/refine/apply"},
		{"POST", "/api/tasks/" + dummyID + "/refine/dismiss"},
	}
	for _, rt := range retiredRoutes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := httptest.NewRequest(rt.method, rt.path, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			// Accept 404 (no handler) or 405 (method not allowed because another
			// method remains registered on the same path). Both prove the retired
			// method+path has no wired handler. Only a 2xx/3xx/4xx<405 would mean
			// a handler regressed.
			if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s returned %d, want 404 or 405 (route should be retired; Allow=%q)",
					rt.method, rt.path, w.Code, w.Header().Get("Allow"))
			}
		})
	}
}
