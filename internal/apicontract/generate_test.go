// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package apicontract

import (
	"strings"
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

// The address of a route tells a client whom to ask, so no address is on both programs.
func TestRoutes_NoAddressTwice(t *testing.T) {
	seen := map[string]Place{}
	for _, r := range Routes {
		if on, twice := seen[r.FullPattern()]; twice {
			t.Errorf("%s is on the %s and on the %s", r.FullPattern(), on, r.On)
		}
		seen[r.FullPattern()] = r.On
	}
	if len(On(Computer)) == 0 || len(On(Server)) == 0 || len(On(Computer))+len(On(Server)) != len(Routes) {
		t.Errorf("%d routes are on the computer and %d on the server, of %d", len(On(Computer)), len(On(Server)), len(Routes))
	}
}

// Whoever reads the list can tell what is not for a client.
func TestRoutes_OfComputersAreMarked(t *testing.T) {
	for _, r := range Routes {
		if ofComputer := strings.HasPrefix(r.Pattern, "/api/edge"); ofComputer == r.ForClients() {
			t.Errorf("%s has the tags %v", r.FullPattern(), r.Tags)
		}
		if r.On == Server && (r.KeyInURL || r.Open) {
			t.Errorf("%s speaks of the key of a computer, but is on the server", r.FullPattern())
		}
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
