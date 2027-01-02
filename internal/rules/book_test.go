// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// repositoryOf is what a server asks about a folder.
func repositoryOf(folder string) string {
	return coordinator.RepoKey(computer.New().Repository(folder))
}

func open(t *testing.T, dir string, joined func() []string) *rules.Book {
	t.Helper()
	b, err := rules.Open(dir, joined, repositoryOf)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// at returns a repository with an address at a host.
func at(t *testing.T, address string) string {
	t.Helper()
	repo := testrepo.New(t, "a.txt", "a\n")
	testrepo.AtHost(t, repo, address, false)
	return repo
}

var ofAcme = rules.Given{
	Number: 4, Organization: "Acme", Owner: true,
	Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}, Except: []string{"github.com/acme/notes"}, Recorded: true},
}

// TestBook_WhereTheRulesHold is for all folders of a task as soon as one is a repository
// that the rules are about.
func TestBook_WhereTheRulesHold(t *testing.T) {
	b := open(t, t.TempDir(), func() []string { return []string{"c1"} })
	if _, err := b.Take("c1", ofAcme); err != nil {
		t.Fatal(err)
	}
	tally, notes, own, plain := at(t, "git@github.com:Acme/Tally.git"), at(t, "git@github.com:acme/notes.git"), at(t, "git@github.com:acme-fans/tally.git"), t.TempDir()
	for name, tc := range map[string]struct {
		folders []string
		hold    bool
	}{
		"a repository of the organization": {[]string{tally}, true},
		"one beside others":                {[]string{own, plain, tally}, true},
		"one that is left out":             {[]string{notes}, false},
		"one of somebody else":             {[]string{own}, false},
		"no repository":                    {[]string{plain}, false},
		"nothing":                          {nil, false},
	} {
		if got := b.Of(tc.folders...).Recorded; got != tc.hold {
			t.Errorf("%s: the rules hold: %t", name, got)
		}
	}
	var none *rules.Book
	if none.Of(tally).Recorded || none.From(tally).Number != 0 {
		t.Error("without a book there are rules")
	}
}

func TestBook_TheWayOfTheMainBranch(t *testing.T) {
	b := open(t, t.TempDir(), func() []string { return []string{"c1"} })
	given := ofAcme
	given.Rules.Land = rules.ByPull
	if _, err := b.Take("c1", given); err != nil {
		t.Fatal(err)
	}
	tally := at(t, "git@github.com:acme/tally.git")
	for main, want := range map[bool]shipchoice.Land{true: shipchoice.LandPull, false: shipchoice.LandPush} {
		if got := b.Way(tally, shipchoice.LandPush, nil, func() bool { return main }); got != want {
			t.Errorf("work lands by %q, want %q, with the main branch as its target: %t", got, want, main)
		}
	}
	if got := b.Way(tally, shipchoice.LandPush, []rules.Exception{{Rule: rules.RuleLand}}, func() bool { return true }); got != shipchoice.LandPush {
		t.Errorf("work with an exception lands by %q", got)
	}
}

// TestBook_Keeps the rules over a restart, and only for as long as the computer is joined.
func TestBook_Keeps(t *testing.T) {
	dir, joined, tally := t.TempDir(), "c1", at(t, "git@github.com:acme/tally.git")
	who := func() []string { return []string{joined} }
	b := open(t, dir, who)
	if n := b.Given("c1").Number; n != 0 {
		t.Fatalf("a new computer has rules with the number %d", n)
	}
	for i, want := range []bool{true, false} {
		if changed, err := b.Take("c1", ofAcme); err != nil || changed != want {
			t.Errorf("taken for the time %d it is new: %t, %v", i+1, changed, err)
		}
	}
	again := open(t, dir, who)
	if got := again.From(tally); got.Number != 4 || got.Organization != "Acme" || !got.Owner || !got.Rules.Recorded {
		t.Errorf("after a restart there is %+v", got)
	}
	for _, joined = range []string{"c2", ""} {
		if n := again.From(tally).Number; n != 0 {
			t.Errorf("the rules hold for the computer %q too", joined)
		}
	}

	if _, err := b.Take("c1", rules.Given{Number: 5, Organization: "Acme", Rules: rules.Rules{Land: "by post"}}); err == nil || !strings.Contains(err.Error(), "this version of Wallfacer") {
		t.Errorf("a rule of a later version: %v", err)
	}
	joined = "c1"
	if n := b.Given("c1").Number; n != 4 {
		t.Errorf("a rule that cannot be read has taken the place of number 4: %d", n)
	}
}

// TestBook_OfTwoOrganizations has those about a repository hold there, in whichever workspace
// it is. When both have some for it, those of the one joined first do.
func TestBook_OfTwoOrganizations(t *testing.T) {
	joined := []string{"c1", "c2"}
	who := func() []string { return joined }
	dir := t.TempDir()
	b := open(t, dir, who)
	take := func(computer, organization string, repositories ...string) {
		t.Helper()
		if changed, err := b.Take(computer, rules.Given{Organization: organization, Rules: rules.Rules{Repositories: repositories}}); !changed || err != nil {
			t.Fatalf("the rules of %s are taken: %t, %v", organization, changed, err)
		}
	}
	take("c2", "Guild", "github.com/guild/*", "github.com/acme/both") // which can answer first
	take("c1", "Acme", "github.com/acme/*")
	tally, wheel, both := at(t, "git@github.com:acme/tally.git"), at(t, "git@github.com:guild/wheel.git"), at(t, "git@github.com:acme/both.git")
	holds := func(when string, want map[string]string) {
		t.Helper()
		for folder, organization := range want {
			if got := b.From(folder).Organization; got != organization {
				t.Errorf("%s: in %s the rules of %q hold, want %q", when, folder, got, organization)
			}
		}
	}
	holds("with both", map[string]string{tally: "Acme", wheel: "Guild", both: "Acme"})
	if got := b.From(wheel, tally).Organization; got != "Acme" {
		t.Errorf("for work in a repository of each, the rules of %q hold", got)
	}
	take("c1", "Acme", "github.com/acme/tally")
	holds("with fewer", map[string]string{tally: "Acme", wheel: "Guild", both: "Guild"})

	joined = []string{"c2"}
	if changed, err := b.Leave(); !changed || err != nil {
		t.Errorf("one is left: %t, %v", changed, err)
	}
	b = open(t, dir, who)
	holds("after leaving one", map[string]string{tally: "", wheel: "Guild", both: "Guild"})
	joined = []string{"c1", "c2"}
	holds("which is gone for good", map[string]string{tally: ""})
}

// TestBook_RulesOnMoney of an earlier version are read, and ask for nothing. Of what they
// allowed no exception from, the rules that are left are still firm.
func TestBook_RulesOnMoney(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	const text = `{"number":7,"id":"acme","organization":"Acme","elsewhere":{"month":"2026-12","usd":90},"rules":{"repositories":["github.com/acme/*"],` +
		`"land":"pull","task_cost_usd":5,"month_cost_usd":100,"firm":["month_cost","land","task_cost"]}}`
	var given rules.Given
	if err := json.Unmarshal([]byte(text), &given, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	b := open(t, t.TempDir(), func() []string { return []string{"c1"} })
	if changed, err := b.Take("c1", given); !changed || err != nil {
		t.Fatalf("they are taken: %v, %v", changed, err)
	}
	want, err := rules.Rules{Repositories: []string{"github.com/acme/*"}, Land: rules.ByPull, Firm: []rules.Rule{rules.RuleLand}}.Tidy()
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Of(tally); !reflect.DeepEqual(got, want) {
		t.Errorf("the rules are %+v, want %+v", got, want)
	}
}

func TestBook_OnTheDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rules.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	joined := []string{"c1"}
	broken, err := rules.Open(dir, func() []string { return joined }, repositoryOf)
	if err == nil {
		t.Error("a broken file has no rules, and nobody hears of it")
	}
	if changed, err := broken.Take("c1", rules.Given{Number: 1}); !changed || err != nil {
		t.Errorf("the rules that are given again: %v, %v", changed, err)
	}
	joined = nil
	if changed, err := broken.Leave(); !changed || err != nil {
		t.Errorf("the computer leaves its server: %v, %v", changed, err)
	}
	if again := open(t, dir, func() []string { return []string{"c1"} }); again.Given("c1").Number != 0 {
		t.Error("the rules are still there")
	}
	if changed, err := broken.Leave(); changed || err != nil {
		t.Errorf("there was nothing to forget: %v, %v", changed, err)
	}
	b := open(t, filepath.Join(t.TempDir(), "gone"), func() []string { return []string{"c1"} })
	if _, err := b.Take("c1", rules.Given{Rules: rules.Rules{LookAt: look.Paths{"db/"}}}); err == nil {
		t.Error("the rules were not kept, and nobody hears of it")
	}
	if len(b.Given("c1").Rules.LookAt) != 0 {
		t.Error("rules hold that are gone after a restart")
	}
}
