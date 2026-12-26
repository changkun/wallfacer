// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/signin"
)

var errAway = errors.New("the storage is away")

// A failing store goes away after its rows were used so many times.
type failing struct {
	store
	uses int
}

func (f *failing) view(ctx context.Context, read func(tx) error) error {
	return f.store.view(ctx, func(t tx) error { return read(tx{failingRows{t.rows, f}}) })
}

func (f *failing) change(ctx context.Context, work func(tx) error) error {
	return f.store.change(ctx, func(t tx) error { return work(tx{failingRows{t.rows, f}}) })
}

type failingRows struct {
	rows
	of *failing
}

func (r failingRows) use() error {
	if r.of.uses == 0 {
		return errAway
	}
	r.of.uses--
	return nil
}

func (r failingRows) find(ctx context.Context, table string, like reflect.Type, column, value string) ([]any, error) {
	if err := r.use(); err != nil {
		return nil, err
	}
	return r.rows.find(ctx, table, like, column, value)
}

func (r failingRows) put(ctx context.Context, table string, row any) error {
	return errors.Join(r.use(), r.rows.put(ctx, table, row))
}

func (r failingRows) remove(ctx context.Context, table, column, value string) error {
	return errors.Join(r.use(), r.rows.remove(ctx, table, column, value))
}

func (r failingRows) removeOld(ctx context.Context, table string, now time.Time) error {
	return errors.Join(r.use(), r.rows.removeOld(ctx, table, now))
}

func (r failingRows) count(ctx context.Context, table string) (int, error) {
	if err := r.use(); err != nil {
		return 0, err
	}
	return r.rows.count(ctx, table)
}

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
}

func newScene(ctx context.Context, t *testing.T) *scene {
	t.Helper()
	s := &scene{Directory: NewMemory()}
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
			return s.SetShipping(ctx, s.ada.ID, s.org, &shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone})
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
					kept := s.store.(*memory)
					before := tables{}
					for table, rows := range kept.tables {
						before[table] = maps.Clone(rows)
					}
					s.store = &failing{store: kept, uses: uses}
					err := do(t.Context(), s)
					if err == nil && uses > 0 {
						return // it needs no more than that
					}
					if !errors.Is(err, errAway) {
						t.Fatalf("after %d uses: err = %v", uses, err)
					}
					if !reflect.DeepEqual(kept.tables, before) {
						t.Fatalf("after %d uses: a part of it was done", uses)
					}
				}
			})
		})
	}
}
