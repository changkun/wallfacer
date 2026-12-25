// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"net/url"
	"testing"

	"latere.ai/x/wallfacer/internal/joining"
)

// An edge is a program and no browser: it has no cookies and names no page that
// it comes from.
type edge struct {
	t     *testing.T
	base  string
	token string
}

func (e *edge) ask(method, path string, body any) answer {
	e.t.Helper()
	req := request(e.t, method, e.base+path, body)
	if e.token != "" {
		req.Header.Set("Authorization", "Bearer "+e.token)
	}
	return send(e.t, http.DefaultClient, req)
}

// join connects a computer for the person in b.
func (w *world) join(t *testing.T, b *browser, org string) *edge {
	t.Helper()
	e := &edge{t: t, base: w.url}
	j := read[joining.Offer](e.ask("POST", "/api/edge/join", joining.Request{Name: "laptop"}))
	b.ask("POST", "/api/connect/"+j.Code, OrganizationChoice{Organization: org}).ok()
	e.token = read[joining.Grant](e.ask("POST", "/api/edge/token", joining.Claim{Secret: j.Secret})).Token
	return e
}

func TestEdges_Join(t *testing.T) {
	w := newWorld(t)
	_, bob, org := w.found(t)
	e := &edge{t: t, base: w.url}
	j := read[joining.Offer](e.ask("POST", "/api/edge/join", joining.Request{Name: "laptop"}))
	page, err := url.Parse(j.Address)
	if err != nil || page.Path != "/connect" || page.Query().Get("code") != j.Code || j.Seconds != 600 {
		t.Fatalf("got %+v", j)
	}
	fetch := func() answer { return e.ask("POST", "/api/edge/token", joining.Claim{Secret: j.Secret}) }
	if got := read[joining.Grant](fetch()); got != (joining.Grant{}) {
		t.Fatalf("the computer joined without a person: %+v", got)
	}

	if c := read[WaitingComputer](bob.ask("GET", "/api/connect/"+j.Code, nil)); c.Name != "laptop" {
		t.Errorf("got %+v", c)
	}
	bob.ask("POST", "/api/connect/"+j.Code, OrganizationChoice{Organization: org}).ok()
	bob.ask("GET", "/api/connect/"+j.Code, nil).refused(http.StatusNotFound, "join_code_over")
	grant := read[joining.Grant](fetch())
	e.token = grant.Token
	fetch().refused(http.StatusGone, "join_over")

	list := read[[]Computer](bob.ask("GET", "/api/me/computers", nil))
	if len(list) != 1 || list[0].Name != "laptop" || list[0].Organization != "The Team" {
		t.Fatalf("got %+v", list)
	}
	want := joining.Account{ID: list[0].ID, Computer: "laptop", PersonID: bob.me().ID, Person: "bob", Organization: "The Team"}
	if got := read[joining.Account](e.ask("GET", "/api/edge", nil)); got != want || grant.Account != want {
		t.Errorf("got %+v, and %+v with the token; want %+v", got, grant.Account, want)
	}
}

func TestEdges_AreGone(t *testing.T) {
	gone := func(e *edge) {
		e.t.Helper()
		e.ask("GET", "/api/edge", nil).refused(http.StatusUnauthorized, "edge_token_invalid")
	}
	w := newWorld(t)
	ada, bob, org := w.found(t)

	signedOut := w.join(t, bob, org)
	signedOut.ask("DELETE", "/api/edge", nil).ok()
	gone(signedOut)

	removed := w.join(t, bob, org)
	id := read[[]Computer](bob.ask("GET", "/api/me/computers", nil))[0].ID
	ada.ask("DELETE", "/api/me/computers/"+id, nil).refused(http.StatusNotFound, "not_found")
	bob.ask("DELETE", "/api/me/computers/"+id, nil).ok()
	gone(removed)

	outside := w.join(t, bob, org)
	ada.ask("DELETE", "/api/o/"+org+"/members/"+bob.me().ID, nil).ok()
	gone(outside)
	gone(&edge{t: t, base: w.url})
	gone(&edge{t: t, base: w.url, token: "guessed"})
}

// The token of a computer opens nothing that a person decides.
func TestEdges_AreNoPerson(t *testing.T) {
	w := newWorld(t)
	_, bob, org := w.found(t)
	w.join(t, bob, org).ask("GET", "/api/me", nil).refused(http.StatusUnauthorized, "sign_in_required")
}
