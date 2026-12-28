// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package apicontract

import (
	"testing"
)

// TestRoutes_NoDuplicateNames verifies that every Route.Name is unique.
func TestRoutes_NoDuplicateNames(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Routes {
		if seen[r.Name] {
			t.Errorf("duplicate Route.Name %q", r.Name)
		}
		seen[r.Name] = true
	}
}

// TestRoutes_NoEmptyFields verifies that required fields are non-empty.
func TestRoutes_NoEmptyFields(t *testing.T) {
	for _, r := range Routes {
		if r.Method == "" {
			t.Errorf("route %q has empty Method", r.Name)
		}
		if r.Pattern == "" {
			t.Errorf("route %q has empty Pattern", r.Name)
		}
		if r.Name == "" {
			t.Errorf("route with pattern %q has empty Name", r.Pattern)
		}
		if r.Description == "" {
			t.Errorf("route %q has empty Description", r.Name)
		}
		if len(r.Tags) == 0 {
			t.Errorf("route %q has no Tags", r.Name)
		}
	}
}

// TestRoute_FullPattern verifies that FullPattern concatenates Method and Pattern
// with a space separator, matching the Go 1.22+ ServeMux pattern syntax.
func TestRoute_FullPattern(t *testing.T) {
	r := Route{Method: "GET", Pattern: "/api/tasks"}
	got := r.FullPattern()
	want := "GET /api/tasks"
	if got != want {
		t.Errorf("FullPattern() = %q, want %q", got, want)
	}
}
