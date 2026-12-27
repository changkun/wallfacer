// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// TestTidy_Repositories takes the names as people write and copy them.
func TestTidy_Repositories(t *testing.T) {
	for written, want := range map[string]string{
		"github.com/acme/tally":              "github.com/acme/tally",
		" https://github.com/acme/tally.git": "github.com/acme/tally",
		"git@github.com:acme/tally.git":      "github.com/acme/tally",
		"GitHub.com/acme/*":                  "github.com/acme/*",
		"gitlab.com/acme/web/shop":           "gitlab.com/acme/web/shop",
		"gitlab.com/acme/web/*":              "gitlab.com/acme/web/*",
		"tally":                              "",
		"acme/tally":                         "",
		"github.com/acme":                    "",
		"github.com/*":                       "",
		"github.com/*/tally":                 "",
		"github.com/acme/ta*":                "",
		"github.com/ac me/tally":             "",
	} {
		got, err := rules.Rules{Repositories: []string{written, "", written}}.Tidy()
		if want == "" {
			if f, known := rules.Failure(err); !known || f.Code() != "rule_repository_invalid" {
				t.Errorf("%q is taken as %q: %v", written, got.Repositories, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got.Repositories, []string{want}) {
			t.Errorf("%q is taken as %q: %v, want %q", written, got.Repositories, err, want)
		}
	}
}

// TestTidy_WhatIsNoRule refuses values that a computer could not follow, each with its own
// answer.
func TestTidy_WhatIsNoRule(t *testing.T) {
	for name, tc := range map[string]struct {
		rules rules.Rules
		code  string
	}{
		"a way to land":             {rules.Rules{Land: "teleport"}, "rule_invalid"},
		"a reviewer":                {rules.Rules{Review: "nobody"}, "rule_invalid"},
		"what automation may do":    {rules.Rules{Alone: "everything"}, "rule_invalid"},
		"an account":                {rules.Rules{Accounts: []harness.Account{"skynet"}}, "rule_invalid"},
		"a cost below nothing":      {rules.Rules{TaskCost: -1}, "rule_invalid"},
		"a cost without end":        {rules.Rules{MonthCost: math.Inf(1)}, "rule_invalid"},
		"a cost that is none":       {rules.Rules{MonthCost: math.NaN()}, "rule_invalid"},
		"a rule that is always one": {rules.Rules{Firm: []rules.Rule{rules.RuleModels}}, "rule_invalid"},
		"a push with a reviewer":    {rules.Rules{Land: rules.ByPush, Review: rules.ByPerson}, "rules_exclude_each_other"},
		"a path":                    {rules.Rules{LookAt: look.Paths{"../secrets"}}, "rule_path_invalid"},
		"a repository left out":     {rules.Rules{Except: []string{"tally"}}, "rule_repository_invalid"},
	} {
		_, err := tc.rules.Tidy()
		if f, known := rules.Failure(err); !known || f.Code() != tc.code {
			t.Errorf("%s: %v (%q), want %s", name, err, f.Code(), tc.code)
		}
	}
	if _, known := rules.Failure(errors.New("the disk is full")); known {
		t.Error("another error is taken for one about a rule")
	}
	many := make([]string, 201)
	for i := range many {
		many[i] = "github.com/acme/" + strings.Repeat("a", i+1)
	}
	if _, err := (rules.Rules{Repositories: many}).Tidy(); err == nil {
		t.Error("more repositories than anybody reads are taken")
	}
}

func TestTidy_Twice(t *testing.T) {
	r := rules.Rules{
		Repositories: []string{"github.com/acme/*"}, Land: rules.ByMerger, Review: rules.ByPerson, Alone: rules.AloneStart,
		LookAt: look.Paths{" db/ ", "db/"}, Accounts: []harness.Account{harness.AccountClaude, harness.AccountClaude},
		TaskCost: 5, MonthCost: 100, OwnersRelease: true, Recorded: true, Firm: []rules.Rule{rules.RuleTask, rules.RuleTask},
	}
	once, err := r.Tidy()
	if err != nil {
		t.Fatal(err)
	}
	if len(once.LookAt) != 1 || len(once.Accounts) != 1 || len(once.Firm) != 1 {
		t.Errorf("something is there twice: %+v", once)
	}
	if twice, err := once.Tidy(); err != nil || !reflect.DeepEqual(once, twice) {
		t.Errorf("tidied again it is %+v (%v), want %+v", twice, err, once)
	}
}

// TestWay_OfWork has the way that is chosen wherever the rules leave it.
func TestWay_OfWork(t *testing.T) {
	here, push, pull, auto := shipchoice.LandHere, shipchoice.LandPush, shipchoice.LandPull, shipchoice.LandPullAuto
	for name, tc := range map[string]struct {
		rules rules.Rules
		want  [4]shipchoice.Land // for here, push, pull and auto
	}{
		"nothing is said":                 {rules.Rules{}, [4]shipchoice.Land{here, push, pull, auto}},
		"by a pull request":               {rules.Rules{Land: rules.ByPull}, [4]shipchoice.Land{here, pull, pull, auto}},
		"by one that is merged":           {rules.Rules{Land: rules.ByMerger}, [4]shipchoice.Land{here, pull, pull, pull}},
		"by a push":                       {rules.Rules{Land: rules.ByPush}, [4]shipchoice.Land{here, push, push, push}},
		"another person looks at it":      {rules.Rules{Review: rules.ByPerson}, [4]shipchoice.Land{here, pull, pull, auto}},
		"an agent looks at it":            {rules.Rules{Review: rules.ByAgent}, [4]shipchoice.Land{here, push, pull, auto}},
		"an exception from a push":        {rules.Rules{Land: rules.ByPush}.Without([]rules.Exception{{Rule: rules.RuleLand}}), [4]shipchoice.Land{here, push, pull, auto}},
		"an exception that is not one":    {rules.Rules{Land: rules.ByPull, Firm: []rules.Rule{rules.RuleLand}}.Without([]rules.Exception{{Rule: rules.RuleLand}}), [4]shipchoice.Land{here, pull, pull, auto}},
		"none from the look of a person":  {rules.Rules{Review: rules.ByPerson}.Without([]rules.Exception{{Rule: rules.RuleReview}}), [4]shipchoice.Land{here, pull, pull, auto}},
		"an exception from another thing": {rules.Rules{Land: rules.ByPull}.Without([]rules.Exception{{Rule: rules.RuleTask}}), [4]shipchoice.Land{here, pull, pull, auto}},
	} {
		for i, chosen := range []shipchoice.Land{here, push, pull, auto} {
			if got := tc.rules.Way(chosen); got != tc.want[i] {
				t.Errorf("%s: %q lands by %q, want %q", name, chosen, got, tc.want[i])
			}
		}
	}
}

// TestWithout_EachException takes away the rule that it is for and no other.
func TestWithout_EachException(t *testing.T) {
	all := rules.Rules{
		Land: rules.ByPull, Review: rules.ByAgent, Alone: rules.AloneStart, LookAt: look.Paths{"db/"}, Accounts: []harness.Account{harness.AccountClaude},
		TaskCost: 5, MonthCost: 100, OwnersRelease: true, Recorded: true,
	}
	for rule, less := range map[rules.Rule]func(*rules.Rules){
		rules.RuleLand:    func(r *rules.Rules) { r.Land = "" },
		rules.RuleReview:  func(r *rules.Rules) { r.Review = "" },
		rules.RuleTask:    func(r *rules.Rules) { r.TaskCost = 0 },
		rules.RuleMonth:   func(r *rules.Rules) { r.MonthCost = 0 },
		rules.RuleRelease: func(r *rules.Rules) { r.OwnersRelease = false },
		rules.RuleAlone:   func(*rules.Rules) {},
		rules.RuleLook:    func(*rules.Rules) {},
		rules.RuleModels:  func(*rules.Rules) {},
		rules.RuleRecord:  func(*rules.Rules) {},
	} {
		want := all
		less(&want)
		if got := all.Without([]rules.Exception{{Rule: rule}}); !reflect.DeepEqual(got, want) {
			t.Errorf("without %s the rules are %+v, want %+v", rule, got, want)
		}
	}
}

// TestExceptionFor_WhatTheRecordSays about each rule that a person has an excuse from.
func TestExceptionFor_WhatTheRecordSays(t *testing.T) {
	long := strings.Repeat("ä", 300)
	for _, c := range []struct {
		rules  rules.Rules
		rule   rules.Rule
		reason string
		want   string
		err    error
	}{
		{rules.Rules{Land: rules.ByPull}, rules.RuleLand, "the site\n is down ", "not by a pull request (the site is down)", nil},
		{rules.Rules{Land: rules.ByMerger}, rules.RuleLand, "x", "not by a pull request that somebody merges (x)", nil},
		{rules.Rules{Land: rules.ByPush}, rules.RuleLand, "x", "not by a push (x)", nil},
		{rules.Rules{Review: rules.ByAgent}, rules.RuleReview, "x", "not reviewed by agents (x)", nil},
		{rules.Rules{TaskCost: 5}, rules.RuleTask, long, "cost more than $5.00 (" + long + ")", nil},
		{rules.Rules{MonthCost: 200}, rules.RuleMonth, "x", "went on after $200.00 in the month (x)", nil},
		{rules.Rules{OwnersRelease: true}, rules.RuleRelease, "x", "not released by an owner (x)", nil},

		{rules.Rules{TaskCost: 5}, rules.RuleTask, long + "ä", "", rules.ErrReason},
		{rules.Rules{TaskCost: 5}, rules.RuleTask, " \n", "", rules.ErrReason},
		{rules.Rules{TaskCost: 5, Firm: []rules.Rule{rules.RuleTask}}, rules.RuleTask, "x", "", rules.ErrFirm},
		{rules.Rules{Review: rules.ByPerson}, rules.RuleReview, "x", "", rules.ErrFirm},
		{rules.Rules{Review: rules.ByPerson, Land: rules.ByPull}, rules.RuleLand, "x", "", rules.ErrFirm},

		{rules.Rules{Alone: rules.AloneStart, Accounts: []harness.Account{harness.AccountClaude}}, rules.RuleTask, "x", "", nil},
		{rules.Rules{Alone: rules.AloneStart}, rules.RuleAlone, "x", "", nil},
	} {
		got, err := c.rules.ExceptionFor(rules.Excuse{Rule: c.rule, Reason: c.reason})
		if !errors.Is(err, c.err) || got != (rules.Exception{}) != (c.want != "") || c.want != "" && got.String() != c.want {
			t.Errorf("%+v from %s with %+v: %+v, %v", c.reason, c.rule, c.rules, got, err)
		}
	}
}

func TestMay_WithoutAPerson(t *testing.T) {
	acts := []rules.Act{rules.Start, rules.Judge, rules.Accept}
	for alone, want := range map[rules.Alone][]bool{
		"": {true, true, true}, rules.AloneJudge: {true, true, false}, rules.AloneStart: {true, false, false}, rules.AloneNothing: {false, false, false},
	} {
		for i, act := range acts {
			if got := (rules.Rules{Alone: alone}).May(act); got != want[i] {
				t.Errorf("with %q the automation may do %d: %t", alone, act, got)
			}
		}
	}
}

func TestPaths_BothCount(t *testing.T) {
	r := rules.Rules{LookAt: look.Paths{"db/", "*.sql"}}
	if got := r.Paths(look.Paths{"*.sql", "deploy/"}); !slices.Equal(got, look.Paths{"*.sql", "deploy/", "db/"}) {
		t.Errorf("a person looks at %q", got)
	}
	if got := (rules.Rules{}).Paths(look.Paths{"db/"}); !slices.Equal(got, look.Paths{"db/"}) {
		t.Errorf("without a rule a person looks at %q", got)
	}
}
