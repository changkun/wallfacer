// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"strings"
	"testing"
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

func TestRoutes_NeedASignIn(t *testing.T) {
	w := newWorld(t)
	b := w.browser(t)
	open := map[string]bool{
		"GET /api/signin": true, "GET /signin/{service}": true, "GET /signin/{service}/callback": true, "POST /api/signout": true,
		"POST /api/edge/join": true, "POST /api/edge/token": true,
	}
	for pattern := range new(Server).routes() {
		if open[pattern] {
			continue
		}
		method, path, _ := strings.Cut(pattern, " ")
		if got := b.ask(method, fill(path, "team"), nil); got.status != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", pattern, got.status, got.body)
		}
	}
}

func fill(path, org string) string {
	return strings.NewReplacer("{org}", org, "{person}", "x", "{id}", "x", "{secret}", "x", "{code}", "x").Replace(path)
}

// Somebody outside gets the same answer as for an organization that is not
// there. The table of routes is what is tested, so that a new one is as well.
func TestRoutes_AnswerNobodyOutside(t *testing.T) {
	w := newWorld(t)
	_, _, org := w.found(t)
	eve := w.arrive(t, "eve")
	tested := 0
	for pattern := range new(Server).routes() {
		method, path, _ := strings.Cut(pattern, " ")
		if !strings.Contains(path, "{org}") {
			continue
		}
		tested++
		var body any
		if method == "PATCH" {
			body = NamePatch{Name: "x"}
			if strings.Contains(path, "{person}") {
				body = RolePatch{Role: "owner"}
			}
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

func TestNames(t *testing.T) {
	w := newWorld(t)
	ada := w.arrive(t, "ada")
	ada.ask("PATCH", "/api/me", NamePatch{Name: " Ada  Lovelace "}).ok()
	if me := ada.me(); me.Name != "Ada Lovelace" {
		t.Errorf("got %+v", me)
	}
	ada.ask("PATCH", "/api/me", NamePatch{}).refused(http.StatusBadRequest, "name_invalid")
	ada.ask("POST", "/api/o", NamePatch{Name: strings.Repeat("x", 81)}).refused(http.StatusBadRequest, "name_invalid")
	ada.ask("PATCH", "/api/me", map[string]string{"title": "x"}).refused(http.StatusBadRequest, "invalid_body")
	ada.ask("PATCH", "/api/me", NamePatch{Name: strings.Repeat("x", 100_000)}).refused(http.StatusRequestEntityTooLarge, "body_too_large")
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
