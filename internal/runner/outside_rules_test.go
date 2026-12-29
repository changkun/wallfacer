// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// aTeam is the organization that a server has joined, whose rules a test changes.
type aTeam struct {
	t    *testing.T
	book *rules.Book
}

func joins(t *testing.T) *aTeam {
	t.Helper()
	book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} })
	if err != nil {
		t.Fatal(err)
	}
	return &aTeam{t, book}
}

func (a *aTeam) serve(c *runner.RunnerConfig) { c.Rules = a.book }

// says gives the server other rules for the repositories of acme.
func (a *aTeam) says(r rules.Rules) {
	a.t.Helper()
	r.Repositories = []string{"github.com/acme/*"}
	if _, err := a.book.Take("computer", rules.Given{ID: "acme", Organization: "Acme", Rules: r}); err != nil {
		a.t.Fatal(err)
	}
}

// ofAcme is a repository of the organization, and what the host has of it.
func ofAcme(t *testing.T, name string) (repo, origin string) {
	t.Helper()
	repo = runner.NewRepo(t)
	origin = testrepo.Publish(t, repo)
	testrepo.Behind(t, repo, "git@github.com:acme/"+name+".git", origin, testrepo.Write)
	return repo, origin
}

// TestRules_HowWorkLands takes the way of the organization in its repositories, whatever was
// chosen, and the chosen one everywhere else.
func TestRules_HowWorkLands(t *testing.T) {
	t.Parallel()
	team := joins(t)
	repo, origin := ofAcme(t, "tally")
	own := runner.NewRepo(t)
	ownOrigin := testrepo.Publish(t, own)
	h := &host{t: t, origins: map[string]string{repo: origin, own: ownOrigin}}
	b := serverIn(t, shipsFrom(t, push, repo, own), nil, h.serve, team.serve)

	task := b.addWork("work.txt", "work")
	commit(t, task.WorktreePaths[own], "own.txt", "work")
	team.says(rules.Rules{Land: rules.ByPull}) // while an agent could be at work
	if got := b.land(task); got.Status != store.TaskStatusWaiting || !got.WaitsForHost() {
		t.Fatalf("status %q, landing %+v, want it to wait for its pull request", got.Status, got.Landing)
	}
	if n := len(h.proposed()); n != 1 {
		t.Fatalf("%d pull requests were opened", n)
	}
	if on := history(t, origin, "main"); len(on) != 1 {
		t.Errorf("the work was pushed past the pull request: %v", on)
	}
	if on := strings.Join(history(t, ownOrigin, "main"), ","); on != "start,change own.txt" {
		t.Errorf("a repository of nobody else has %s", on)
	}

	b.choose(pull)
	team.says(rules.Rules{Land: rules.ByPush})
	other := b.addWork("more.txt", "work")
	commit(t, other.WorktreePaths[repo], "more.txt", "more")
	b.land(other)
	if on := strings.Join(history(t, origin, "main"), ","); on != "start,change more.txt,change more.txt" {
		t.Errorf("the host has %s, want what was to be pushed", on)
	}
}

// TestRules_WherePullRequestsCannotBe says who can change that, which the settings of the
// workspace cannot when a rule asks for one.
func TestRules_WherePullRequestsCannotBe(t *testing.T) {
	t.Parallel()
	team := joins(t)
	team.says(rules.Rules{Land: rules.ByPull})
	repo, _ := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, push, repo), nil, team.serve)
	wantStop(t, b.land(b.addWork("work.txt", "work")), store.ProblemHost, "An owner of Acme can exclude it")
}

// TestRules_OnlyTheMainBranch leaves work alone that belongs on another branch, work that
// stays here, and work with an exception.
func TestRules_OnlyTheMainBranch(t *testing.T) {
	t.Parallel()
	team := joins(t)
	team.says(rules.Rules{Land: rules.ByMerger})
	repo, _ := ofAcme(t, "tally")
	git(t, repo, "branch", "mine")
	git(t, repo, "branch", "trunk")
	git(t, repo, "branch", "-q", "--set-upstream-to=origin/main", "trunk")
	excused := []rules.Exception{{Rule: rules.RuleLand, What: "a pull request that somebody merges", Reason: "the host is down"}}
	for name, tc := range map[string]struct {
		chosen shipchoice.Land
		target string
		except []rules.Exception
		want   shipchoice.Land
	}{
		"a push":                               {chosen: shipchoice.LandPush, target: "main", want: shipchoice.LandPull},
		"a pull request that merges itself":    {chosen: shipchoice.LandPullAuto, target: "main", want: shipchoice.LandPull},
		"another branch":                       {chosen: shipchoice.LandPush, target: "mine", want: shipchoice.LandPush},
		"one that is the main one at the host": {chosen: shipchoice.LandPush, target: "trunk", want: shipchoice.LandPull},
		"this computer only":                   {chosen: shipchoice.LandHere, target: "main", want: shipchoice.LandHere},
		"an exception":                         {chosen: shipchoice.LandPush, target: "main", except: excused, want: shipchoice.LandPush},
	} {
		t.Run(name, func(t *testing.T) {
			dir := shipsFrom(t, shipchoice.Shipping{Land: tc.chosen}, repo)
			b := serverIn(t, dir, nil)
			all, err := b.cfg.WorkspaceManager.ListWorkspaces(nil)
			if err != nil {
				t.Fatal(err)
			}
			task := &store.Task{Targets: map[string]string{repo: tc.target}, Exceptions: tc.except}
			if got := runner.LandsBy(t.Context(), team.book, all[0], task, repo); got != tc.want {
				t.Errorf("work lands by %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRules_WhoLooksBefore stops work that nobody has looked at who has to.
func TestRules_WhoLooksBefore(t *testing.T) {
	t.Parallel()
	team := joins(t)
	repo, origin := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, push, repo), nil, team.serve)
	task := b.addWork("db/a.sql", "create table a;")
	reviewed := func(open int) {
		t.Helper()
		if err := b.store.UpdateTaskReview(t.Context(), b.task(task), open, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	automation := store.Acceptance{By: store.TriggerAutoSubmit}
	const text = "Acme requires a review by an agent before the merge. Start a review, then accept the work again."

	team.says(rules.Rules{Review: rules.ByAgent})
	wantStop(t, b.land(task), store.ProblemReview, text)
	reviewed(1)
	wantStop(t, b.acceptAs(task, automation), store.ProblemReview, text)
	reviewed(0)

	team.says(rules.Rules{Review: rules.ByAgent, LookAt: []string{"db/"}, Recorded: true})
	wantStop(t, b.acceptAs(task, automation), store.ProblemLook, "db/a.sql")
	if on := history(t, origin, "main"); len(on) != 1 {
		t.Fatalf("work has landed that nobody has looked at: %v", on)
	}
	reviewed(1) // a person can accept what agents have found something in
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	if last := said(t, origin, "main"); !strings.HasSuffix(last[0], "\nAccepted-by: Test\nReviewed: by agents, 1 finding\nLooked-at: db/a.sql") {
		t.Errorf("the commit says\n%s", last[0])
	}
}

// TestRules_AnExceptionIsInTheCommit also where no record is kept.
func TestRules_AnExceptionIsInTheCommit(t *testing.T) {
	t.Parallel()
	team := joins(t)
	team.says(rules.Rules{Land: rules.ByPull, Review: rules.ByAgent})
	repo, origin := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, push, repo), nil, team.serve)
	task := b.addWork("work.txt", "work")
	for _, e := range []rules.Exception{{Rule: rules.RuleLand, What: "landed by a push", Reason: "the site is down"}, {Rule: rules.RuleReview, What: "not reviewed by agents", Reason: "one word"}} {
		if err := b.store.AddException(t.Context(), task.ID, e); err != nil {
			t.Fatal(err)
		}
	}
	got := b.land(task)
	wantDone(t, got)
	if last := said(t, origin, "main"); len(last) != 1 || !strings.HasSuffix(last[0], "\nAccepted-by: Test\nException: landed by a push (the site is down)\nException: not reviewed by agents (one word)") {
		t.Errorf("the commits say\n%s", last)
	}
	b.say(got, "more")
	b.settle()
	if again := b.task(task); len(again.Exceptions) != 0 {
		t.Errorf("the exceptions count for the next work too: %+v", again.Exceptions)
	}
}

// TestRules_WhoseModelsReadTheCode runs all agents of a task on an account that may, and
// says so.
func TestRules_WhoseModelsReadTheCode(t *testing.T) {
	t.Parallel()
	team := joins(t)
	repo, _ := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, pull, repo), nil, team.serve)
	b.follow(taskRules(says("done")))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{ModelOverride: "sonnet"}))

	team.says(rules.Rules{Accounts: []account.ID{account.OpenAI}})
	b.follow(taskRules(codexSays("done"), codexSays("done")))
	task = b.tell(task, "more")
	task = b.tell(task, "and more")
	if got := b.ranOn(); got != "claude sonnet, codex, codex" {
		t.Errorf("the task ran on %q", got)
	}
	if slices.Contains(b.taskLaunches()[1].Args, "resume") {
		t.Error("the agent of another account goes on in a session that it does not know")
	}
	const note = "Claude was chosen, but in Acme it may not read this code. OpenAI does the work."
	if notes := b.events(task, store.EventTypeSystem); strings.Count(notes, note) != 1 {
		t.Errorf("the timeline does not say once who works:\n%s", notes)
	}

	launched := len(b.launches())
	if _, err := b.Review(t.Context(), runner.ReviewTurn{On: harness.Claude, Session: "s", Dir: repo, Folders: []string{repo}, Prompt: "look"}); err == nil || !strings.Contains(err.Error(), "Claude may not be used") {
		t.Errorf("a session of Claude goes on in a review: %v", err)
	}
	if n := len(b.launches()); n != launched {
		t.Error("an agent was started that may not read the code")
	}
	if on, err := b.Computer(repo).For(harness.Choice{Model: "sonnet"}, harness.Need{}); err != nil || on.Harness != harness.Codex {
		t.Errorf("work in the repository runs on %+v: %v", on, err)
	}
	if on, err := b.Computer(t.TempDir()).For(harness.Choice{Model: "sonnet"}, harness.Need{}); err != nil || on.Harness != harness.Claude {
		t.Errorf("work elsewhere runs on %+v: %v", on, err)
	}
}

// TestRules_WhatAMonthCosts counts what agents do in the repositories of the organization, and
// nothing else.
func TestRules_WhatAMonthCosts(t *testing.T) {
	t.Parallel()
	team := joins(t)
	team.says(rules.Rules{})
	own := serverIn(t, shipsFrom(t, push, runner.NewRepo(t)), nil, team.serve)
	own.follow(taskRules(says("done")))
	own.run(own.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if got := team.book.Report("computer", "").Spent; len(got) != 0 {
		t.Errorf("work for nobody else counts: %+v", got)
	}

	repo, _ := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, push, repo), nil, team.serve)
	b.follow(taskRules(says("done")))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if got := team.book.Report("computer", "").Spent; len(got) != 1 || got[0].USD != task.Usage.CostUSD || got[0].USD == 0 || got[0].Tokens != int64(task.Usage.AllTokens()) || got[0].Unpriced != 0 {
		t.Errorf("the month has %+v, and the task %+v", got, task.Usage)
	}
}
