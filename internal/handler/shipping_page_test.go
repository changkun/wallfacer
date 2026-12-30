// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// shippingFixture is a server with a repository that comes from a fake GitHub. The
// remote is a bare repository that the fake GitHub hands out.
type shippingFixture struct {
	*api
	gh           *githubtest.Server
	repo, origin string
	// checks has the state of a commit that GitHub answers with, by its hash, and
	// pulls are the open pull requests.
	checks  map[string]string
	pulls   []map[string]any
	history []string       // the last commits of the branch at the remote, the newest first
	queue   map[string]any // of the branch, nil without one
	auto    bool           // whether the repository lets GitHub merge
	deploys []map[string]any
	asked   int    // how often GitHub was asked for the state of the branch
	onAsked func() // when set, happens while it answers
	// answers are those to other questions, by their first field.
	answers map[string]any
	sent    []map[string]any // with the variables of those questions
	merges  []string         // what GitHub was asked to merge, how, and up to which commit
}

func newShippingFixture(t *testing.T, choice shipchoice.Shipping) *shippingFixture {
	t.Helper()
	f := &shippingFixture{gh: githubtest.New(t), checks: map[string]string{}}
	f.repo, f.origin = newClone(t)
	// git reads the remote from GitHub's address, as after a clone, and writes to
	// the folder behind it.
	must(t, os.WriteFile(filepath.Join(f.origin, "hooks", "post-update"), []byte("#!/bin/sh\nexec git update-server-info\n"), 0o755))
	git(t, f.origin, "update-server-info")
	f.gh.Handle("/o/r.git/", http.StripPrefix("/o/r.git/", http.FileServer(http.Dir(f.origin))).ServeHTTP)
	address := f.gh.URL + "/o/r.git"
	testrepo.Configure(t, f.repo, "remote.origin.url", address, "url."+f.origin+".pushInsteadOf", address)
	f.gh.Graph(func(field, _ string, vars map[string]any) any {
		if field == "viewer" {
			f.asked++
			if f.onAsked != nil {
				f.onAsked()
			}
			return f.state(t, vars["asked"].([]any))
		}
		f.sent = append(f.sent, vars)
		if vars["head"] != nil {
			f.merges = append(f.merges, fmt.Sprint(field, " ", vars["id"], " ", vars["head"]))
		}
		return f.answers[field]
	})

	f.api = newManagedAPI(t, f.repo)
	f.repo = f.folders(t)[0]
	f.choose(t, choice)
	f.connect("me")
	return f
}

func (f *shippingFixture) connect(login string) {
	kept := &githubtest.Kept{}
	if login != "" {
		kept = f.gh.Connected(login)
	}
	f.h.SetGitHub(github.NewConnection(func() github.App { return f.gh.App }, kept))
}

func (f *shippingFixture) choose(t *testing.T, choice shipchoice.Shipping) {
	t.Helper()
	_, err := f.m.Update(f.ws, func(ws *workspace.Workspace) error { ws.Shipping = choice; return nil })
	must(t, err)
}

// state is what GitHub says about the branch: its commits are those of the remote.
// asked are the IDs of the pull requests that are wanted with their reviews.
func (f *shippingFixture) state(t *testing.T, asked []any) any {
	var commits []map[string]any
	at := testrepo.Tip(t, f.origin, "main")
	if f.history == nil || f.history[0] != at {
		f.history = strings.Fields(git(t, f.origin, "log", "--format=%H", "--max-count=20", at))
	}
	for _, hash := range f.history {
		commit := map[string]any{"oid": hash}
		if state := f.checks[hash]; state != "" {
			commit["statusCheckRollup"] = map[string]any{"contexts": map[string]any{
				"checkRunCountsByState": []map[string]any{{"state": state, "count": 1}},
			}}
		}
		commits = append(commits, commit)
	}
	var pulls []map[string]any // without the reviews, which only those have that are asked for
	for _, pull := range f.pulls {
		pull = maps.Clone(pull)
		delete(pull, "reviews")
		pulls = append(pulls, pull)
	}
	return map[string]any{"data": map[string]any{
		"asked":  slices.DeleteFunc(slices.Clone(f.pulls), func(p map[string]any) bool { return !slices.Contains(asked, p["id"]) }),
		"viewer": map[string]any{"login": "me"},
		"repository": map[string]any{
			"autoMergeAllowed": f.auto,
			"mergeQueue":       f.queue,
			"deployments":      map[string]any{"nodes": f.deploys},
			"ref":              map[string]any{"target": map[string]any{"history": map[string]any{"nodes": commits}}},
			"pullRequests":     map[string]any{"totalCount": len(pulls), "nodes": pulls},
		},
	}}
}

// commit adds a commit that is on the remote as well, and returns its hash.
func (f *shippingFixture) commit(t *testing.T, name string) string {
	t.Helper()
	setIdentity(t, f.repo)
	commitFile(t, f.repo, name, name)
	git(t, f.repo, "push", "-q", "origin", "main")
	return testrepo.Tip(t, f.repo, "HEAD")
}

// commitAs pushes a commit with this message.
func (f *shippingFixture) commitAs(t *testing.T, message string) string {
	t.Helper()
	setIdentity(t, f.repo)
	git(t, f.repo, "commit", "-q", "--allow-empty", "-m", message)
	git(t, f.repo, "push", "-q", "origin", "main")
	return testrepo.Tip(t, f.repo, "HEAD")
}

func (f *shippingFixture) page(t *testing.T) shipping.Page {
	t.Helper()
	rec := f.do(http.MethodGet, "/shipping", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[shipping.Page](t, rec)
}

// only returns the one repository of the page.
func (f *shippingFixture) only(t *testing.T) shipping.Repository {
	t.Helper()
	page := f.page(t)
	if len(page.Repositories) != 1 {
		t.Fatalf("the page has the repositories %+v", page.Repositories)
	}
	return page.Repositories[0]
}

var byTag = shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag}

func TestShippingPage_WhatATaskDidIsOnTheBranchAndNotReleased(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	git(t, f.repo, "tag", "v0.1.0")
	before := testrepo.Tip(t, f.repo, "HEAD")
	first, second := f.commit(t, "a.txt"), f.commit(t, "b.txt")
	last := f.commit(t, "by-hand.txt")
	f.checks = map[string]string{second: "SUCCESS", last: "FAILURE"}

	id := f.seed(t, store.TaskStatusDone, "")
	ctx := context.Background()
	must(t, f.s.UpdateTaskTitle(ctx, id, "Read numbers"))
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{f.repo: before}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, id, map[string]string{f.repo: second}))
	reports, err := f.s.Projects().Create("Reports", "")
	must(t, err)
	must(t, f.s.MoveToProject(ctx, id, reports.ID))

	r := f.only(t)
	if len(r.Waiting) == 2 && r.Waiting[1].Task != nil && r.Waiting[1].Task.Project != reports.ID {
		t.Errorf("the work is of the project %q, want %q", r.Waiting[1].Task.Project, reports.ID)
	}
	if r.Name != filepath.Base(f.repo) || r.Branch != "main" || r.URL != f.gh.URL+"/o/r" || r.Problem != "" || r.KnownAt == nil {
		t.Errorf("repository = %+v", r)
	}
	if len(r.Waiting) != 2 || r.Waiting[0].Commit != last || r.Waiting[0].Task != nil ||
		r.Waiting[1].Title != "Read numbers" || r.Waiting[1].Task == nil || r.Waiting[1].Task.ID != id || r.WaitingTotal != 3 {
		t.Errorf("waiting = %+v, %d commits", r.Waiting, r.WaitingTotal)
	}
	if r.Checks != github.CheckFailed || r.Failure == nil || r.Failure.Commit != last || !r.Failure.Others {
		t.Errorf("checks %q, failure %+v", r.Checks, r.Failure)
	}
	if !r.ByTag || !slices.Equal(r.Next, []string{"v0.1.1", "v0.2.0", "v1.0.0"}) || r.Releasable != second {
		t.Errorf("next %v, releasable %q, want %q after %q", r.Next, r.Releasable, second, first)
	}
}

func TestShippingPage_ATaskWithAPullRequestIsOnItsWay(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, addWorktree(t, f.repo, "task/x"))
	pull := func(number int, branch string, fork bool) map[string]any {
		return map[string]any{
			"id": fmt.Sprint(number), "number": number, "title": branch, "state": "OPEN", "headRefName": branch,
			"isCrossRepository": fork, "author": map[string]any{"login": "me"},
		}
	}
	f.pulls = []map[string]any{pull(8, "task/x", false), pull(9, "typo", false), pull(10, "task/x", true)}
	page := f.page(t)
	if len(page.Coming) != 1 || page.Coming[0].Task.ID != id || page.Coming[0].Pull == nil || page.Coming[0].Pull.Number != 8 {
		t.Errorf("coming = %+v", page.Coming)
	}
	// The branch of a fork can have the name of a task's branch by chance.
	if len(page.Others) != 2 || page.Others[0].Pull.Number != 9 || page.Others[1].Pull.Number != 10 || page.OthersTotal != 2 {
		t.Errorf("others = %+v of %d", page.Others, page.OthersTotal)
	}
}

// Only a task that waits for the host brings its pull request up to date with a
// sync: before the work was accepted, its worktree is all that changes.
func TestShippingPage_APullRequestThatIsBehind(t *testing.T) {
	t.Parallel()
	for _, accepted := range []bool{true, false} {
		f := newShippingFixture(t, byPull)
		f.inPull(t, accepted)
		if p := f.page(t).Coming[0].Pull; p.Behind || p.Update {
			t.Errorf("accepted %v, up to date: %+v", accepted, p)
		}
		f.become("mergeStateStatus", "BEHIND")
		if p := f.page(t).Coming[0].Pull; !p.Behind || p.Update != accepted {
			t.Errorf("accepted %v, behind: %+v", accepted, p)
		}
	}
}

// Accepted work that is not on its branch yet has its place in the line, and the
// step that it is at.
func TestShippingPage_WorkInTheLine(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, t.TempDir())
	must(t, f.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
	must(t, f.s.SetPlaces(t.Context(), id, map[string]store.LandingIn{f.repo: {Place: 2}}))
	must(t, f.s.SetLandingStep(t.Context(), id, store.StepCheck))
	if got := f.page(t).Coming; len(got) != 1 || got[0].Task.ID != id || got[0].Place != 2 || got[0].Step != store.StepCheck {
		t.Errorf("on its way is %+v, want the task as the second", got)
	}
}

func TestShippingPage_TasksOfAnotherPersonAreHidden(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	ctx := context.Background()
	task, err := f.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice", OrgID: "acme"})
	must(t, err)
	must(t, f.s.UpdateTaskCommitHashes(ctx, task.ID, map[string]string{f.repo: testrepo.Tip(t, f.repo, "HEAD")}))
	for person, want := range map[string]string{"alice": "a secret plan", "bob": "init"} {
		f.signIn(t, person, map[string]string{"alice": "acme", "bob": "globex"}[person])
		more := decode[shipping.MoreChanges](t, f.do(http.MethodGet, "/shipping/changes?"+url.Values{"folder": {f.repo}}.Encode(), ""))
		for _, seen := range [][]shipping.Change{f.only(t).Waiting, more.Changes} {
			if len(seen) != 1 || seen[0].Title != want || (seen[0].Task != nil) != (person == "alice") {
				t.Errorf("%s sees %+v", person, seen)
			}
		}
		if draft := f.draft(t, testrepo.Tip(t, f.repo, "HEAD")); draft.Notes != "- "+want {
			t.Errorf("%s begins a release with the notes %q", person, draft.Notes)
		}
	}
}

func TestShippingPage_FetchesWhatSomebodyElsePushed(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	other := filepath.Join(t.TempDir(), "other")
	git(t, f.origin, "clone", "-q", f.origin, other)
	setIdentity(t, other)
	commitFile(t, other, "theirs.txt", "theirs")
	git(t, other, "push", "-q", "origin", "main")
	theirs := testrepo.Tip(t, other, "HEAD")

	if r := f.only(t); r.Waiting[0].Commit != theirs || r.Waiting[0].Title != "write theirs.txt" {
		t.Errorf("the newest commit is %+v, want %s", r.Waiting[0], theirs)
	}
	// The branch of the person is left alone.
	if testrepo.Tip(t, f.repo, "main") == theirs {
		t.Error("the person's branch was moved")
	}
}

func TestShippingPage_SaysWhyGitHubSaysNothing(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	f.connect("")
	if r := f.only(t); r.Problem != shipping.ProblemNotConnected || len(r.Waiting) != 1 || r.KnownAt != nil {
		t.Errorf("without a connection: %+v", r)
	}
	f.connect("me")
	if r := f.only(t); r.Problem != "" || r.KnownAt == nil {
		t.Errorf("after connecting: %+v", r)
	}
	// Without a GitHub at all, as on a server for several people, git is enough.
	f.h.SetGitHub(nil)
	if r := f.only(t); r.Problem != "" || r.URL != "" || len(r.Waiting) != 1 {
		t.Errorf("without GitHub: %+v", r)
	}
}

func TestShippingProposals_FollowTheRulesOfTheBranch(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, shipchoice.Shipping{})
	wantReply(t, f.do(http.MethodGet, "/shipping/proposals", ""), http.StatusOK, `{"proposals":[],"undecided":true}`)
	f.queue = map[string]any{"id": "Q"}
	f.connect("me") // forgets what GitHub said before
	wantReply(t, f.do(http.MethodGet, "/shipping/proposals", ""), http.StatusOK,
		`"shipping":{"land":"pull_auto","release":"none","command":""},"reasons":["queue"]`)
	for _, land := range []shipchoice.Land{shipchoice.LandPullAuto, shipchoice.LandPull} { // who merges is for the person to say
		f.choose(t, shipchoice.Shipping{Land: land, Release: shipchoice.ReleaseNone})
		wantReply(t, f.do(http.MethodGet, "/shipping/proposals", ""), http.StatusOK, `{"proposals":[]}`)
	}
}

func TestShippingPage_SeveralFolders(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	folders := []string{filepath.Join(root, "a", "api"), filepath.Join(root, "b", "api"), filepath.Join(root, "web"), filepath.Join(root, "notes"), filepath.Join(root, "new")}
	for _, folder := range folders {
		must(t, os.MkdirAll(folder, 0o750))
	}
	for _, folder := range folders[:3] {
		git(t, folder, "init", "-q", "-b", "trunk")
		setIdentity(t, folder)
		commitFile(t, folder, "file.txt", "x")
	}
	git(t, folders[4], "init", "-q") // has no commit yet
	a := newManagedAPI(t, folders...)
	rec := a.do(http.MethodGet, "/shipping", "")
	wantReply(t, rec, http.StatusOK, `"coming":[],"others":[]`)
	var names []string
	for _, r := range decode[shipping.Page](t, rec).Repositories {
		names = append(names, r.Name+" "+r.Branch)
		if r.Problem != "" || r.ByTag || len(r.Waiting) != 1 {
			t.Errorf("%+v", r)
		}
	}
	if want := []string{"a/api trunk", "b/api trunk", "web trunk"}; !slices.Equal(names, want) {
		t.Errorf("repositories = %q, want %q", names, want)
	}
}

// release asks for a release and returns the code of the answer when it was refused.
func (f *shippingFixture) release(t *testing.T, commit, version, notes string) string {
	t.Helper()
	rec := f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: commit, Version: version, Notes: notes}))
	if rec.Code == http.StatusOK {
		return ""
	}
	return decode[struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}](t, rec).Error.Code
}

// draft asks for what a release of a commit begins with.
func (f *shippingFixture) draft(t *testing.T, commit string) shipping.ReleaseDraft {
	t.Helper()
	rec := f.do(http.MethodGet, "/shipping/release?"+url.Values{"folder": {f.repo}, "commit": {commit}}.Encode(), "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[shipping.ReleaseDraft](t, rec)
}

func TestRelease_BeginsWithWhatCame(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	released := testrepo.Tip(t, f.repo, "HEAD")
	git(t, f.repo, "tag", "v1.4.2")
	fixed := f.commitAs(t, "fix: count the empty lines")
	added := f.commitAs(t, "feat: sort by date")
	for commit, want := range map[string]shipping.ReleaseDraft{
		fixed: {Version: "v1.4.3", Notes: "- Count the empty lines"},
		added: {Version: "v1.5.0", Notes: "- Sort by date\n- Count the empty lines"},
	} {
		if got := f.draft(t, commit); got != want {
			t.Errorf("a release of %s begins with %+v, want %+v", commit[:8], got, want)
		}
	}
	for _, c := range []struct{ folder, commit, want string }{
		{f.repo, released, "release_commit_not_waiting"},
		{"/elsewhere", added, "git_folder_not_in_workspace"},
	} {
		rec := f.do(http.MethodGet, "/shipping/release?"+url.Values{"folder": {c.folder}, "commit": {c.commit}}.Encode(), "")
		if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s in %s: %d %s, want %s", c.commit[:8], c.folder, rec.Code, rec.Body, c.want)
		}
	}
}

func TestRelease_ATagWithItsNotes(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	commit := f.commit(t, "a.txt")
	f.checks[commit] = "SUCCESS"
	if r := f.only(t); r.Releasable != commit || len(r.Releases) != 0 {
		t.Fatalf("before the release: %+v", r)
	}
	if code := f.release(t, commit, "v1.0.0", "Reads numbers"); code != "" {
		t.Fatalf("the release was refused: %s", code)
	}
	if got := git(t, f.origin, "tag", "--list", "--format=%(refname:strip=2) %(*objectname) %(contents:subject)"); got != "v1.0.0 "+commit+" Reads numbers" {
		t.Errorf("the remote has the tag %q", got)
	}
	// The page knows at once, although GitHub was asked a moment ago.
	asked := f.asked
	if r := f.only(t); len(r.Releases) != 1 || r.Releases[0].Tag != "v1.0.0" || len(r.Waiting) != 0 || f.asked == asked {
		t.Errorf("after the release: %+v, GitHub was asked %d times more", r, f.asked-asked)
	}
}

func TestRelease_WhatIsRefused(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	good, bad := f.commit(t, "a.txt"), f.commit(t, "b.txt")
	f.checks = map[string]string{good: "SUCCESS", bad: "FAILURE"}
	git(t, f.repo, "tag", "v0.1.0", good+"^")
	aside := git(t, f.repo, "commit-tree", "-m", "aside", "HEAD^{tree}")
	commitFile(t, f.repo, "c.txt", "c")
	unsent := testrepo.Tip(t, f.repo, "HEAD")

	for _, c := range []struct{ commit, version, want string }{
		{good, "v0.1 0", "release_version_invalid"},
		{good, "--force", "release_version_invalid"},
		{good, "v0.1.0", "release_exists"},
		{aside, "v0.1.1", "release_commit_not_on_branch"},
		{unsent, "v0.1.1", "release_commit_not_pushed"},
		{bad, "v0.1.1", "release_checks_failed"},
	} {
		if got := f.release(t, c.commit, c.version, "notes"); got != c.want {
			t.Errorf("%s of %s: %q, want %q", c.version, c.commit[:8], got, c.want)
		}
	}
	f.choose(t, shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone})
	if got := f.release(t, good, "v0.1.1", "notes"); got != "release_not_by_tag" {
		t.Errorf("where no tag makes a release: %q", got)
	}
	f.choose(t, byTag)
	must(t, os.WriteFile(filepath.Join(f.origin, "hooks", "pre-receive"), []byte("#!/bin/sh\necho only on mondays\nexit 1\n"), 0o700)) //nolint:gosec // git runs it
	rec := f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: good, Version: "v0.1.1"}))
	wantReply(t, rec, http.StatusConflict, "release_tag_refused")
	wantReply(t, rec, http.StatusConflict, "only on mondays")
	if got := git(t, f.repo, "tag"); got != "v0.1.0" {
		t.Errorf("tags = %q after nothing was released", got)
	}
	wantReply(t, f.do(http.MethodPost, "/shipping/release", `{"folder":"/elsewhere"}`), http.StatusBadRequest, "git_folder_not_in_workspace")
}

func TestRelease_WithTheCommandOfTheRepository(t *testing.T) {
	t.Parallel()
	command := func(line string) shipchoice.Shipping {
		return shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag, Command: line}
	}
	f := newShippingFixture(t, command("echo making {version} && git tag {version} && git push -q origin {version}"))
	fails := testrepo.Command(t, f.repo, "echo $1 is broken; exit 3") + " {version}"
	commit := f.commit(t, "a.txt")
	rec := f.do(http.MethodPost, "/shipping/release", toJSON(t, shipping.ReleaseRequest{Folder: f.repo, Commit: commit, Version: "v1.0.0"}))
	wantReply(t, rec, http.StatusOK, "making v1.0.0")

	for _, c := range []struct{ line, want string }{
		{"echo thinking about {version}", "release_command_without_tag"},
		{fails, "release_command_failed"},
		{"git tag {version} && echo no push", "release_tag_not_pushed"},
	} {
		f.choose(t, command(c.line))
		if got := f.release(t, commit, "v2.0.0", ""); got != c.want {
			t.Errorf("%s: %q, want %q", c.line, got, c.want)
		}
	}
	git(t, f.repo, "tag", "-d", "v2.0.0")
	must(t, os.WriteFile(filepath.Join(f.repo, "a.txt"), []byte("changed"), 0o600))
	if got := f.release(t, commit, "v2.0.0", ""); got != "release_folder_not_ready" {
		t.Errorf("with uncommitted changes: %q", got)
	}
}

func TestRelease_OneAtATime(t *testing.T) {
	t.Parallel()
	flag := filepath.Join(t.TempDir(), "go")
	f := newShippingFixture(t, byTag)
	// It ends with the test as well, whatever that has found.
	wait := fmt.Sprintf("until [ -e '%s' ] || [ ! -d '%s' ]; do sleep 0.01; done; ", filepath.ToSlash(flag), filepath.ToSlash(filepath.Dir(flag)))
	f.choose(t, shipchoice.Shipping{
		Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag,
		Command: testrepo.Command(t, f.repo, wait+"git tag $1; git push -q origin $1") + " {version}",
	})
	commit := f.commit(t, "a.txt")
	done := make(chan string, 1)
	go func() { done <- f.release(t, commit, "v1.0.0", "") }()
	waittest.For(t, waitLimit, func() bool { return f.only(t).Releasing })
	waittest.For(t, waitLimit, func() bool { return f.r.IsHeld(f.repo) }) // nothing lands beside the command
	if got := f.release(t, commit, "v1.0.1", ""); got != "release_in_progress" {
		t.Errorf("a second release: %q", got)
	}
	must(t, os.WriteFile(flag, nil, 0o600))
	if got := <-done; got != "" {
		t.Errorf("the first release: %q", got)
	}
	if r := f.only(t); r.Releasing || len(r.Releases) != 1 || f.r.IsHeld(f.repo) {
		t.Errorf("afterwards: %+v, held %v", r, f.r.IsHeld(f.repo))
	}
	f.r.HoldErr = context.DeadlineExceeded
	if got := f.release(t, commit, "v1.1.0", ""); got != "release_waits_for_landing" {
		t.Errorf("while work lands without an end: %q", got)
	}
	f.choose(t, byTag) // a tag alone names a commit, whatever lands beside it
	if got := f.release(t, commit, "v1.1.0", ""); got != "" {
		t.Errorf("without a command: %q", got)
	}
}

// The page has the first part of a long list, and each further one is asked for. The commits
// of a task are together wherever the parts are divided.
func TestShippingChanges_AreGivenInParts(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	setIdentity(t, f.repo)
	git(t, f.repo, "tag", "v0.1.0")
	commit := func(n int) (last string) {
		subjects := make([]string, n)
		for i := range subjects {
			subjects[i] = fmt.Sprint("fix: number ", i)
		}
		testrepo.Commit(t, f.repo, subjects...)
		return testrepo.Tip(t, f.repo, "HEAD")
	}
	commit(3)
	before := testrepo.Tip(t, f.repo, "HEAD")
	last := commit(10)
	commit(99)
	id := f.seed(t, store.TaskStatusDone, "")
	must(t, f.s.UpdateTaskTitle(t.Context(), id, "Read numbers"))
	must(t, f.s.UpdateTaskBaseCommitHashes(t.Context(), id, map[string]string{f.repo: before}))
	must(t, f.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{f.repo: last}))

	ask := func(release, from string) *httptest.ResponseRecorder {
		return f.changes("release", release, "from", from)
	}
	first := decode[shipping.MoreChanges](t, ask("", ""))
	if n := len(first.Changes); n != 100 || first.Changes[99].Title != "Read numbers" || first.Changes[99].Commits != 10 || first.Next != before {
		t.Fatalf("the first part has %d changes, the last is %+v, and the next begins with %q", n, first.Changes[n-1], first.Next)
	}
	if c := first.Changes[0]; c.Author != git(t, f.repo, "log", "-1", "--format=%an") || c.Commits != 1 {
		t.Errorf("the newest change is %+v", c)
	}
	if rest := decode[shipping.MoreChanges](t, ask("", before)); len(rest.Changes) != 3 || rest.Changes[0].Commit != before || rest.Next != "" {
		t.Errorf("the rest is %+v", rest)
	}
	if r := f.only(t); r.WaitingTotal != 112 || len(r.Waiting) != 103 || r.WaitingNext != "" || r.Releases[0].Commits != 1 {
		t.Errorf("%d commits wait in %d changes, more at %q, and %+v was released", r.WaitingTotal, len(r.Waiting), r.WaitingNext, r.Releases)
	}
	if released := decode[shipping.MoreChanges](t, ask("v0.1.0", "")); len(released.Changes) != 1 || released.Changes[0].Title != "init" {
		t.Errorf("v0.1.0 has %+v", released)
	}
	wantReply(t, ask("v9.0.0", ""), http.StatusNotFound, "release_not_found")
	wantReply(t, ask("", "--all"), http.StatusBadRequest, "shipping_changes_question_invalid")
}
