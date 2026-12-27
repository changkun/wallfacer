// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// aTeam is the organization that a server has joined, whose rules a test changes.
type aTeam struct {
	*api
	book  *rules.Book
	about string // the repository that the rules are about
}

// follows has a server follow the rules of an organization about the repository in folder.
func (a *api) follows(t *testing.T, folder string) *aTeam {
	t.Helper()
	book, err := rules.Open(filepath.Join(t.TempDir(), "rules.json"), func() string { return "computer" })
	must(t, err)
	a.h.SetRules(book)
	return &aTeam{a, book, coordinator.RepoKey(folder)}
}

// atHost is a repository with a remote that has a name.
func atHost(t *testing.T) (repo string) {
	t.Helper()
	repo, origin := newClone(t)
	testrepo.Behind(t, repo, "git@github.com:acme/tally.git", origin, testrepo.Write)
	return repo
}

// says gives the server other rules, as a server of the team does.
func (a *aTeam) says(t *testing.T, r rules.Rules) { a.saysTo(t, false, r) }

func (a *aTeam) saysTo(t *testing.T, owner bool, r rules.Rules) {
	t.Helper()
	r.Repositories = []string{a.about}
	_, err := a.book.Take("computer", rules.Given{Organization: "Acme", Owner: owner, Rules: r})
	must(t, err)
	a.h.RulesChanged(t.Context())
}

func wantRule(t *testing.T, rec *httptest.ResponseRecorder, code string, rule rules.Rule) {
	t.Helper()
	wantReply(t, rec, http.StatusConflict, code)
	details := decode[struct {
		Error struct {
			Details struct {
				Rule         rules.Rule `json:"rule"`
				Organization string     `json:"organization"`
			} `json:"details"`
		} `json:"error"`
	}](t, rec).Error.Details
	if details.Rule != rule || details.Organization != "Acme" {
		t.Errorf("the answer names %+v, want the rule %q of Acme", details, rule)
	}
}

// TestRules_WhatTheSwitchesDo goes through the steps of the rule. What a person has switched
// on stays, and works again without the rule.
func TestRules_WhatTheSwitchesDo(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	backlog := a.seed(t, store.TaskStatusBacklog, "")
	untested := a.seedWith(t, store.TaskStatusWaiting, "", repo, addWorktree(t, repo, "task/untested"))
	good := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/good"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), good, false, "pass"))
	for _, step := range []struct {
		alone rules.Alone
		want  [3]store.TaskStatus // of the three tasks
	}{
		{rules.AloneNothing, [3]store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusWaiting, store.TaskStatusWaiting}},
		{rules.AloneStart, [3]store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusWaiting, store.TaskStatusWaiting}},
		{rules.AloneJudge, [3]store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusInProgress, store.TaskStatusWaiting}},
		{"", [3]store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusInProgress, store.TaskStatusCommitting}},
	} {
		a.says(t, rules.Rules{Alone: step.alone})
		a.switchOn(t, "autoimplement", "autotest", "autosubmit")
		if got := [3]store.TaskStatus{a.status(t, backlog), a.status(t, untested), a.status(t, good)}; got != step.want {
			t.Errorf("with %q the tasks are %v, want %v", step.alone, got, step.want)
		}
		if on := a.do(http.MethodGet, "", "").Body.String(); !strings.Contains(on, `"autoimplement":true,"autotest":true,"autosubmit":true`) {
			t.Errorf("a rule has changed what the person has chosen: %s", on)
		}
	}
}

// TestRules_WhatStartsWithoutASwitch waits for a person when nothing may start without one: a
// task with a date, a routine, another try, and the question of another task. All of them go
// on as soon as the rule is gone, and in another workspace of the server at once.
func TestRules_WhatStartsWithoutASwitch(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newManagedAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{Alone: rules.AloneNothing})
	must(t, os.WriteFile(a.env, []byte("WALLFACER_MAX_PARALLEL=10\n"), 0o600))
	own, err := a.m.Create("", []string{newRepo(t)}, nil)
	must(t, err)
	opened, leave, err := a.m.Open(own.ID)
	must(t, err)
	t.Cleanup(leave)

	ctx := t.Context()
	seed := func(s *store.Store) (tasks [3]uuid.UUID) {
		t.Helper()
		dated, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "at a date", ScheduledAt: new(time.Now().Add(-time.Minute))})
		must(t, err)
		crashed, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "has crashed"})
		must(t, err)
		must(t, s.ForceUpdateTaskStatus(ctx, crashed.ID, store.TaskStatusFailed))
		must(t, s.SetTaskFailureCategory(ctx, crashed.ID, store.FailureCategoryWorktree))
		asked, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "is asked"})
		must(t, err)
		must(t, s.UpdateTaskResult(ctx, asked.ID, "done", "sess-1", "end_turn", 1))
		must(t, s.ForceUpdateTaskStatus(ctx, asked.ID, store.TaskStatusWaiting))
		_, err = s.Post(ctx, asked.ID, store.Message{From: store.Sender{Kind: store.FromTask, Task: uuid.New()}, Text: "Which port?", Asks: true})
		must(t, err)
		routine, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "each hour", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: true})
		must(t, err)
		must(t, s.UpdateRoutineLastFiredAt(ctx, routine.ID, new(time.Now().Add(-2*time.Hour))))
		return [3]uuid.UUID{dated.ID, crashed.ID, asked.ID}
	}
	started := func(s *store.Store, tasks [3]uuid.UUID) (names []string) {
		for _, task := range s.ListTasks(ctx, false) {
			switch {
			case task.IsRoutine():
			case !slices.Contains(tasks[:], task.ID):
				names = append(names, "the routine")
			case task.Status == store.TaskStatusInProgress, task.AutoRetryCount > 0:
				names = append(names, task.Prompt)
			}
		}
		return names
	}
	ruled, free := seed(a.s), seed(opened.Store)
	a.automate(t)
	waittest.For(t, waitLimit, func() bool { return len(started(opened.Store, free)) == 4 })
	if got := started(a.s, ruled); len(got) > 0 {
		t.Errorf("%q started without a person", got)
	}
	a.says(t, rules.Rules{Alone: rules.AloneStart})
	waittest.For(t, waitLimit, func() bool { return len(started(a.s, ruled)) == 4 })
}

// TestRules_ARoutineGoesOn when the rule against it is gone, although no task has changed.
func TestRules_ARoutineGoesOn(t *testing.T) {
	waits(t, func(t *testing.T, a *api, _ func() []notice.Notice) {
		folder := a.folders(t)[0]
		testrepo.Init(t, folder)
		testrepo.AtHost(t, folder, "git@github.com:acme/tally.git", true)
		team := a.follows(t, folder)
		routine, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "each hour", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: true})
		must(t, err)
		for _, alone := range []rules.Alone{"", rules.AloneNothing, rules.AloneStart} {
			team.says(t, rules.Rules{Alone: alone})
			time.Sleep(aMoment)
			if next := a.task(t, routine.ID).RoutineNextRun; (next != nil) != (alone != rules.AloneNothing) {
				t.Errorf("with %q the routine runs next at %v", alone, next)
			}
		}
	})
}

// TestRules_WhatIsJudgedWithoutAPerson lets agents review, and bring work up to date, only
// when they may do more than start.
func TestRules_WhatIsJudgedWithoutAPerson(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	behind := addWorktree(t, repo, "task/behind")
	commitFile(t, repo, "new.txt", "new\n")
	git(t, repo, "push", "-q", "origin", "main")
	a := newAPI(t, repo).follows(t, repo)
	reviews := 0
	oneRoundReview(t, a.api, func(context.Context, string) (string, error) { reviews++; return noAttacks, nil })
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, behind)

	a.says(t, rules.Rules{Alone: rules.AloneStart})
	a.switchOn(t, "review")
	a.switchOn(t, "autosync")
	if reviews != 0 || a.r.wasSynced(id) {
		t.Errorf("the work was reviewed %d times, and brought up to date: %v", reviews, a.r.wasSynced(id))
	}
	a.says(t, rules.Rules{Alone: rules.AloneJudge})
	a.switchOn(t, "review")
	a.switchOn(t, "autosync")
	if reviews == 0 || !a.r.wasSynced(id) {
		t.Errorf("the work was reviewed %d times, and brought up to date: %v", reviews, a.r.wasSynced(id))
	}
}

// TestRules_WhatNeedsThePerson tells them when it is a rule that keeps a task from going on.
func TestRules_WhatNeedsThePerson(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rules   rules.Rules
		status  store.TaskStatus
		becomes func(ctx context.Context, s *store.Store, id uuid.UUID) error
		why     string
	}{
		"held": {
			status: store.TaskStatusInProgress,
			becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
				return s.Hold(ctx, id, store.Held{Rule: rules.RuleTask, Text: "It has cost too much."})
			},
			why: "It has cost too much.",
		},
		"not reviewed": {
			rules:  rules.Rules{Review: rules.ByAgent},
			status: store.TaskStatusWaiting,
			becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
				return s.UpdateTaskTestRun(ctx, id, false, "pass")
			},
			why: "The work is not reviewed yet",
		},
		"is asked by another task": {
			rules:  rules.Rules{Alone: rules.AloneNothing},
			status: store.TaskStatusWaiting,
			becomes: func(ctx context.Context, s *store.Store, id uuid.UUID) error {
				_, err := s.Post(ctx, id, store.Message{From: store.Sender{Kind: store.FromTask, Task: uuid.New()}, Text: "Which port?", Asks: true})
				return err
			},
			why: "The task waits for you",
		},
	} {
		t.Run(name, func(t *testing.T) {
			waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
				folder := a.folders(t)[0]
				testrepo.Init(t, folder)
				testrepo.AtHost(t, folder, "git@github.com:acme/tally.git", true)
				a.follows(t, folder).says(t, tc.rules)
				id := a.seedWith(t, tc.status, "sess-1", folder, addWorktree(t, folder, "task/x"))
				must(t, tc.becomes(t.Context(), a.s, id))
				time.Sleep(aMoment)
				if got := told(); len(got) != 1 || got[0].Text != tc.why+" · parser" {
					t.Errorf("the person is told %+v, want %q", got, tc.why)
				}
			})
		})
	}
}

// TestRules_ReviewBeforeTheWorkLands has a person, and the automation, wait for agents.
func TestRules_ReviewBeforeTheWorkLands(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{Review: rules.ByAgent})
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/x"))
	must(t, a.s.UpdateTaskTestRun(t.Context(), id, false, "pass"))
	a.switchOn(t, "autosubmit")
	wantRule(t, a.post(id, "/done", ""), "rule_review", rules.RuleReview)
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Fatalf("work that nobody has reviewed is %s", got)
	}

	must(t, a.s.UpdateTaskReview(t.Context(), id, 1, "", "a fault"))
	a.switchOn(t, "autosubmit")
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Fatalf("the automation has accepted work in which agents have found a fault: it is %s", got)
	}
	wantReply(t, a.post(id, "/done", ""), http.StatusOK, "ok")
}

// TestRules_WhoMergesAPullRequest merges nothing that nobody else has approved, by a button
// or by itself, nor what has to be merged by a person.
func TestRules_WhoMergesAPullRequest(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rules    rules.Rules
		chosen   shipchoice.Shipping
		approved bool
		auto     bool // whether somebody has asked GitHub to merge it when it is ready
		itself   int  // how many are merged by themselves
		button   string
	}{
		"nothing is said":                        {chosen: byItself, itself: 1},
		"another person has to":                  {rules: rules.Rules{Review: rules.ByPerson}, chosen: byItself, button: "rule_person"},
		"another person has, and it is asked":    {rules: rules.Rules{Review: rules.ByPerson}, chosen: byPull, approved: true, auto: true},
		"another person has to, and it is asked": {rules: rules.Rules{Review: rules.ByPerson}, chosen: byPull, auto: true, button: "rule_person"},
		"another person has":                     {rules: rules.Rules{Review: rules.ByPerson}, chosen: byItself, approved: true, itself: 1},
		"a person merges":                        {rules: rules.Rules{Land: rules.ByMerger}, chosen: byItself},
		"agents have to look":                    {rules: rules.Rules{Review: rules.ByAgent}, chosen: byItself, button: "rule_review"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, tc.chosen)
			team := f.follows(t, f.repo)
			team.says(t, tc.rules)
			f.inPull(t, true)
			f.pulls[0]["mergeStateStatus"] = "CLEAN"
			if tc.approved {
				f.pulls[0]["reviewDecision"] = "APPROVED"
			}
			if tc.auto {
				f.pulls[0]["autoMergeRequest"] = map[string]any{"enabledAt": "2026-01-01T00:00:00Z"}
			}
			f.letMerge()
			f.look(t)
			if len(f.merges) != tc.itself {
				t.Fatalf("GitHub was asked to merge %q by itself", f.merges)
			}
			rec := f.do(http.MethodPost, "/shipping/merge", toJSON(t, map[string]any{"folder": f.repo, "number": 8, "head": "h8", "way": "now"}))
			if tc.button != "" {
				wantRule(t, rec, tc.button, rules.RuleReview)
			} else {
				wantReply(t, rec, http.StatusOK, "ok")
			}
		})
	}
}

// TestRules_WhatAMemberDoesByHand has only an owner make a release, and the button that
// pushes follow the rule about the way of work.
func TestRules_WhatAMemberDoesByHand(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	team := f.follows(t, f.repo)
	head := git(t, f.repo, "rev-parse", "HEAD")
	release := func() *httptest.ResponseRecorder {
		return f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: head, Version: "v1.0.0"}))
	}
	team.says(t, rules.Rules{OwnersRelease: true})
	wantRule(t, release(), "rule_release", rules.RuleRelease)
	team.saysTo(t, true, rules.Rules{OwnersRelease: true})
	wantReply(t, release(), http.StatusOK, "v1.0.0")

	commitFile(t, f.repo, "more.txt", "more\n")
	push := func() *httptest.ResponseRecorder {
		return f.do(http.MethodPost, "/git/push", toJSON(t, map[string]string{"workspace": f.repo}))
	}
	team.says(t, rules.Rules{Land: rules.ByPull})
	wantRule(t, push(), "rule_land", rules.RuleLand)
	if git(t, f.origin, "rev-parse", "main") != head {
		t.Error("the branch was pushed")
	}
	team.says(t, rules.Rules{})
	wantReply(t, push(), http.StatusOK, "")
}

// TestRules_AHeldTask says whose rule holds it, to the person who would have it go on.
func TestRules_AHeldTask(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	a.says(t, rules.Rules{TaskCost: 1})
	id := a.seed(t, store.TaskStatusInProgress, "sess-1")
	must(t, a.s.Hold(t.Context(), id, store.Held{Rule: rules.RuleTask, Text: "It has cost too much."}))
	rec := a.post(id, "/resume", "")
	wantRule(t, rec, "rule_held", rules.RuleTask)
	wantReply(t, rec, http.StatusConflict, "It has cost too much.")
}

// TestRules_AreOnTheStream tells the console what holds for its workspace, and when that
// changes.
func TestRules_AreOnTheStream(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	team := f.follows(t, f.repo)
	c := f.api.connect(t, "", "")
	next := func(want string) {
		t.Helper()
		select {
		case got := <-c.rules:
			if want == "null" && got != want || !strings.Contains(got, want) {
				t.Errorf("the stream says %s, want %s", got, want)
			}
		case <-time.After(waitLimit):
			t.Fatalf("the stream says nothing, want %s", want)
		}
	}
	next("null")
	team.says(t, rules.Rules{Land: rules.ByMerger, Accounts: []harness.Account{harness.AccountClaude}})
	next(`"organization":"Acme","owner":false`)
	team.saysTo(t, true, rules.Rules{Land: rules.ByMerger})
	next(`"lands":{` + toJSON(t, f.repo) + `:"pull"},"idle":[]`)
	team.says(t, rules.Rules{Alone: rules.AloneStart})
	next(`"idle":["autosubmit","autosync","autotest","review"]`)
	team.says(t, rules.Rules{Alone: rules.AloneNothing})
	next(`"idle":["autoimplement","autosubmit","autosync","autotest","repair","review","revise"]`)
	team.about = "github.com/acme/other"
	team.says(t, rules.Rules{Land: rules.ByMerger})
	next("null")
}

func TestRules_WhatTheHostHolds(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byItself)
	team := f.follows(t, f.repo)
	holds := func(want string) {
		t.Helper()
		if rec := f.do(http.MethodGet, "/rules/holders", ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"holders":`+want+`}` {
			t.Errorf("%d %s, want %s", rec.Code, rec.Body, want)
		}
	}
	says := func(repository string) {
		f.answers = map[string]any{"repository": map[string]any{"data": map[string]any{"repository": jsontext.Value(repository)}}}
	}
	all := rules.Rules{Land: rules.ByMerger, Review: rules.ByPerson, OwnersRelease: true, Alone: rules.AloneNothing, TaskCost: 5}
	const tags = `"rulesets":{"nodes":[{"enforcement":"ACTIVE","conditions":{"refName":{"include":["refs/tags/v*"],"exclude":[]}},"rules":{"nodes":[{}]}}]}`
	const approved = `"ref":{"rules":{"nodes":[{"type":"PULL_REQUEST","parameters":{"requiredApprovingReviewCount":1}}]}}`

	holds(`{}`)
	team.says(t, all)
	says(`{` + approved + `,` + tags + `}`)
	holds(`{"land":"host","release":"host","review":"host"}`)
	says(`{"autoMergeAllowed":true,` + approved + `}`)
	holds(`{"land":"wallfacer","release":"unknown","review":"host"}`)
	team.says(t, rules.Rules{Land: rules.ByPull})
	holds(`{"land":"host"}`)
	// Nothing that a host has keeps anybody from a pull request.
	team.says(t, rules.Rules{Land: rules.ByPush, Review: rules.ByAgent})
	before := len(f.sent)
	holds(`{}`)
	if len(f.sent) != before {
		t.Error("the host was asked for rules that it cannot hold")
	}
	team.says(t, all)
	says(`{` + approved + `,` + tags + `}`)
	holds(`{"land":"host","release":"host","review":"host"}`)
	// Another repository of theirs is on a host that cannot be asked.
	other := atHost(t)
	_, err := f.m.Update(f.ws, func(ws *workspace.Workspace) { ws.Folders = append(ws.Folders, other) })
	must(t, err)
	_, err = team.book.Take("computer", rules.Given{Rules: rules.Rules{Repositories: []string{team.about, "github.com/acme/tally"}, Land: rules.ByPull}})
	must(t, err)
	holds(`{"land":"unknown"}`)
	says(`{"ref":{"rules":{"nodes":[]}},` + tags + `}`)
	holds(`{"land":"wallfacer"}`)
}
