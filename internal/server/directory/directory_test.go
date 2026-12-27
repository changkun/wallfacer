// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// each runs a test against both stores: they are one directory to a caller.
func each(t *testing.T, test func(t *testing.T, d *directory.Directory)) {
	t.Run("memory", func(t *testing.T) { test(t, directory.New(tables.NewMemory())) })
	t.Run("postgres", func(t *testing.T) {
		address := postgrestest.URL(t)
		db, err := postgres.New(t.Context(), postgrestest.Pooled(t, address), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		test(t, directory.New(pgtables.New(db.Pool())))
	})
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func at(service, subject string) signin.Identity {
	return signin.Identity{Issuer: "https://" + service + ".example.com", Subject: subject, Name: subject, Email: subject + "@example.com"}
}

// arrive signs somebody in with a service of their own name, and returns them.
func arrive(t *testing.T, d *directory.Directory, name string) directory.Person {
	t.Helper()
	secret := must[string](t)(d.SignIn(t.Context(), "company", at("company", name)))
	return must[directory.Person](t)(d.Session(t.Context(), secret))
}

// team is an organization that ada owns and bob is a member of.
func team(t *testing.T, d *directory.Directory) (ada, bob directory.Person, slug string) {
	t.Helper()
	ada, bob = arrive(t, d, "ada"), arrive(t, d, "bob")
	slug = must[directory.Organization](t)(d.CreateOrganization(t.Context(), ada.ID, "The Team")).Slug
	_, link, err := d.Invite(t.Context(), ada.ID, slug)
	ok(t, err)
	_, err = d.Accept(t.Context(), bob.ID, link)
	ok(t, err)
	return ada, bob, slug
}

func TestSignIn_TheFirstTime(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada := arrive(t, d, "ada")
		if ada.Name != "ada" || ada.Email != "ada@example.com" {
			t.Errorf("got %+v", ada)
		}
		mine := must[[]directory.Place](t)(d.Organizations(t.Context(), ada.ID))
		if len(mine) != 1 || mine[0].Role != directory.Owner || mine[0].Name != "ada" || mine[0].ID != ada.Org {
			t.Errorf("got %+v, want an organization of their own", mine)
		}
	})
}

func TestSignIn_AgainIsTheSamePerson(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada := arrive(t, d, "ada")
		ok(t, d.Rename(t.Context(), ada.ID, "Ada Lovelace"))
		changed := at("company", "ada")
		changed.Name, changed.Email = "A.", "new@example.com"
		secret := must[string](t)(d.SignIn(t.Context(), "company", changed))
		again := must[directory.Person](t)(d.Session(t.Context(), secret))
		if again.ID != ada.ID || again.Name != "Ada Lovelace" || again.Email != "new@example.com" {
			t.Errorf("got %+v, want the same person under the name they chose", again)
		}
	})
}

// A service that takes any address of mail would otherwise open the account of
// whoever has it.
func TestSignIn_OneAddressAtTwoServicesIsTwoPeople(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		first := arrive(t, d, "ada")
		secret := must[string](t)(d.SignIn(t.Context(), "other", at("other", "ada")))
		second := must[directory.Person](t)(d.Session(t.Context(), secret))
		if first.Email != second.Email || first.ID == second.ID {
			t.Errorf("got %+v and %+v, want two people with one address", first, second)
		}
	})
}

// Two tabs that sign in for the first time at one moment are one person.
func TestSignIn_AtTheSameTime(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		var wg sync.WaitGroup
		people := make([]string, 4)
		for i := range people {
			wg.Go(func() {
				secret, err := d.SignIn(t.Context(), "company", at("company", "ada"))
				if err != nil {
					t.Error(err)
					return
				}
				p, err := d.Session(t.Context(), secret)
				if err != nil {
					t.Error(err)
				}
				people[i] = p.ID
			})
		}
		wg.Wait()
		if len(slices.Compact(people)) != 1 {
			t.Errorf("got the people %v, want one", people)
		}
	})
}

func TestSignIn_WithoutAName(t *testing.T) {
	d := directory.New(tables.NewMemory())
	for _, test := range []struct {
		who  signin.Identity
		want string
	}{
		{signin.Identity{Subject: "1", Email: "grace@example.com"}, "grace"},
		{signin.Identity{Subject: "2"}, "Unnamed"},
		{signin.Identity{Subject: "3", Name: " Ada\n\tL. "}, "Ada L."},
		{signin.Identity{Subject: "4", Name: strings.Repeat("x", 500)}, "Unnamed"},
	} {
		secret := must[string](t)(d.SignIn(t.Context(), "company", test.who))
		if p := must[directory.Person](t)(d.Session(t.Context(), secret)); p.Name != test.want {
			t.Errorf("%+v is called %q, want %q", test.who, p.Name, test.want)
		}
	}
}

func TestSession_EndsWithSignOut(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		here := must[string](t)(d.SignIn(t.Context(), "company", at("company", "ada")))
		there := must[string](t)(d.SignIn(t.Context(), "company", at("company", "ada")))
		ok(t, d.SignOut(t.Context(), here))
		_, err := d.Session(t.Context(), here)
		is(t, err, directory.ErrNotFound)
		ada := must[directory.Person](t)(d.Session(t.Context(), there))
		ok(t, d.SignOutEverywhere(t.Context(), ada.ID))
		_, err = d.Session(t.Context(), there)
		is(t, err, directory.ErrNotFound)
	})
}

func TestSession_EndsWhenItIsNotUsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := directory.New(tables.NewMemory())
		secret := must[string](t)(d.SignIn(t.Context(), "company", at("company", "ada")))
		// Somebody who comes every week stays.
		for range 10 {
			time.Sleep(7 * 24 * time.Hour)
			must[directory.Person](t)(d.Session(t.Context(), secret))
		}
		time.Sleep(directory.SessionLife + time.Second)
		_, err := d.Session(t.Context(), secret)
		is(t, err, directory.ErrNotFound)
	})
}

func TestIdentities(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob := arrive(t, d, "ada"), arrive(t, d, "bob")
		only := must[[]directory.Identity](t)(d.Identities(t.Context(), ada.ID))
		is(t, d.RemoveIdentity(t.Context(), ada.ID, only[0].ID), directory.ErrLastIdentity)

		ok(t, d.AddIdentity(t.Context(), ada.ID, "other", at("other", "ada-l")))
		ok(t, d.AddIdentity(t.Context(), ada.ID, "other", at("other", "ada-l"))) // twice is once
		is(t, d.AddIdentity(t.Context(), bob.ID, "other", at("other", "ada-l")), directory.ErrIdentityTaken)
		is(t, d.RemoveIdentity(t.Context(), bob.ID, only[0].ID), directory.ErrNotFound)

		secret := must[string](t)(d.SignIn(t.Context(), "other", at("other", "ada-l")))
		if p := must[directory.Person](t)(d.Session(t.Context(), secret)); p.ID != ada.ID {
			t.Errorf("the other service signs in %+v, want ada", p)
		}
		ok(t, d.RemoveIdentity(t.Context(), ada.ID, only[0].ID))
		if left := must[[]directory.Identity](t)(d.Identities(t.Context(), ada.ID)); len(left) != 1 || left[0].Service != "other" {
			t.Errorf("left %+v", left)
		}
	})
}

func TestOrganizations_NobodyOutsideLearnsOfThem(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		_, _, slug := team(t, d)
		eve := arrive(t, d, "eve")
		ctx := t.Context()
		for what, err := range map[string]error{
			"enter":  second(d.Enter(ctx, eve.ID, slug)),
			"list":   second(d.Members(ctx, eve.ID, slug)),
			"rename": d.RenameOrganization(ctx, eve.ID, slug, "x"),
			"open":   d.Open(ctx, eve.ID, slug),
			"links":  second(d.Invitations(ctx, eve.ID, slug)),
			"remove": d.RemoveMember(ctx, eve.ID, slug, eve.ID),
		} {
			if !errors.Is(err, directory.ErrNotFound) {
				t.Errorf("%s: err = %v, want ErrNotFound, as for one that is not there", what, err)
			}
		}
	})
}

func second[T any](_ T, err error) error { return err }

func TestOrganizations_AMemberManagesNothing(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ctx := t.Context()
		if place := must[directory.Place](t)(d.Enter(ctx, bob.ID, slug)); place.Role != directory.Plain {
			t.Fatalf("bob is %+v", place)
		}
		_, _, invited := d.Invite(ctx, bob.ID, slug)
		for what, err := range map[string]error{
			"rename":       d.RenameOrganization(ctx, bob.ID, slug, "x"),
			"invite":       invited,
			"links":        second(d.Invitations(ctx, bob.ID, slug)),
			"remove ada":   d.RemoveMember(ctx, bob.ID, slug, ada.ID),
			"become owner": d.SetRole(ctx, bob.ID, slug, bob.ID, directory.Owner),
		} {
			if !errors.Is(err, directory.ErrNotOwner) {
				t.Errorf("%s: err = %v, want ErrNotOwner", what, err)
			}
		}
	})
}

func TestOrganizations_ARemovedMemberIsOutAtOnce(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ctx := t.Context()
		token := join(t, d, bob.ID, slug)
		must[directory.Edge](t)(d.Edge(ctx, token))

		ok(t, d.RemoveMember(ctx, ada.ID, slug, bob.ID))
		is(t, second(d.Enter(ctx, bob.ID, slug)), directory.ErrNotFound)
		is(t, second(d.Edge(ctx, token)), directory.ErrNotFound)
		if left := must[[]directory.Place](t)(d.Organizations(ctx, bob.ID)); len(left) != 1 || left[0].Slug != "bob" {
			t.Errorf("bob is left with %+v", left)
		}
	})
}

func TestOrganizations_ARemovedMemberKeepsTheirOwnComputers(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ctx := t.Context()
		own := join(t, d, bob.ID, "bob")
		code, waiting, err := d.AskToJoin(ctx, "desktop")
		ok(t, err)
		ok(t, d.Confirm(ctx, bob.ID, "bob", code))
		ok(t, d.RemoveMember(ctx, ada.ID, slug, bob.ID))
		must[directory.Edge](t)(d.Edge(ctx, own))
		must[string](t)(fetch(ctx, d, waiting))
	})
}

func TestOrganizations_Members(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		for _, asks := range []string{ada.ID, bob.ID} {
			got := must[[]directory.Member](t)(d.Members(t.Context(), asks, slug))
			if len(got) != 2 || got[0].ID != ada.ID || got[0].Role != directory.Owner || got[1].ID != bob.ID || got[1].Role != directory.Plain {
				t.Errorf("got %+v, want ada, who owns it, and bob", got)
			}
			if got[0].Since.IsZero() || got[1].Since.Before(got[0].Since) {
				t.Errorf("ada came %v and bob %v", got[0].Since, got[1].Since)
			}
		}
	})
}

func TestPeople_ByTheirIDs(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ok(t, d.RemoveMember(t.Context(), ada.ID, slug, bob.ID))
		got := must[map[string]directory.Person](t)(d.People(t.Context(), []string{ada.ID, "a stranger", bob.ID}))
		if len(got) != 2 || got[ada.ID].Name != ada.Name || got[bob.ID].Name != bob.Name {
			t.Errorf("got %+v, want ada and bob, who has left", got)
		}
	})
}

func TestNames_AreTidyOrRefused(t *testing.T) {
	d := directory.New(tables.NewMemory())
	ada, _, slug := team(t, d)
	ctx := t.Context()
	for _, name := range []string{"", "  ", strings.Repeat("a", 101)} {
		is(t, d.Rename(ctx, ada.ID, name), directory.ErrName)
		is(t, d.RenameOrganization(ctx, ada.ID, slug, name), directory.ErrName)
		is(t, second(d.CreateOrganization(ctx, ada.ID, name)), directory.ErrName)
		_, _, err := d.AskToJoin(ctx, name)
		is(t, err, directory.ErrName)
	}
	is(t, second(d.Waiting(ctx, "no code")), directory.ErrNotFound)
}

// A removed owner could come back by a link that they made before.
func TestOrganizations_TheLinksOfARemovedOwnerEnd(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ctx := t.Context()
		ok(t, d.SetRole(ctx, ada.ID, slug, bob.ID, directory.Owner))
		_, link, err := d.Invite(ctx, bob.ID, slug)
		ok(t, err)
		_, kept, err := d.Invite(ctx, ada.ID, slug)
		ok(t, err)
		ok(t, d.RemoveMember(ctx, ada.ID, slug, bob.ID))
		is(t, second(d.Accept(ctx, bob.ID, link)), directory.ErrNotFound)
		must[directory.Invitation](t)(d.Invitation(ctx, kept))
	})
}

func TestOrganizations_KeepAnOwner(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		ctx := t.Context()
		is(t, d.RemoveMember(ctx, ada.ID, slug, ada.ID), directory.ErrLastOwner)
		is(t, d.SetRole(ctx, ada.ID, slug, ada.ID, directory.Plain), directory.ErrLastOwner)
		ok(t, d.SetRole(ctx, ada.ID, slug, bob.ID, directory.Owner))
		ok(t, d.RemoveMember(ctx, ada.ID, slug, ada.ID))
		is(t, d.RemoveMember(ctx, bob.ID, slug, bob.ID), directory.ErrLastOwner)
	})
}

// Two owners who leave at one moment must not leave the organization behind. It
// takes several rounds until both are in the middle of it at once.
func TestOrganizations_TwoOwnersLeaveAtTheSameTime(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		for range 20 {
			ada, bob, slug := team(t, d)
			ok(t, d.SetRole(t.Context(), ada.ID, slug, bob.ID, directory.Owner))
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i, person := range []string{ada.ID, bob.ID} {
				wg.Go(func() { errs[i] = d.RemoveMember(t.Context(), person, slug, person) })
			}
			wg.Wait()
			if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), directory.ErrLastOwner) {
				t.Fatalf("got %v, want one of them to stay", errs)
			}
		}
	})
}

func TestOrganizations_AnAddressStays(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada := arrive(t, d, "ada")
		ctx := t.Context()
		for _, test := range []struct{ name, slug string }{
			{"Müller & Söhne", "muller-sohne"},
			{"Müller Söhne!", "muller-sohne-2"},
			{"面壁者", "team"},
			{"Local", "local-2"}, // an edge calls its own one local
		} {
			o := must[directory.Organization](t)(d.CreateOrganization(ctx, ada.ID, test.name))
			if o.Slug != test.slug {
				t.Errorf("%s is at %s, want %s", test.name, o.Slug, test.slug)
			}
		}
		ok(t, d.RenameOrganization(ctx, ada.ID, "team", "Wallfacers"))
		if place := must[directory.Place](t)(d.Enter(ctx, ada.ID, "team")); place.Name != "Wallfacers" {
			t.Errorf("got %+v", place)
		}
		is(t, second(d.CreateOrganization(ctx, ada.ID, " \n ")), directory.ErrName)
	})
}

func TestOpen_IsRemembered(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		_, _, slug := team(t, d)
		bob := arrive(t, d, "bob")
		if place := must[directory.Place](t)(d.Enter(t.Context(), bob.ID, slug)); place.ID != bob.Org {
			t.Errorf("bob comes back to %s, want the organization they joined last", bob.Org)
		}
		ok(t, d.Open(t.Context(), bob.ID, "bob"))
		if place := must[directory.Place](t)(d.Enter(t.Context(), bob.ID, "bob")); place.ID != arrive(t, d, "bob").Org {
			t.Error("the organization that bob opened is forgotten")
		}
	})
}

func TestInvitations(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		eve := arrive(t, d, "eve")
		ctx := t.Context()
		made, link, err := d.Invite(ctx, ada.ID, slug)
		ok(t, err)
		if found := must[directory.Invitation](t)(d.Invitation(ctx, link)); found.To.Name != "The Team" || found.By != "ada" {
			t.Errorf("got %+v", found)
		}
		// A member who opens the link to look uses nothing up.
		must[directory.Organization](t)(d.Accept(ctx, bob.ID, link))
		if open := must[[]directory.Invitation](t)(d.Invitations(ctx, ada.ID, slug)); len(open) != 1 || open[0].ID != made.ID {
			t.Errorf("open: %+v", open)
		}
		must[directory.Organization](t)(d.Accept(ctx, eve.ID, link))
		is(t, second(d.Accept(ctx, arrive(t, d, "mallory").ID, link)), directory.ErrNotFound)
		if open := must[[]directory.Invitation](t)(d.Invitations(ctx, ada.ID, slug)); len(open) != 0 {
			t.Errorf("open: %+v", open)
		}

		made, link, err = d.Invite(ctx, ada.ID, slug)
		ok(t, err)
		is(t, d.Withdraw(ctx, ada.ID, "ada", made.ID), directory.ErrNotFound) // it is of another organization
		ok(t, d.Withdraw(ctx, ada.ID, slug, made.ID))
		is(t, second(d.Invitation(ctx, link)), directory.ErrNotFound)
	})
}

// A link that two people open at one moment lets one of them in.
func TestInvitations_WorkOnce(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, _, slug := team(t, d)
		for round := range 20 {
			_, link, err := d.Invite(t.Context(), ada.ID, slug)
			ok(t, err)
			people := []string{arrive(t, d, "eve"+strconv.Itoa(round)).ID, arrive(t, d, "mallory"+strconv.Itoa(round)).ID}
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i, person := range people {
				wg.Go(func() { errs[i] = second(d.Accept(t.Context(), person, link)) })
			}
			wg.Wait()
			if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), directory.ErrNotFound) {
				t.Fatalf("got %v, want one of them in", errs)
			}
		}
	})
}

func TestInvitations_RunOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := directory.New(tables.NewMemory())
		ada, _, slug := team(t, d)
		_, link, err := d.Invite(t.Context(), ada.ID, slug)
		ok(t, err)
		eve := arrive(t, d, "eve")
		time.Sleep(directory.InvitationLife)
		is(t, second(d.Accept(t.Context(), eve.ID, link)), directory.ErrNotFound)
		if open := must[[]directory.Invitation](t)(d.Invitations(t.Context(), ada.ID, slug)); len(open) != 0 {
			t.Errorf("open: %+v", open)
		}
	})
}

// join joins a computer and returns its token.
func join(t *testing.T, d *directory.Directory, person, slug string) string {
	t.Helper()
	code, secret, err := d.AskToJoin(t.Context(), "laptop")
	ok(t, err)
	ok(t, d.Confirm(t.Context(), person, slug, code))
	return must[string](t)(fetch(t.Context(), d, secret))
}

// fetch is FetchToken for a test that asks for the token alone.
func fetch(ctx context.Context, d *directory.Directory, secret string) (string, error) {
	token, _, err := d.FetchToken(ctx, secret)
	return token, err
}

func TestEdges_Join(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		_, bob, slug := team(t, d)
		ctx := t.Context()
		code, secret, err := d.AskToJoin(ctx, "laptop")
		ok(t, err)
		is(t, second(fetch(ctx, d, secret)), directory.ErrNotConfirmed)
		is(t, second(fetch(ctx, d, code)), directory.ErrNotFound) // the code opens nothing

		// It is typed as it comes.
		typed := " " + strings.ToLower(strings.ReplaceAll(code, "-", " "))
		if name := must[string](t)(d.Waiting(ctx, typed)); name != "laptop" {
			t.Errorf("name = %q", name)
		}
		is(t, d.Confirm(ctx, bob.ID, "ada", typed), directory.ErrNotFound) // bob is not in there
		ok(t, d.Confirm(ctx, bob.ID, slug, typed))
		is(t, d.Confirm(ctx, bob.ID, slug, typed), directory.ErrNotFound)

		token, joined, err := d.FetchToken(ctx, secret)
		ok(t, err)
		is(t, second(fetch(ctx, d, secret)), directory.ErrNotFound)
		e := must[directory.Edge](t)(d.Edge(ctx, token))
		if e.ID != joined.ID || e.Person.ID != joined.Person.ID || e.Org.ID != joined.Org.ID || e.Name != "laptop" || e.Person.ID != bob.ID || e.Org.Slug != slug {
			t.Errorf("got %+v, and %+v with the token", e, joined)
		}

		if mine := must[[]directory.Edge](t)(d.Edges(ctx, bob.ID)); len(mine) != 1 || mine[0].ID != e.ID {
			t.Errorf("got %+v", mine)
		}
		is(t, d.RemoveEdge(ctx, arrive(t, d, "ada").ID, e.ID), directory.ErrNotFound)
		ok(t, d.RemoveEdge(ctx, bob.ID, e.ID))
		is(t, second(d.Edge(ctx, token)), directory.ErrNotFound)
	})
}

// Somebody who is removed between the two halves of a join gets no token.
func TestEdges_ARemovedMemberCannotFinish(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		code, secret, err := d.AskToJoin(t.Context(), "laptop")
		ok(t, err)
		ok(t, d.Confirm(t.Context(), bob.ID, slug, code))
		ok(t, d.RemoveMember(t.Context(), ada.ID, slug, bob.ID))
		is(t, second(fetch(t.Context(), d, secret)), directory.ErrNotFound)
	})
}

func TestEdges_ACodeRunsOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := directory.New(tables.NewMemory())
		ada := arrive(t, d, "ada")
		code, secret, err := d.AskToJoin(t.Context(), "laptop")
		ok(t, err)
		time.Sleep(directory.JoinLife)
		is(t, d.Confirm(t.Context(), ada.ID, "ada", code), directory.ErrNotFound)
		is(t, second(fetch(t.Context(), d, secret)), directory.ErrNotFound)
	})
}

func TestEdges_WereSeen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := directory.New(tables.NewMemory())
		ada := arrive(t, d, "ada")
		token := join(t, d, ada.ID, "ada")
		time.Sleep(48 * time.Hour)
		must[directory.Edge](t)(d.Edge(t.Context(), token))
		if e := must[[]directory.Edge](t)(d.Edges(t.Context(), ada.ID))[0]; time.Since(e.Seen) > time.Minute {
			t.Errorf("seen %s ago", time.Since(e.Seen))
		}
	})
}

// Whoever asks to join is not known, so they must not fill the database.
func TestEdges_TooManyWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := directory.New(tables.NewMemory())
		var err error
		for n := 0; err == nil; n++ {
			if n > 10_000 {
				t.Fatal("there is no limit")
			}
			_, _, err = d.AskToJoin(t.Context(), "laptop")
		}
		is(t, err, directory.ErrTooManyWaiting)
		time.Sleep(directory.JoinLife)
		_, _, err = d.AskToJoin(t.Context(), "laptop")
		ok(t, err)
	})
}
