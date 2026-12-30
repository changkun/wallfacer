// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// newReleases is a repository with the release v0.1.0, where one is made after every merge.
func newReleases(t *testing.T, choice shipchoice.Shipping) *shippingFixture {
	t.Helper()
	f := newShippingFixture(t, choice)
	git(t, f.repo, "tag", "v0.1.0")
	git(t, f.repo, "push", "-q", "origin", "v0.1.0")
	_, err := f.m.Update(f.ws, func(ws *workspace.Workspace) error {
		ws.Releases = &shipchoice.Alone{Rhythm: shipchoice.RhythmMerge, Since: time.Now().Add(-time.Hour)}
		return nil
	})
	must(t, err)
	f.again(t)
	return f
}

// again has the next server go on with what this one has left. It asks GitHub anew.
func (f *shippingFixture) again(t *testing.T) {
	t.Helper()
	f.api = f.restart(t)
	f.connect("me")
	f.openStore(t)
}

// lookForReleases has the releases made that are due. The choice is the same as before.
func (f *shippingFixture) lookForReleases(t *testing.T) {
	t.Helper()
	wantReply(t, f.do(http.MethodPut, "/automation", `{"release":"merge"}`), http.StatusOK, `"release":"merge"`)
	f.settle(t)
}

// passed adds a commit whose checks have passed.
func (f *shippingFixture) passed(t *testing.T, name string) string {
	t.Helper()
	commit := f.commit(t, name)
	f.checks[commit] = "SUCCESS"
	return commit
}

// wantTags compares the versions at the remote, the last one first.
func (f *shippingFixture) wantTags(t *testing.T, want ...string) {
	t.Helper()
	if got := strings.Fields(git(t, f.origin, "tag", "--sort=-version:refname")); !slices.Equal(got, want) {
		t.Fatalf("the remote has the versions %q, want %q", got, want)
	}
}

// wantFailed looks for the release that was not made on the page and in the day of the person.
func (f *shippingFixture) wantFailed(t *testing.T, version, reason string) {
	t.Helper()
	failed := f.only(t).FailedRelease
	if failed == nil || failed.Version != version || !strings.Contains(failed.Reason, reason) {
		t.Fatalf("the page has the failed release %+v, want %s because %q", failed, version, reason)
	}
	title := fmt.Sprintf("%s of %s was not released", version, filepath.Base(f.repo))
	if items := f.inbox(t).Items; len(items) != 1 || items[0].Title != title || !strings.Contains(items[0].Why, reason) || items[0].Path != "/shipping?repository="+filepath.Base(f.repo) {
		t.Errorf("%+v waits for the person", items)
	}
}

func (f *shippingFixture) wantNoFailure(t *testing.T) {
	t.Helper()
	if failed := f.only(t).FailedRelease; failed != nil || len(f.inbox(t).Items) != 0 {
		t.Errorf("the page has the failed release %+v, and %+v waits for the person", failed, f.inbox(t).Items)
	}
}

func TestAutomation_ReleasesWhatHasPassed(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	c := f.api.connect(t, "", "")
	c.wantRow(t, "release", false)
	wantReply(t, f.do(http.MethodPut, "/automation", `{"release":"yearly"}`), http.StatusUnprocessableEntity, "release_when_invalid")
	wantReply(t, f.do(http.MethodPut, "/automation", `{"errors":false}`), http.StatusOK, `"release":"off"`)
	if code := f.release(t, testrepo.Tip(t, f.repo, "HEAD"), "v0.0.9", ""); code != "" {
		t.Fatalf("the first release was refused: %s", code)
	}
	c.wantRow(t, "release", true)

	f = newReleases(t, byTag)
	commit := f.commit(t, "a.txt")
	f.checks[commit] = "IN_PROGRESS"
	f.checks[git(t, f.origin, "rev-parse", "main^")] = "SUCCESS"
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.0")

	f.checks[commit] = "SUCCESS"
	f.again(t)
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	if got := git(t, f.origin, "tag", "--list", "v0.1.1", "--format=%(*objectname) %(contents:subject)"); got != commit+" - write a.txt" {
		t.Errorf("the version is %q", got)
	}
	if !slices.Equal(f.r.Releases, []string{f.repo + " v0.1.1"}) {
		t.Errorf("hooks run after the releases %q", f.r.Releases)
	}
	if r := f.only(t); len(r.Releases) != 2 || !r.Releases[0].Automatic || r.Releases[1].Automatic {
		t.Errorf("the page has the releases %+v", r.Releases)
	}
	f.wantNoFailure(t)
	f.again(t)
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
}

// It is the release that the dialog begins with.
func TestAutomation_ReleasesTheVersionOfWhatCame(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	f.commitAs(t, "test: count the lines")
	commit := f.commitAs(t, "feat: sort by date")
	f.checks[commit] = "SUCCESS"
	f.lookForReleases(t)
	f.wantTags(t, "v0.2.0", "v0.1.0")
	if got := git(t, f.origin, "tag", "--list", "v0.2.0", "--format=%(contents)"); strings.TrimSpace(got) != "- Sort by date" {
		t.Errorf("the notes are %q", got)
	}
}

// A pull request that was merged on the host is released before the branch of the folder has it.
func TestAutomation_ReleasesWhatWasMergedOnTheHost(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	f.passed(t, "a.txt")
	git(t, f.repo, "reset", "-q", "--hard", "HEAD^")
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	f.wantNoFailure(t)
}

// What kept a commit from being released is for the person, also after a restart.
func TestAutomation_TriesAReleaseOnce(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	f.passed(t, "a.txt")
	refuses := filepath.Join(f.origin, "hooks", "pre-receive")
	must(t, os.WriteFile(refuses, []byte("#!/bin/sh\n! grep -q refs/tags/\n"), 0o700)) //nolint:gosec // git runs it
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.0")
	f.wantFailed(t, "v0.1.1", "did not take the tag")

	must(t, os.Remove(refuses))
	f.again(t)
	if items := f.inbox(t).Items; len(items) != 1 {
		t.Errorf("before anybody has looked at the repository, %+v waits for the person", items)
	}
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.0")
	f.wantFailed(t, "v0.1.1", "did not take the tag")

	f.passed(t, "b.txt") // which can have solved it
	f.again(t)
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	f.wantNoFailure(t)
}

func TestAutomation_AFailedReleaseIsMadeByThePerson(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	commit := f.passed(t, "a.txt")
	refuses := filepath.Join(f.origin, "hooks", "pre-receive")
	must(t, os.WriteFile(refuses, []byte("#!/bin/sh\nexit 1\n"), 0o700)) //nolint:gosec // git runs it
	f.lookForReleases(t)
	must(t, os.Remove(refuses))
	if code := f.release(t, commit, "v0.2.0", ""); code != "" {
		t.Fatalf("the release was refused: %s", code)
	}
	f.wantNoFailure(t)
	if f.only(t).Releases[0].Automatic {
		t.Error("the release of the person counts as made without them")
	}
}

// The server stops in the middle of a release, which can have been made or not.
func TestAutomation_AnInterruptedReleaseIsNotRepeated(t *testing.T) {
	t.Parallel()
	for _, made := range []bool{false, true} {
		t.Run(fmt.Sprintf("made %v", made), func(t *testing.T) {
			t.Parallel()
			f := newReleases(t, byTag)
			commit := f.passed(t, "a.txt")
			for _, open := range f.m.Opened() {
				must(t, automation.Open(open.ScopedDataDir).Try(f.repo, automation.Attempt{Commit: commit, Version: "v0.1.1", At: time.Now()}))
			}
			if made {
				git(t, f.repo, "tag", "v0.1.1")
				git(t, f.repo, "push", "-q", "origin", "v0.1.1")
			}
			f.again(t)
			f.lookForReleases(t)
			f.lookForReleases(t)
			if !made {
				f.wantTags(t, "v0.1.0")
				f.wantFailed(t, "v0.1.1", "was stopped")
				return
			}
			f.wantTags(t, "v0.1.1", "v0.1.0")
			f.wantNoFailure(t)
			if !f.only(t).Releases[0].Automatic {
				t.Error("the release counts as made by the person")
			}
		})
	}
}

// What others have released a moment ago is not released again with another version.
func TestAutomation_ReleasesNothingThatOthersHave(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	f.passed(t, "a.txt")
	git(t, f.origin, "tag", "v0.2.0", "main")
	git(t, f.origin, "update-server-info")
	f.lookForReleases(t)
	f.wantTags(t, "v0.2.0", "v0.1.0")
	f.wantNoFailure(t)
}

// Another computer that works on the same repository makes the version in the same moment.
func TestAutomation_AReleaseOfAnotherComputerIsNoFailure(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	commit := f.passed(t, "a.txt")
	faster := "#!/bin/sh\nunset GIT_QUARANTINE_PATH\ngit update-ref refs/tags/v0.1.1 " + commit + "\ngit update-server-info\nexit 1\n"
	must(t, os.WriteFile(filepath.Join(f.origin, "hooks", "pre-receive"), []byte(faster), 0o700)) //nolint:gosec // git runs it
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	f.wantNoFailure(t)
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	if r := f.only(t).Releases[0]; r.Tag != "v0.1.1" || r.Automatic {
		t.Errorf("the page has the release %+v", r)
	}
}

func TestAutomation_AReleaseWaitsForItsHooks(t *testing.T) {
	t.Parallel()
	f := newReleases(t, byTag)
	f.passed(t, "a.txt")
	_, file := f.bringHooks(t, "hooks: {released: [{run: npm publish}]}")
	f.r.AfterErr = &hookfile.Held{File: file}
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.0")
	f.wantFailed(t, "v0.1.1", "not allowed yet")
	f.r.AfterErr = nil // the person has allowed them
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
	f.wantNoFailure(t)
}

// The command of a repository works in the folder of the person, so it waits for their changes
// and for work that lands.
func TestAutomation_ReleasesWithTheCommandWhenTheFolderIsFree(t *testing.T) {
	t.Parallel()
	f := newReleases(t, shipchoice.Shipping{
		Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag, Command: "git tag {version} && git push -q origin {version}",
	})
	f.passed(t, "a.txt")
	rests := func(why string) {
		t.Helper()
		f.lookForReleases(t)
		f.wantTags(t, "v0.1.0")
		f.wantNoFailure(t)
		if state := f.do(http.MethodGet, "", "").Body.String(); !strings.Contains(state, `{"name":"release","healthy":false`) || !strings.Contains(state, why) {
			t.Errorf("the state does not say %q: %s", why, state)
		}
		f.again(t) // it would wait before it looks again
	}
	f.r.HoldErr = context.DeadlineExceeded
	rests("A merge into this repository")
	must(t, os.WriteFile(filepath.Join(f.repo, "a.txt"), []byte("not done yet"), 0o600))
	rests("without uncommitted changes")
	git(t, f.repo, "checkout", "-q", "a.txt")
	f.lookForReleases(t)
	f.wantTags(t, "v0.1.1", "v0.1.0")
}
