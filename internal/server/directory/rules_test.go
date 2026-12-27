// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/directory"
)

func TestRules_AreSaidByAnOwner(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		reads := func(who directory.Person, number int64, want rules.Rules) {
			t.Helper()
			want = must[rules.Rules](t)(want.Tidy())
			got := must[rules.Given](t)(d.Rules(t.Context(), who.ID, slug))
			if got.Number != number || got.Owner != (who.ID == ada.ID) || !reflect.DeepEqual(got.Rules, want) {
				t.Errorf("%s reads %+v, want the number %d and %+v", who.Name, got, number, want)
			}
		}
		reads(bob, 0, rules.Rules{})
		first := rules.Rules{Repositories: []string{"git@github.com:acme/tally.git"}, Land: rules.ByPull, TaskCost: 2.5}
		is(t, d.SetRules(t.Context(), bob.ID, slug, 0, first), directory.ErrNotOwner)
		ok(t, d.SetRules(t.Context(), ada.ID, slug, 0, first))
		reads(ada, 1, first)
		reads(bob, 1, first)

		second := rules.Rules{Repositories: []string{"github.com/acme/*"}, Review: rules.ByPerson}
		is(t, d.SetRules(t.Context(), ada.ID, slug, 0, second), directory.ErrRulesChanged)
		reads(bob, 1, first)
		ok(t, d.SetRules(t.Context(), ada.ID, slug, 1, second))
		ok(t, d.RenameOrganization(t.Context(), ada.ID, slug, "Another Name"))
		reads(bob, 2, second)
		if err := d.SetRules(t.Context(), ada.ID, slug, 2, rules.Rules{Land: "ftp"}); !errors.Is(err, rules.ErrValue) {
			t.Errorf("a rule that does not exist: %v", err)
		}
		ok(t, d.SetRules(t.Context(), ada.ID, slug, 2, rules.Rules{}))
		reads(bob, 3, rules.Rules{}) // so that the computers learn of it

		for _, o := range must[[]directory.Place](t)(d.Organizations(t.Context(), bob.ID)) {
			if o.Slug != slug {
				_, err := d.Rules(t.Context(), ada.ID, o.Slug)
				is(t, err, directory.ErrNotFound)
				is(t, d.SetRules(t.Context(), ada.ID, o.Slug, 0, second), directory.ErrNotFound)
			}
		}
	})
}

// TestComputers_SayWhatTheyHave shows an owner each computer of the organization, and
// others their own.
func TestComputers_SayWhatTheyHave(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		joins := func(who directory.Person) directory.Edge {
			t.Helper()
			token := join(t, d, who.ID, slug)
			return must[directory.Edge](t)(d.Edge(t.Context(), token))
		}
		hers, his := joins(ada), joins(bob)
		seen := func(who directory.Person) (all []string) {
			t.Helper()
			for _, e := range must[[]directory.Edge](t)(d.Computers(t.Context(), who.ID, slug)) {
				all = append(all, e.Person.Name+" "+e.Version+strings.Repeat("!", int(e.Holds)))
			}
			return all
		}
		wants := func(who directory.Person, want ...string) {
			t.Helper()
			if got := seen(who); !reflect.DeepEqual(got, want) {
				t.Errorf("%s sees %q, want %q", who.Name, got, want)
			}
		}
		wants(ada, "ada ", "bob ")
		ok(t, d.Report(t.Context(), his, rules.Report{Number: 2, Version: "v0.9.0"}))
		ok(t, d.Report(t.Context(), hers, rules.Report{Version: " \x00" + strings.Repeat("v", 200)}))
		wants(ada, "ada "+strings.Repeat("v", 58), "bob v0.9.0!!")
		wants(bob, "bob v0.9.0!!")
		ok(t, d.Report(t.Context(), hers, rules.Report{Number: 1}))
		wants(ada, "ada unknown!", "bob v0.9.0!!")

		ok(t, d.RemoveEdge(t.Context(), bob.ID, his.ID))
		is(t, d.Report(t.Context(), his, rules.Report{Number: 3, Version: "v0.9.0"}), directory.ErrNotFound)
		wants(ada, "ada unknown!")
		if _, err := d.Computers(t.Context(), "a stranger", slug); !errors.Is(err, directory.ErrNotFound) {
			t.Errorf("a stranger sees the computers: %v", err)
		}
	})
}
