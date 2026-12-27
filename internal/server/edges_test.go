// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/signin"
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
	ada, bob, org := w.found(t)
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
	want := joining.Account{ID: list[0].ID, Computer: "laptop", PersonID: bob.me().ID, Person: "bob", Organization: "The Team", OrganizationID: grant.OrganizationID}
	if got := read[joining.Account](e.ask("GET", "/api/edge", nil)); got != want || grant.Account != want {
		t.Errorf("got %+v, and %+v with the token; want %+v", got, grant.Account, want)
	}

	// The computer knows its organization again under another name.
	ada.ask("PATCH", "/api/o/"+org, NamePatch{Name: "Another Name"}).ok()
	want.Organization = "Another Name"
	if got := read[joining.Account](e.ask("GET", "/api/edge", nil)); got != want || got.OrganizationID == "" {
		t.Errorf("after a new name: %+v, want %+v", got, want)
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

// Whoever hits upon the code of somebody else gets their computer, so nobody can
// go through many. Nobody else is held up by it, and it passes.
func TestEdges_CodesCannotBeGuessed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := directory.New(tables.NewMemory())
		s, err := New(t.Context(), dir, nil, "http://localhost:8080")
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		s.Mount(mux)
		arrive := func(name string) string {
			secret, err := dir.SignIn(t.Context(), "company", signin.Identity{Issuer: "https://login.example.com", Subject: name, Name: name})
			if err != nil {
				t.Fatal(err)
			}
			return secret
		}
		enter := func(session, method, code string) answer {
			req := httptest.NewRequest(method, "http://localhost:8080/api/connect/"+code, strings.NewReader(`{"organization": "bob"}`))
			req.AddCookie(&http.Cookie{Name: "wallfacer_session", Value: session})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			return answer{t: t, what: method + " " + code, status: w.Code, body: w.Body.Bytes()}
		}
		wait := func() string {
			code, _, err := dir.AskToJoin(t.Context(), "laptop")
			if err != nil {
				t.Fatal(err)
			}
			return code
		}
		ada, bob := arrive("ada"), arrive("bob")

		code := wait()
		for range 2 * mostWrongCodes {
			enter(ada, "GET", code).ok() // a code that works is no guess
		}
		for i := range mostWrongCodes {
			if i == mostWrongCodes/2 {
				time.Sleep(directory.JoinLife / 2)
				code = wait()
				enter(ada, "GET", code).ok() // it takes back none of the wrong ones
			}
			enter(ada, []string{"GET", "POST"}[i%2], "BBBB-BBBB").refused(http.StatusNotFound, "join_code_over")
		}
		for _, method := range []string{"GET", "POST"} {
			enter(ada, method, code).refused(http.StatusTooManyRequests, "too_many_codes")
		}
		enter(bob, "POST", code).ok()

		time.Sleep(directory.JoinLife / 2) // half of them are over
		enter(ada, "GET", wait()).ok()
	})
}
