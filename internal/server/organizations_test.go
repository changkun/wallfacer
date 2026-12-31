// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/signin"
)

// found has ada make an organization and bob join it by a link.
func (w *world) found(t *testing.T) (ada, bob *browser, org string) {
	t.Helper()
	ada, bob = w.arrive(t, "ada"), w.arrive(t, "bob")
	org = read[OrganizationPlace](ada.ask("POST", "/api/o", NamePatch{Name: "The Team"})).Slug
	bob.ask("POST", ada.invite(org), nil).ok()
	return ada, bob, org
}

// invite returns the address that answers for the link of a new invitation.
func (b *browser) invite(org string) string {
	b.t.Helper()
	link := read[Invitation](b.ask("POST", "/api/o/"+org+"/invitations", nil)).Link
	secret, ok := strings.CutPrefix(link, b.base+"/invite/")
	if !ok {
		b.t.Fatalf("the link is %s", link)
	}
	return "/api/invitations/" + secret
}

// serverOn returns a server that keeps everything in store.
func serverOn(t *testing.T, store tables.Store, services []signin.Service, address string) (*Server, error) {
	dir := directory.New(store)
	return New(t.Context(), dir, boards.New(store, dir), services, address)
}

func TestRoutes_NeedASignIn(t *testing.T) {
	w := newWorld(t)
	b := w.browser(t)
	open := map[string]bool{
		"GET /api/signin": true, "GET /signin/{service}": true, "GET /signin/{service}/callback": true, "POST /api/signout": true,
		"POST /api/edge/join": true, "POST /api/edge/token": true,
	}
	for _, route := range apicontract.On(apicontract.Server) {
		pattern := route.FullPattern()
		if open[pattern] {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		if got := b.ask(method, fill(path, "team"), nil); got.status != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", pattern, got.status, got.body)
		}
	}
}

// Without its database a server knows nobody, and says so. It must not tell a
// person that they are signed out, or that something of theirs is gone.
func TestRoutes_WithoutTheDatabase(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s, err := serverOn(t, pgtables.New(pool), nil, "http://localhost:8080")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Mount(mux)
	for _, route := range apicontract.On(apicontract.Server) {
		pattern := route.FullPattern()
		if strings.Contains(pattern, "signin") {
			continue // these begin at a service
		}
		method, path, _ := strings.Cut(pattern, " ")
		body := `{"name": "laptop"}`
		if strings.HasSuffix(path, "/token") {
			body = `{"secret": "x"}`
		}
		req := httptest.NewRequest(method, "http://localhost:8080"+fill(path, "team"), strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "wallfacer_session", Value: "x"})
		req.Header.Set("Authorization", "Bearer x")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		answer{t: t, what: pattern, status: w.Code, body: w.Body.Bytes()}.refused(http.StatusInternalServerError, "internal")
		// Anybody can send these requests, and the reason names the database.
		if text := w.Body.String(); strings.Contains(text, "127.0.0.1") || strings.Contains(text, "nobody") {
			t.Errorf("%s: the answer tells what is behind the server: %s", pattern, text)
		}
	}
}

func TestRoutes_RefuseABodyThatIsNone(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	for _, call := range []string{
		"PATCH /api/me/profile", "PUT /api/me/organization", "POST /api/me/identities", "POST /api/connect/x", "POST /api/o",
		"PATCH /api/o/{org}", "PATCH /api/o/{org}/members/{person}", "PUT /api/o/{org}/shipping", "PUT /api/o/{org}/rules", "POST /api/edge/join", "POST /api/edge/token",
	} {
		method, path, _ := strings.Cut(call, " ")
		ada.ask(method, fill(path, org), "no object").refused(http.StatusBadRequest, "invalid_body")
	}
}

func fill(path, org string) string {
	return strings.NewReplacer("{org}", org, "{person}", "x", "{id}", "x", "{secret}", "x", "{code}", "x", "{board}", "x", "{task}", "x").Replace(path)
}

// Somebody outside gets the same answer as for an organization that is not
// there. The table of routes is what is tested, so that a new one is as well.
func TestRoutes_AnswerNobodyOutside(t *testing.T) {
	w := newWorld(t)
	_, _, org := w.found(t)
	eve := w.arrive(t, "eve")
	tested := 0
	for _, route := range apicontract.On(apicontract.Server) {
		pattern := route.FullPattern()
		method, path, _ := strings.Cut(pattern, " ")
		if !strings.Contains(path, "{org}") {
			continue
		}
		tested++
		var body any
		switch {
		case strings.Contains(path, "/boards"):
			body = struct{}{}
		case strings.HasSuffix(path, "/rules"):
			body = RulesChange{}
		case method == "PUT":
			body = shipchoice.OfOrganization{}
		case method == "PATCH" && strings.Contains(path, "{person}"):
			body = RolePatch{Role: "owner"}
		case method == "PATCH":
			body = NamePatch{Name: "x"}
		}
		there, nowhere := eve.ask(method, fill(path, org), body), eve.ask(method, fill(path, "nowhere"), body)
		there.refused(http.StatusNotFound, "not_found")
		if string(there.body) != string(nowhere.body) {
			t.Errorf("%s: %s, but %s where nothing is", pattern, there.body, nowhere.body)
		}
	}
	if tested < 7 {
		t.Errorf("tested %d routes", tested)
	}
}

func TestRoutes_RefuseOtherWebsites(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	const evil = "https://evil.example.com"
	ada.askFrom(evil, "POST", "/api/signout", nil).refused(http.StatusForbidden, "foreign_origin")
	ada.askFrom(evil, "POST", "/api/o/"+org+"/invitations", nil).refused(http.StatusForbidden, "foreign_origin")
	ada.askFrom(evil, "DELETE", "/api/me/sessions", nil).refused(http.StatusForbidden, "foreign_origin")
	if me := ada.me(); me.Name != "ada" {
		t.Errorf("got %+v", me)
	}
}

// A proxy can pass requests on under a name of its own, so the pages are known by
// the address that the server was given. However that is written, a browser names
// the origin of a page in small letters and without the usual port.
func TestRoutes_KnowTheirOwnPages(t *testing.T) {
	for address, want := range map[string]int{
		"https://wallfacer.example.com":     http.StatusNoContent,
		"https://Wallfacer.Example.com:443": http.StatusNoContent,
		"https://other.example.com":         http.StatusForbidden,
	} {
		s, err := serverOn(t, tables.NewMemory(), nil, address)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		s.Mount(mux)
		req := httptest.NewRequest("POST", "http://10.0.0.7:8080/api/signout", nil)
		req.Header.Set("Origin", "https://wallfacer.example.com")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("a page of https://wallfacer.example.com at %s: %d, want %d", address, w.Code, want)
		}
	}
}

func TestOrganizations_SwitchWithoutASignIn(t *testing.T) {
	w := newWorld(t)
	_, bob, org := w.found(t)
	if me := bob.me(); me.Open != org || len(me.Organizations) != 2 {
		t.Fatalf("got %+v", me)
	}
	w.company.Down(true) // nobody is asked again
	bob.ask("PUT", "/api/me/organization", OrganizationChoice{Organization: "bob"}).ok()
	if me := bob.me(); me.Open != "bob" {
		t.Errorf("got %+v", me)
	}
	bob.ask("PUT", "/api/me/organization", OrganizationChoice{Organization: "ada"}).refused(http.StatusNotFound, "not_found")
}

func TestOrganizations_ARemovedMemberIsOutAtTheNextRequest(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	members := read[[]OrganizationMember](bob.ask("GET", "/api/o/"+org+"/members", nil))
	if len(members) != 2 || members[0].Name != "ada" || members[0].Role != "owner" || members[1].Role != "member" {
		t.Fatalf("got %+v", members)
	}
	bob.ask("DELETE", "/api/o/"+org+"/members/"+members[0].ID, nil).refused(http.StatusForbidden, "owner_required")
	ada.ask("DELETE", "/api/o/"+org+"/members/"+members[1].ID, nil).ok()
	bob.ask("GET", "/api/o/"+org+"/members", nil).refused(http.StatusNotFound, "not_found")
	if me := bob.me(); me.Open != "bob" || len(me.Organizations) != 1 {
		t.Errorf("bob is still at %+v", me)
	}
}

func TestOrganizations_KeepAnOwner(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	adaID, bobID := ada.me().ID, bob.me().ID
	member := func(id string) string { return "/api/o/" + org + "/members/" + id }
	ada.ask("DELETE", member(adaID), nil).refused(http.StatusConflict, "last_owner")
	ada.ask("PATCH", member(adaID), RolePatch{Role: "member"}).refused(http.StatusConflict, "last_owner")
	ada.ask("PATCH", member(bobID), RolePatch{Role: "king"}).refused(http.StatusBadRequest, "role_unknown")
	ada.ask("PATCH", member(bobID), RolePatch{Role: "owner"}).ok()
	ada.ask("DELETE", member(adaID), nil).ok()
	bob.ask("PATCH", "/api/o/"+org, NamePatch{Name: "Bob's"}).ok()
	if me := bob.me(); me.Open != org || me.Organizations[1].Name != "Bob's" {
		t.Errorf("got %+v", me)
	}
}

// One account cannot fill the database. Whoever is at a limit hears what makes room, and
// others can still go on.
func TestOrganizations_HaveLimits(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	for range 48 { // beside the one that everybody has, and the team
		ada.ask("POST", "/api/o", NamePatch{Name: "Another"}).ok()
	}
	ada.ask("POST", "/api/o", NamePatch{Name: "One more"}).refused(http.StatusConflict, "too_many_organizations")
	bob.ask("POST", "/api/o", NamePatch{Name: "Bob's"}).ok()
	bobID := bob.me().ID
	ada.ask("PATCH", "/api/o/"+org+"/members/"+bobID, RolePatch{Role: "owner"}).ok()
	ada.ask("DELETE", "/api/o/"+org+"/members/"+ada.me().ID, nil).ok()
	ada.ask("POST", "/api/o", NamePatch{Name: "One more"}).ok()

	invitations := "/api/o/" + org + "/invitations"
	for range 200 {
		bob.ask("POST", invitations, nil).ok()
	}
	bob.ask("POST", invitations, nil).refused(http.StatusConflict, "too_many_invitations")
	ada.invite("one-more")
	open := read[[]Invitation](bob.ask("GET", invitations, nil))
	bob.ask("DELETE", invitations+"/"+open[0].ID, nil).ok()
	bob.ask("POST", invitations, nil).ok()
}

func TestNames(t *testing.T) {
	w := newWorld(t)
	ada := w.arrive(t, "ada")
	ada.ask("PATCH", "/api/me/profile", NamePatch{Name: " Ada  Lovelace "}).ok()
	if me := ada.me(); me.Name != "Ada Lovelace" {
		t.Errorf("got %+v", me)
	}
	ada.ask("PATCH", "/api/me/profile", NamePatch{}).refused(http.StatusBadRequest, "name_invalid")
	ada.ask("POST", "/api/o", NamePatch{Name: strings.Repeat("x", 81)}).refused(http.StatusBadRequest, "name_invalid")
	ada.ask("PATCH", "/api/me/profile", map[string]string{"title": "x"}).refused(http.StatusBadRequest, "invalid_body")
	ada.ask("PATCH", "/api/me/profile", NamePatch{Name: strings.Repeat("x", 100_000)}).refused(http.StatusRequestEntityTooLarge, "body_too_large")
}

func TestInvitations(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	link := ada.invite(org)

	eve := w.arrive(t, "eve")
	if i := read[Invitation](eve.ask("GET", link, nil)); i.Organization != "The Team" || i.By != "ada" || i.Link != "" {
		t.Errorf("got %+v", i)
	}
	open := read[[]Invitation](ada.ask("GET", "/api/o/"+org+"/invitations", nil))
	if len(open) != 1 || open[0].Link != "" {
		t.Errorf("open: %+v", open)
	}
	if o := read[OrganizationChoice](eve.ask("POST", link, nil)); o.Organization != org || eve.me().Open != org {
		t.Errorf("eve joined %+v and is at %+v", o, eve.me())
	}
	w.arrive(t, "mallory").ask("POST", link, nil).refused(http.StatusNotFound, "invitation_over")

	withdrawn := ada.invite(org)
	id := read[[]Invitation](ada.ask("GET", "/api/o/"+org+"/invitations", nil))[0].ID
	eve.ask("DELETE", "/api/o/"+org+"/invitations/"+id, nil).refused(http.StatusForbidden, "owner_required")
	ada.ask("DELETE", "/api/o/"+org+"/invitations/"+id, nil).ok()
	eve.ask("GET", withdrawn, nil).refused(http.StatusNotFound, "invitation_over")
}
