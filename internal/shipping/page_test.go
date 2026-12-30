// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping"
)

func task(title string) shipping.TaskName { return shipping.TaskName{ID: uuid.New(), Title: title} }

// commits makes a line of commits from their hashes, the newest first.
func commits(line string) []release.Commit {
	hashes := strings.Fields(line)
	list := make([]release.Commit, len(hashes))
	for i, hash := range hashes {
		list[i] = release.Commit{Hash: hash, Subject: "subject of " + hash}
		if i+1 < len(hashes) {
			list[i].Parents = []string{hashes[i+1]}
		}
	}
	return list
}

func one(t *testing.T, s shipping.Source, work ...shipping.Work) shipping.Repository {
	t.Helper()
	page := shipping.Build([]shipping.Source{s}, work)
	if len(page.Repositories) != 1 {
		t.Fatalf("page = %+v", page)
	}
	return page.Repositories[0]
}

func titles(changes []shipping.Change) string {
	var all []string
	for _, c := range changes {
		all = append(all, c.Title+"@"+c.Commit)
	}
	return strings.Join(all, ", ")
}

func TestCommitsAreShownAsTheirTask(t *testing.T) {
	logo, menus := task("New logo"), task("Smaller menus")
	r := one(t, shipping.Source{Tags: true, Command: "make release", Sent: "f", History: release.History{
		Waiting: commits("f e d c b"), WaitingTotal: 5, Next: []string{"v0.7.1"},
		Releases: []release.Release{{Tag: "v0.7.0", Commits: commits("a9 a8 a7")}},
	}},
		// The logo has three commits, and one of a person came after it.
		shipping.Work{Task: logo, Base: "b", Tip: "e"},
		shipping.Work{Task: menus, Base: "a7", Tip: "a9"},
	)
	if got := titles(r.Waiting); got != "subject of f@f, New logo@e, subject of b@b" {
		t.Errorf("waiting: %s", got)
	}
	if r.WaitingTotal != 5 || r.Releases[0].Tasks != 1 {
		t.Errorf("%d commits wait, %d tasks were released", r.WaitingTotal, r.Releases[0].Tasks)
	}
	if fmt.Sprint(r.Next) != "[v0.7.1]" || r.Command != "make release" {
		t.Errorf("next is one of %v by %q", r.Next, r.Command)
	}
	if other := one(t, shipping.Source{History: release.History{Waiting: commits("f"), Next: []string{"v0.7.1"}}}); len(other.Next) != 0 {
		t.Errorf("no release is made from here, and %v is offered", other.Next)
	}
	if r.Releasable != "f" {
		t.Errorf("without checks, %q can be released", r.Releasable)
	}
}

func TestATaskThatLandedTwiceIsOneTask(t *testing.T) {
	logo := task("New logo")
	r := one(t, shipping.Source{Sent: "e", History: release.History{
		Waiting: commits("e d c b"), WaitingTotal: 4,
		Releases: []release.Release{{Tag: "v0.7.0", Commits: commits("e d c b")}},
	}},
		shipping.Work{Task: logo, Base: "d", Tip: "e"}, shipping.Work{Task: logo, Base: "b", Tip: "c"})
	if got := titles(r.Waiting); got != "New logo@e, subject of d@d, New logo@c, subject of b@b" {
		t.Errorf("waiting: %s", got)
	}
	if r.Releases[0].Tasks != 1 {
		t.Errorf("%d tasks were released", r.Releases[0].Tasks)
	}
}

func TestAFailureNamesTheTasksThatCanBeTheReason(t *testing.T) {
	logo, menus, old := task("New logo"), task("Smaller menus"), task("Old")
	work := []shipping.Work{{Task: logo, Base: "c", Tip: "e"}, {Task: menus, Base: "b", Tip: "c"}, {Task: old, Base: "0", Tip: "a"}}
	source := func(checks string) shipping.Source {
		return shipping.Source{
			OnHost:  true,
			History: release.History{Waiting: commits("f e d c b a"), WaitingTotal: 6},
			Known:   shipping.Known{At: time.Now(), State: github.State{Commits: branch(checks)}},
		}
	}
	for _, c := range []struct {
		checks string
		tasks  []shipping.TaskName
		others bool
		first  string
	}{
		{"f:running e:failed d c:passed", []shipping.TaskName{logo}, false, "e"},
		{"f:running e d:failed c:passed", []shipping.TaskName{logo}, false, "d"},
		{"f:passed e:failed d c:passed", nil, false, ""},
		{"e:failed d:no_result c:no_result b:passed", []shipping.TaskName{logo, menus}, false, "e"},
		{"f:failed e:no_result d c:passed", []shipping.TaskName{logo}, true, "f"},
	} {
		r := one(t, source(c.checks), work...)
		if c.first == "" {
			if r.Failure != nil {
				t.Errorf("%s: %+v", c.checks, r.Failure)
			}
			continue
		}
		if r.Failure == nil || r.Failure.Commit != c.first || r.Failure.Subject != "subject of "+c.first ||
			fmt.Sprint(r.Failure.Tasks) != fmt.Sprint(c.tasks) || r.Failure.Others != c.others {
			t.Errorf("%s: %+v, want %v, others %v", c.checks, r.Failure, c.tasks, c.others)
		}
	}
}

func TestOnlyACommitThatPassedCanBeReleased(t *testing.T) {
	for checks, want := range map[string]string{
		"c:passed b:passed a:passed":  "c",
		"c:failed b:passed a:passed":  "b",
		"c:failed b:failed a:passed":  "", // a was released
		"c:running b:running a":       "",
		"c b a":                       "c", // nothing is checked here
		"x:passed c:running b:failed": "",  // x is on the host and was not fetched yet
	} {
		r := one(t, shipping.Source{
			Sent:    "c",
			History: release.History{Waiting: commits("c b"), WaitingTotal: 2},
			Known:   shipping.Known{At: time.Now(), State: github.State{Commits: branch(checks)}},
		})
		if r.Releasable != want {
			t.Errorf("%s: %q can be released, want %q", checks, r.Releasable, want)
		}
	}
}

func TestTheClosestToTheBranchComesFirst(t *testing.T) {
	pull := func(id string, number int, change func(*github.Pull)) github.Pull {
		p := github.Pull{ID: id, Number: number, State: github.PullOpen}
		change(&p)
		return p
	}
	api := shipping.Source{Folder: "/api", Name: "api", OnHost: true, Known: shipping.Known{At: time.Now(), State: github.State{PullsTotal: 71, Pulls: []github.Pull{
		pull("review", 12, func(*github.Pull) {}),
		pull("ready", 9, func(p *github.Pull) { p.Ready = true }),
		pull("second", 7, func(p *github.Pull) { p.Queue = &github.Place{Position: 2} }),
		pull("bob", 14, func(p *github.Pull) { p.Author = "bob"; p.WaitsForMe = true }),
		pull("again", 13, func(*github.Pull) {}),
		{ID: "gone", Number: 3, State: github.PullMerged},
	}}}}
	web := shipping.Source{Folder: "/web", Name: "web", OnHost: true, Known: shipping.Known{At: time.Now(), State: github.State{PullsTotal: 1, Pulls: []github.Pull{
		pull("first", 5, func(p *github.Pull) { p.Queue = &github.Place{Position: 1} }),
	}}}}
	page := shipping.Build([]shipping.Source{api, web}, []shipping.Work{
		{Task: task("in line, 2nd"), Folder: "/api", Place: 2},
		{Task: task("in review"), Folder: "/api", PullID: "review"},
		{Task: task("in line, 1st"), Folder: "/web", Place: 1, Step: "check"},
		{Task: task("ready"), Folder: "/api", PullID: "ready"},
		{Task: task("changes for its pull request"), Folder: "/api", PullID: "again", Place: 3},
		{Task: task("queue, 2nd"), Folder: "/api", PullID: "second"},
		{Task: task("queue, 1st"), Folder: "/web", PullID: "first"},
		{Task: task("merged"), Folder: "/api", PullID: "gone", Tip: "x"},
		{Task: task("on the branch"), Folder: "/api", Tip: "y"},
	})
	var got []string
	for _, c := range page.Coming {
		got = append(got, c.Repository+": "+c.Task.Title)
	}
	want := []string{"web: queue, 1st", "api: queue, 2nd", "api: ready", "api: in review", "api: changes for its pull request", "web: in line, 1st", "api: in line, 2nd"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("order:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(page.Others) != 1 || page.Others[0].Pull.Author != "bob" || page.Others[0].Task != nil || page.OthersTotal != 67 {
		t.Errorf("others = %+v, %d in total", page.Others, page.OthersTotal)
	}
}

// What a pull request waits for decides whether it waits for this person: what others or the
// host do next is not their turn.
func TestAPullRequestWaitsForThePersonWhenTheirStepIsNext(t *testing.T) {
	ready := func(p *github.Pull) { p.Ready = true }
	behind := func(p *github.Pull) { p.Behind = true }
	for name, c := range map[string]struct {
		pull           func(*github.Pull)
		byTask, byBody bool // whether that of a task waits, and that of somebody else
	}{
		"nothing is missing":          {ready, true, false},
		"this person is to review it": {func(p *github.Pull) { p.WaitsForMe = true }, true, true},
		"its checks run":              {func(p *github.Pull) { p.Checks.Running = 1 }, false, false},
		"its checks failed": {func(p *github.Pull) {
			p.ID, p.Head, p.Checks = "p", "h1", github.Checks{State: github.CheckFailed, Failed: 1}
		}, true, false},
		"somebody else is to review it":   {func(p *github.Pull) { p.Review = github.ReviewNeeded }, false, false},
		"it is a draft":                   {func(p *github.Pull) { p.Ready, p.Draft = true, true }, false, false},
		"it is in the queue":              {func(p *github.Pull) { p.Ready, p.Queue = true, &github.Place{Position: 1} }, false, false},
		"it is behind":                    {behind, true, false},
		"it is behind, and checks run":    {func(p *github.Pull) { behind(p); p.Checks.Running = 1 }, false, false},
		"it is behind, without a review":  {func(p *github.Pull) { behind(p); p.Review = github.ReviewNeeded }, false, false},
		"it is behind, and is a draft":    {func(p *github.Pull) { behind(p); p.Draft = true }, false, false},
		"it is behind, and in the queue":  {func(p *github.Pull) { behind(p); p.Queue = &github.Place{Position: 1} }, false, false},
		"GitHub merges it when it can be": {func(p *github.Pull) { p.Auto = true }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := github.Pull{ID: "p", Number: 7, State: github.PullOpen, Branch: "b"}
			c.pull(&p)
			source := shipping.Source{Folder: "/api", Name: "api", OnHost: true, Known: shipping.Known{At: time.Now(), State: github.State{Pulls: []github.Pull{p}}}}
			page := shipping.Build([]shipping.Source{source}, []shipping.Work{{Task: task("a task"), Folder: "/api", PullID: "p", Waits: true}})
			if len(page.Coming) != 1 || page.Coming[0].Waits != c.byTask {
				t.Errorf("that of a task: %+v, want it to wait: %t", page.Coming, c.byTask)
			}
			page = shipping.Build([]shipping.Source{source}, nil)
			if len(page.Others) != 1 || page.Others[0].Waits != c.byBody {
				t.Errorf("that of somebody else: %+v, want it to wait: %t", page.Others, c.byBody)
			}
		})
	}
}

func TestAFailureWaitsUntilAnAgentRepairsIt(t *testing.T) {
	source := shipping.Source{
		OnHost: true, History: release.History{Waiting: commits("b a"), WaitingTotal: 2},
		Known: shipping.Known{At: time.Now(), State: github.State{Commits: branch("b:failed a:passed")}},
	}
	if f := one(t, source).Failure; f == nil || !f.Waits {
		t.Errorf("nobody repairs it: %+v", f)
	}
	failure, _ := shipping.Failing(source.Known.State.Commits)
	if f := one(t, source, shipping.Work{Task: task("Repair"), Told: []string{shipping.NewsOfFailure(failure)}}).Failure; f == nil || f.Repair == nil || f.Waits {
		t.Errorf("an agent repairs it: %+v", f)
	}
}

func TestTheReasonWhyAHostSaysNothing(t *testing.T) {
	for _, c := range []struct {
		err    error
		onHost bool
		want   shipping.HostProblem
	}{
		{nil, true, ""},
		{github.ErrNotConnected, false, ""}, // a plain git server is not a problem
		{github.ErrNotConnected, true, shipping.ProblemNotConnected},
		{github.ErrUnauthorized, true, shipping.ProblemEnded},
		{fmt.Errorf("read: %w", github.ErrNotFound), true, shipping.ProblemNoAccess},
		{&github.APIError{StatusCode: 429}, true, shipping.ProblemLimited},
		{fmt.Errorf("no route to host"), true, shipping.ProblemNoAnswer},
	} {
		if r := one(t, shipping.Source{OnHost: c.onHost, Known: shipping.Known{Err: c.err}}); r.Problem != c.want || r.KnownAt != nil {
			t.Errorf("%v: %+v", c.err, r)
		}
	}
}

func TestARepositoryThatGitCannotReadSaysSo(t *testing.T) {
	if r := one(t, shipping.Source{OnHost: true, Unread: true}); r.Problem != shipping.ProblemNotRead {
		t.Errorf("%+v", r)
	}
}

func TestAReleaseIsLiveWhereADeploymentRunsItsCommit(t *testing.T) {
	r := one(t, shipping.Source{
		History: release.History{Releases: []release.Release{{Tag: "v3", Commit: "c"}, {Tag: "v2", Commit: "b"}, {Tag: "v1", Commit: "a"}}},
		Known: shipping.Known{State: github.State{Deployments: []github.Deployment{
			{Environment: "staging", Commit: "c", Failed: true},
			{Environment: "production", Commit: "b", Active: true},
			{Environment: "production", Commit: "a", Active: true},
		}}},
	})
	var live []string
	for _, out := range r.Releases {
		if out.Live {
			live = append(live, out.Tag)
		}
	}
	if fmt.Sprint(live) != "[v2]" {
		t.Errorf("%v are live, want v2 alone", live)
	}
}

func TestEachEnvironmentShowsItsLastDeployment(t *testing.T) {
	r := one(t, shipping.Source{Known: shipping.Known{State: github.State{Deployments: []github.Deployment{
		{Environment: "production", Commit: "c", Waits: true},
		{Environment: "staging", Commit: "c", Active: true},
		{Environment: "production", Commit: "b", Active: true},
		{Environment: "preview", Commit: "a", Failed: true},
	}}}})
	var got []string
	for _, d := range r.Deployed {
		got = append(got, fmt.Sprintf("%s %s %s %v", d.Environment, d.Commit, d.State, d.Waits))
	}
	if want := "production c running true, staging c passed false, preview a failed false"; strings.Join(got, ", ") != want {
		t.Errorf("deployed: %s, want %s", strings.Join(got, ", "), want)
	}
}
