// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package rules is what an organization requires of work in its repositories.
//
// An owner writes the rules on the server of the organization. The computer of a member
// keeps them in a [Book], and what acts there asks the book first: the landing, the
// automation, the start of an agent, the release. So they prevent mistakes. What a member
// must not be able to do has to be held by the host of the repository.
package rules

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/look"
)

// Rules are what an organization requires. The zero value requires nothing, and each field
// has a zero value that says nothing.
//
//ts:export TeamRules
type Rules struct {
	// Repositories are those that the rules are about, as host/owner/name or, for all of an
	// owner, host/owner/*. Except has those that are left out.
	Repositories []string `json:"repositories"`
	Except       []string `json:"except"`

	Land   Land   `json:"land,omitzero"`
	Review Review `json:"review,omitzero"`
	Alone  Alone  `json:"alone,omitzero"`
	// LookAt names the files whose changes a person looks at before they land.
	LookAt look.Paths `json:"look_at"`
	// Accounts are those whose models may read the code.
	Accounts []account.ID `json:"accounts"`
	// TaskCost and MonthCost are what a task and a member in a month cost at most, in US
	// dollars.
	TaskCost  float64 `json:"task_cost_usd"`
	MonthCost float64 `json:"month_cost_usd"`
	// OwnersRelease is set when only an owner makes a release.
	OwnersRelease bool `json:"owners_release"`
	// Recorded has each commit say who accepted it.
	Recorded bool `json:"recorded"`

	// Firm are the rules without an exception.
	Firm []Rule `json:"firm"`
	// SpendingHidden is set when nobody is told what a member spends.
	SpendingHidden bool `json:"spending_hidden"`
}

// Land is how work for the main branch of a repository gets there.
//
//ts:export RuleLand
type Land string

// The ways to land.
const (
	ByPull   Land = "pull"        // by a pull request
	ByMerger Land = "pull_merged" // by one that somebody merges
	ByPush   Land = "push"
)

// Review is who looks at work before it lands.
//
//ts:export RuleReview
type Review string

// The reviewers.
const (
	ByAgent  Review = "agent"
	ByPerson Review = "person" // another one than whose work it is, on the host
)

// Alone is what the automation may do without a person. Each value allows what those
// before it do.
//
//ts:export RuleAlone
type Alone string

// What it may do.
const (
	AloneNothing Alone = "nothing"
	AloneStart   Alone = "start" // tasks, also those that repair something
	AloneJudge   Alone = "judge" // tests, reviews and keeping up to date as well, and all else but accepting
)

// Rule names one of the rules.
//
//ts:export RuleName
type Rule string

// The rules.
const (
	RuleLand    Rule = "land"
	RuleReview  Rule = "review"
	RuleAlone   Rule = "alone"
	RuleLook    Rule = "look"
	RuleModels  Rule = "accounts"
	RuleTask    Rule = "task_cost"
	RuleMonth   Rule = "month_cost"
	RuleRelease Rule = "release"
	RuleRecord  Rule = "record"
)

// excusable are the rules that a person can make an exception from, unless an owner has
// switched that off. For the others there is another way, or none can be taken back.
var excusable = []Rule{RuleLand, RuleReview, RuleTask, RuleMonth, RuleRelease}

const (
	mostRepositories  = 200
	longestRepository = 200
)

var (
	// ErrRepository is returned for what names no repository of an owner.
	ErrRepository = errors.New("this is no repository")
	// ErrValue is returned for a rule with a value that it does not have.
	ErrValue = errors.New("a rule has no such value")
	// ErrApart is returned for a push that another person has to look at before.
	ErrApart = errors.New("another person can only look at work in a pull request")
)

var (
	failRepository = failure.New(http.StatusUnprocessableEntity, "rule_repository_invalid",
		"One of the repositories cannot be read. Write it as github.com/acme/tally, or github.com/acme/* for all of an owner.")
	failValue = failure.New(http.StatusUnprocessableEntity, "rule_invalid",
		"One of the rules has a value that does not exist. Choose one of those that are offered.")
	failApart = failure.New(http.StatusUnprocessableEntity, "rules_exclude_each_other",
		"Another person can only look at work in a pull request, so it cannot land by a push.")
	failPath = failure.New(http.StatusUnprocessableEntity, "rule_path_invalid",
		"One of the paths names nothing. Write them as in a .gitignore file, for example migrations/ or *.sql, without .. and without !.")
)

// Failure returns the answer to an error of [Rules.Tidy], and false for any other.
func Failure(err error) (failure.Failure, bool) {
	for of, answer := range map[error]failure.Failure{ErrRepository: failRepository, ErrValue: failValue, ErrApart: failApart, look.ErrPath: failPath} {
		if errors.Is(err, of) {
			return answer, true
		}
	}
	return failure.Failure{}, false
}

// Tidy returns the rules in the form in which they are kept, or an error that [Failure] has
// an answer to.
func (r Rules) Tidy() (Rules, error) {
	var err error
	if r.Repositories, err = tidyRepositories(r.Repositories); err != nil {
		return r, err
	}
	if r.Except, err = tidyRepositories(r.Except); err != nil {
		return r, err
	}
	if r.LookAt, err = r.LookAt.Tidy(); err != nil {
		return r, err
	}
	r.Accounts, r.Firm = distinct(r.Accounts), distinct(r.Firm)
	known := slices.Contains([]Land{"", ByPull, ByMerger, ByPush}, r.Land) &&
		slices.Contains([]Review{"", ByAgent, ByPerson}, r.Review) &&
		slices.Contains([]Alone{"", AloneNothing, AloneStart, AloneJudge}, r.Alone) &&
		isAmount(r.TaskCost) && isAmount(r.MonthCost) &&
		!slices.ContainsFunc(r.Firm, func(of Rule) bool { return !slices.Contains(excusable, of) }) &&
		!slices.ContainsFunc(r.Accounts, func(a account.ID) bool { return !a.IsKnown() })
	switch {
	case !known:
		return r, ErrValue
	case r.Land == ByPush && r.Review == ByPerson:
		return r, ErrApart
	}
	return r, nil
}

func isAmount(usd float64) bool { return usd >= 0 && !math.IsInf(usd, 1) }

func distinct[S ~[]E, E ~string](all S) S {
	out := S{}
	for _, e := range all {
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out
}

// tidyRepositories reads each as a person writes it or copies it from the host.
func tidyRepositories(names []string) ([]string, error) {
	tidy := []string{}
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		name, err := tidyRepository(name)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(tidy, name) {
			tidy = append(tidy, name)
		}
	}
	if len(tidy) > mostRepositories {
		return nil, ErrRepository
	}
	return tidy, nil
}

func tidyRepository(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !strings.Contains(name, ":") {
		name = "https://" + name
	}
	name, all := strings.CutSuffix(name, "/*")
	name = coordinator.NormalizeRemoteURL(name)
	parts := strings.Split(name, "/")
	fewest := 3 // the host, who has the repository, and its name
	if all {
		fewest = 2 // all of somebody, and never all of a host, which belong to nobody
	}
	if len(name) > longestRepository || len(parts) < fewest || slices.Contains(parts, "") || strings.ContainsAny(name, "* \t\n") {
		return "", ErrRepository
	}
	if all {
		name += "/*"
	}
	return name, nil
}

// areAbout reports whether the rules are about a repository, as [coordinator.RepoKey] names
// it.
func (r *Rules) areAbout(repository string) bool {
	named := func(by string) bool {
		if owner, all := strings.CutSuffix(by, "*"); all {
			return len(repository) > len(owner) && strings.EqualFold(repository[:len(owner)], owner)
		}
		return strings.EqualFold(repository, by) // hosts take a name in any case
	}
	return repository != "" && slices.ContainsFunc(r.Repositories, named) && !slices.ContainsFunc(r.Except, named)
}
