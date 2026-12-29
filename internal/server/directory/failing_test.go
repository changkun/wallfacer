// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/tablestest"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/signin"
)

// A scene has something in every table: ada and bob own an organization, each
// with an invitation and a computer, carol is somebody else, and two computers
// wait, one of them confirmed.
type scene struct {
	*Directory
	ada, bob, carol           Person
	org                       string // its slug
	session, link, invitation string
	identity, computer, token string
	code, confirmed           string // of computers that wait
	edge                      Edge   // of the token, whose person has spent something
}

func newScene(ctx context.Context, t *testing.T) *scene {
	t.Helper()
	s := &scene{Directory: New(tables.NewMemory())}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	arrive := func(name string) Person {
		secret, err := s.SignIn(ctx, "company", signin.Identity{Issuer: "https://company.example.com", Subject: name, Name: name})
		check(err)
		p, err := s.Session(ctx, secret)
		check(err)
		s.session = secret
		return p
	}
	connect := func(person string) string {
		code, secret, err := s.AskToJoin(ctx, "studio")
		check(err)
		check(s.Confirm(ctx, person, s.org, code))
		return secret
	}
	s.carol, s.bob, s.ada = arrive("carol"), arrive("bob"), arrive("ada")
	o, err := s.CreateOrganization(ctx, s.ada.ID, "The Team")
	check(err)
	s.org = o.Slug
	_, link, err := s.Invite(ctx, s.ada.ID, s.org)
	check(err)
	_, err = s.Accept(ctx, s.bob.ID, link)
	check(err)
	check(s.SetRole(ctx, s.ada.ID, s.org, s.bob.ID, Owner))
	_, _, err = s.Invite(ctx, s.bob.ID, s.org)
	check(err)
	i, link, err := s.Invite(ctx, s.ada.ID, s.org)
	check(err)
	s.invitation, s.link = i.ID, link
	check(s.AddIdentity(ctx, s.ada.ID, "other", signin.Identity{Issuer: "https://other.example.com", Subject: "ada"}))
	ways, err := s.Identities(ctx, s.ada.ID)
	check(err)
	s.identity = ways[0].ID
	for _, p := range []Person{s.bob, s.ada} {
		s.token, _, err = s.FetchToken(ctx, connect(p.ID))
		check(err)
	}
	s.edge, err = s.Edge(ctx, s.token)
	check(err)
	err = s.Spend(ctx, s.edge, rules.Report{Ledger: "l1", Spent: []rules.Spending{{Month: rules.Month(time.Now()), USD: 1}}})
	check(err)
	mine, err := s.Edges(ctx, s.ada.ID)
	check(err)
	s.computer = mine[0].ID
	s.confirmed = connect(s.ada.ID)
	s.code, _, err = s.AskToJoin(ctx, "attic")
	check(err)
	return s
}

// The storage can go away between any two steps. Each time the caller is told
// that, and not that something does not exist, and nothing is half done.
func TestTheStorageGoesAway(t *testing.T) {
	newcomer := signin.Identity{Issuer: "https://company.example.com", Subject: "eve", Name: "Eve"}
	known := signin.Identity{Issuer: "https://company.example.com", Subject: "ada", Name: "Ada"}
	for name, do := range map[string]func(ctx context.Context, s *scene) error{
		"SignIn, the first time": func(ctx context.Context, s *scene) error { _, err := s.SignIn(ctx, "company", newcomer); return err },
		"SignIn, again":          func(ctx context.Context, s *scene) error { _, err := s.SignIn(ctx, "company", known); return err },
		"Session":                func(ctx context.Context, s *scene) error { _, err := s.Session(ctx, s.session); return err },
		"Session, days later": func(ctx context.Context, s *scene) error {
			time.Sleep(3 * 24 * time.Hour)
			_, err := s.Session(ctx, s.session)
			return err
		},
		"SignOut":           func(ctx context.Context, s *scene) error { return s.SignOut(ctx, s.session) },
		"SignOutEverywhere": func(ctx context.Context, s *scene) error { return s.SignOutEverywhere(ctx, s.ada.ID) },
		"Rename":            func(ctx context.Context, s *scene) error { return s.Rename(ctx, s.ada.ID, "Ada L.") },
		"Identities":        func(ctx context.Context, s *scene) error { _, err := s.Identities(ctx, s.ada.ID); return err },
		"AddIdentity":       func(ctx context.Context, s *scene) error { return s.AddIdentity(ctx, s.ada.ID, "company", newcomer) },
		"RemoveIdentity":    func(ctx context.Context, s *scene) error { return s.RemoveIdentity(ctx, s.ada.ID, s.identity) },
		"Organizations":     func(ctx context.Context, s *scene) error { _, err := s.Organizations(ctx, s.ada.ID); return err },
		"Enter":             func(ctx context.Context, s *scene) error { _, err := s.Enter(ctx, s.ada.ID, s.org); return err },
		"Open":              func(ctx context.Context, s *scene) error { return s.Open(ctx, s.bob.ID, s.org) },
		"CreateOrganization": func(ctx context.Context, s *scene) error {
			_, err := s.CreateOrganization(ctx, s.ada.ID, "Choir")
			return err
		},
		"RenameOrganization": func(ctx context.Context, s *scene) error { return s.RenameOrganization(ctx, s.ada.ID, s.org, "Choir") },
		"Members":            func(ctx context.Context, s *scene) error { _, err := s.Members(ctx, s.ada.ID, s.org); return err },
		"SetRole":            func(ctx context.Context, s *scene) error { return s.SetRole(ctx, s.ada.ID, s.org, s.bob.ID, Plain) },
		"RemoveMember":       func(ctx context.Context, s *scene) error { return s.RemoveMember(ctx, s.ada.ID, s.org, s.bob.ID) },
		"Shipping":           func(ctx context.Context, s *scene) error { _, _, err := s.Shipping(ctx, s.bob.ID, s.org); return err },
		"SetShipping": func(ctx context.Context, s *scene) error {
			return s.SetShipping(ctx, s.ada.ID, s.org, &shipchoice.Suggested{Shipping: shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone}})
		},
		"Rules": func(ctx context.Context, s *scene) error { _, err := s.Rules(ctx, s.bob.ID, s.org); return err },
		"SetRules": func(ctx context.Context, s *scene) error {
			return s.SetRules(ctx, s.ada.ID, s.org, 0, rules.Rules{Land: rules.ByPull, SpendingHidden: true})
		},
		"Spend": func(ctx context.Context, s *scene) error {
			return s.Spend(ctx, s.edge, rules.Report{Ledger: "l2", Spent: []rules.Spending{{Month: rules.Month(time.Now()), USD: 2}}})
		},
		"Spenders":  func(ctx context.Context, s *scene) error { _, err := s.Spenders(ctx, s.ada.ID, s.org); return err },
		"Computers": func(ctx context.Context, s *scene) error { _, err := s.Computers(ctx, s.ada.ID, s.org); return err },
		"Report": func(ctx context.Context, s *scene) error {
			return s.Report(ctx, Edge{ID: s.computer}, rules.Report{Number: 1, Version: "v0.9.0"})
		},
		"Invite":      func(ctx context.Context, s *scene) error { _, _, err := s.Invite(ctx, s.ada.ID, s.org); return err },
		"Invitations": func(ctx context.Context, s *scene) error { _, err := s.Invitations(ctx, s.ada.ID, s.org); return err },
		"Withdraw":    func(ctx context.Context, s *scene) error { return s.Withdraw(ctx, s.ada.ID, s.org, s.invitation) },
		"Invitation":  func(ctx context.Context, s *scene) error { _, err := s.Invitation(ctx, s.link); return err },
		"Accept": func(ctx context.Context, s *scene) error {
			_, err := s.Accept(ctx, s.carol.ID, s.link)
			return err
		},
		"AskToJoin":  func(ctx context.Context, s *scene) error { _, _, err := s.AskToJoin(ctx, "cellar"); return err },
		"Waiting":    func(ctx context.Context, s *scene) error { _, err := s.Waiting(ctx, s.code); return err },
		"Confirm":    func(ctx context.Context, s *scene) error { return s.Confirm(ctx, s.ada.ID, s.org, s.code) },
		"FetchToken": func(ctx context.Context, s *scene) error { _, _, err := s.FetchToken(ctx, s.confirmed); return err },
		"Edge":       func(ctx context.Context, s *scene) error { _, err := s.Edge(ctx, s.token); return err },
		"Edge, days later": func(ctx context.Context, s *scene) error {
			time.Sleep(3 * 24 * time.Hour)
			_, err := s.Edge(ctx, s.token)
			return err
		},
		"Edges":      func(ctx context.Context, s *scene) error { _, err := s.Edges(ctx, s.ada.ID); return err },
		"RemoveEdge": func(ctx context.Context, s *scene) error { return s.RemoveEdge(ctx, s.ada.ID, s.computer) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				for uses := 0; ; uses++ {
					s := newScene(t.Context(), t)
					away := &tablestest.Failing{Store: s.store, Uses: uses}
					s.store = away
					err := do(t.Context(), s)
					if err == nil && uses > 0 {
						return // it needs no more than that
					}
					if !errors.Is(err, tablestest.ErrAway) {
						t.Fatalf("after %d uses: err = %v", uses, err)
					}
					if away.Changed {
						t.Fatalf("after %d uses: a part of it was done", uses)
					}
				}
			})
		})
	}
}

// TestRules_OnMoney that an earlier version has stored are read, and ask for nothing. An
// owner can change the others.
func TestRules_OnMoney(t *testing.T) {
	s := newScene(t.Context(), t)
	stored := func(text string) {
		t.Helper()
		err := s.change(t.Context(), func(d tx) error {
			o, err := d.own(t.Context(), s.ada.ID, s.org)
			if err != nil {
				return err
			}
			return requirements.Put(t.Context(), d, requirement{ID: o.ID, Number: 4, Rules: text})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	stored(`{"repositories":["github.com/acme/*"],"land":"pull","task_cost_usd":5,"month_cost_usd":100,"firm":["task_cost","land"]}`)
	given, err := s.Rules(t.Context(), s.bob.ID, s.org)
	if err != nil || given.Number != 4 || given.Rules.Land != rules.ByPull || !slices.Equal(given.Rules.Firm, []rules.Rule{rules.RuleLand}) {
		t.Errorf("a member reads %+v: %v", given, err)
	}
	given.Rules.Recorded = true
	if err := s.SetRules(t.Context(), s.ada.ID, s.org, 4, given.Rules); err != nil {
		t.Errorf("an owner changes them: %v", err)
	}
	stored(`{"land":"by post"}`)
	if _, err := s.Rules(t.Context(), s.bob.ID, s.org); err == nil {
		t.Error("a rule that nobody can read is left out without a word")
	}
}
