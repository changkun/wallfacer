// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// repo is a repository on the branch main with helpers that end the test.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo { return repo{t, testrepo.New(t, "a.txt", "a\n")} }

func (r repo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.CommandContext(r.t.Context(), "git", append([]string{"-C", r.dir}, args...)...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) commit(subject string) string {
	r.t.Helper()
	r.git("commit", "-q", "--allow-empty", "-m", subject)
	return r.git("rev-parse", "HEAD")
}

// many makes n empty commits at once.
func (r repo) many(n int) {
	r.t.Helper()
	subjects := make([]string, n)
	for i := range subjects {
		subjects[i] = fmt.Sprint("fix: ", i)
	}
	testrepo.Commit(r.t, r.dir, subjects...)
}

// withRemote gives r a remote that has its branch main.
func (r repo) withRemote() (remote string) {
	r.t.Helper()
	return testrepo.Publish(r.t, r.dir)
}

func (r repo) read(n int) release.History {
	r.t.Helper()
	h, err := release.Read(r.t.Context(), computer.New(), r.dir, "main", n)
	if err != nil {
		r.t.Fatal(err)
	}
	return h
}

func (r repo) order(tag string) release.Order {
	return release.Order{Dir: r.dir, Branch: "main", Commit: r.git("rev-parse", "HEAD"), Tag: tag}
}

func (r repo) hasTag(tag string) bool {
	return exec.CommandContext(r.t.Context(), "git", "-C", r.dir, "rev-parse", "--verify", "-q", "refs/tags/"+tag).Run() == nil
}

func subjects(commits []release.Commit) string {
	var s []string
	for _, c := range commits {
		s = append(s, c.Subject)
	}
	return strings.Join(s, ", ")
}

func TestVersions(t *testing.T) {
	for tag, next := range map[string]string{
		"v0.7.0":        "v0.7.1 v0.8.0 v1.0.0",
		"1.2.3":         "1.2.4 1.3.0 2.0.0",
		"release-1.9.9": "release-1.9.10 release-1.10.0 release-2.0.0",
		"v2.0.0-rc.1":   "v2.0.1 v2.1.0 v3.0.0",
	} {
		v, ok := release.ParseVersion(tag)
		if !ok || v.String() != tag {
			t.Errorf("%s was read as %v, %v", tag, v, ok)
			continue
		}
		var got []string
		for _, n := range v.Next() {
			got = append(got, n.String())
		}
		if strings.Join(got, " ") != next {
			t.Errorf("after %s: %v, want %s", tag, got, next)
		}
	}
	for _, c := range []struct {
		after         string
		breaks, isNew bool
		want          string
	}{
		{"v0.7.0", false, false, "v0.7.1"}, {"v0.7.0", false, true, "v0.8.0"}, {"v0.7.0", true, true, "v0.8.0"},
		{"v2.7.3", false, false, "v2.7.4"}, {"v2.7.3", false, true, "v2.8.0"}, {"v2.7.3", true, false, "v3.0.0"},
	} {
		if v, _ := release.ParseVersion(c.after); v.After(c.breaks, c.isNew).String() != c.want {
			t.Errorf("after %s with breaks %v and new %v: %s, want %s", c.after, c.breaks, c.isNew, v.After(c.breaks, c.isNew), c.want)
		}
	}
	for _, tag := range []string{"", "nightly", "v1.2", "2026-10-02", "v1.2.3 ", "v1.2.99999999999999999999"} {
		if v, ok := release.ParseVersion(tag); ok {
			t.Errorf("%q was read as %+v", tag, v)
		}
	}
	if v, ok := release.ParseVersion("v1.2.3.4"); ok && v.Suffix == "" {
		t.Errorf("a tag with four numbers was read as the release %+v", v)
	}
}

func TestReadBeforeTheFirstRelease(t *testing.T) {
	r := newRepo(t)
	r.commit("one")
	h := r.read(5)
	if got := subjects(h.Waiting); got != "one, init" || h.WaitingTotal != 2 {
		t.Errorf("waiting: %s (%d)", got, h.WaitingTotal)
	}
	if len(h.Releases) != 0 || len(h.Next) != 0 {
		t.Errorf("releases %v, next %v", h.Releases, h.Next)
	}
}

func TestReadSplitsTheCommitsByRelease(t *testing.T) {
	r := newRepo(t)
	r.commit("one")
	r.git("tag", "v0.1.0")
	r.commit("two")
	r.commit("three")
	r.git("tag", "-a", "v0.2.0", "-m", "second")
	r.git("tag", "nightly")
	r.commit("four")
	r.git("tag", "v0.3.0-rc.1")
	r.commit("five")

	h := r.read(5)
	if got := subjects(h.Waiting); got != "five, four" || h.WaitingTotal != 2 {
		t.Errorf("waiting: %s (%d); a try such as rc.1 is no release", got, h.WaitingTotal)
	}
	if got := strings.Join(h.Next, " "); got != "v0.2.1 v0.3.0 v1.0.0" {
		t.Errorf("next: %s", got)
	}
	var got []string
	for _, rel := range h.Releases {
		got = append(got, rel.Tag+": "+subjects(rel.Commits))
	}
	if want := []string{"v0.2.0: three, two", "v0.1.0: one, init"}; !slices.Equal(got, want) {
		t.Errorf("releases: %q, want %q", got, want)
	}
	if h.Releases[0].Commit != r.git("rev-parse", "v0.2.0^{commit}") || h.Releases[0].At.IsZero() {
		t.Errorf("the commit or the time of an annotated tag is wrong: %+v", h.Releases[0])
	}
	if h := r.read(1); len(h.Releases) != 1 || subjects(h.Releases[0].Commits) != "three, two" {
		t.Errorf("read(1) = %+v", h.Releases)
	}
}

// The page of the releases is read again and again, so git is started only after a change.
func TestReadAgainWithoutAStartOfGit(t *testing.T) {
	r := newRepo(t)
	r.git("tag", "v1.0.0")
	r.commit("two")
	first, newest := r.read(3), testrepo.Tip(t, r.dir, "HEAD")
	if got := testrepo.Starts(t, func(t *testing.T) {
		if again, err := release.Read(t.Context(), computer.New(), r.dir, newest, 3); err != nil || !reflect.DeepEqual(again, first) {
			t.Errorf("read again, it is %+v, %v, was %+v", again, err, first)
		}
	}); len(got) != 0 {
		t.Errorf("it took %q", got)
	}
	r.git("tag", "v1.1.0")
	r.commit("three")
	if now := r.read(3); len(first.Releases) != 1 || len(now.Releases) != 2 || subjects(now.Waiting) != "three" {
		t.Errorf("there are %d releases, then %d, and %q waits", len(first.Releases), len(now.Releases), subjects(now.Waiting))
	}
}

func TestReadLeavesOutTagsOfOtherBranches(t *testing.T) {
	r := newRepo(t)
	r.git("tag", "v1.0.0")
	r.git("switch", "-q", "-c", "next")
	r.commit("breaking")
	r.git("tag", "v2.0.0")
	r.git("switch", "-q", "main")
	r.commit("fix")
	if h := r.read(5); len(h.Releases) != 1 || h.Next[0] != "v1.0.1" || subjects(h.Waiting) != "fix" {
		t.Errorf("history = %+v", h)
	}
}

func TestFirstReleaseWithACommit(t *testing.T) {
	r := newRepo(t)
	one := r.commit("one")
	r.git("tag", "v0.1.0")
	two := r.commit("two")
	r.git("tag", "-a", "v0.2.0", "-m", "second")
	three := r.commit("three")
	r.git("tag", "v0.3.0-rc.1")
	got, err := release.First(t.Context(), computer.New(), r.dir, one, two, three)
	if want := map[string]string{one: "v0.1.0", two: "v0.2.0"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("First = %v, %v; want %v", got, err, want)
	}
}

func TestTagIsMadeAndPushed(t *testing.T) {
	r := newRepo(t)
	remote := r.withRemote()
	message := "Two tasks\n\n# not a comment\n- New logo"
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), message); err != nil {
		t.Fatal(err)
	}
	there := repo{t, remote}
	if got := there.git("rev-parse", "v0.1.0^{commit}"); got != r.git("rev-parse", "HEAD") {
		t.Errorf("the tag of the remote is on %s", got)
	}
	if got := there.git("tag", "-l", "--format=%(contents)", "v0.1.0"); got != message {
		t.Errorf("message = %q", got)
	}
}

func TestTagWithoutARemote(t *testing.T) {
	r := newRepo(t)
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "first"); err != nil {
		t.Fatal(err)
	}
	if h := r.read(1); len(h.Releases) != 1 || h.WaitingTotal != 0 {
		t.Errorf("history = %+v", h)
	}
}

func TestARefusedTagIsNoRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook is written for sh")
	}
	r := newRepo(t)
	remote := r.withRemote()
	hook := "#!/bin/sh\necho 'tags are made by the release team' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "first")
	refused, ok := errors.AsType[*place.Refused](err)
	if !ok || !strings.Contains(refused.Output, "release team") {
		t.Fatalf("err = %v", err)
	}
	if r.hasTag("v0.1.0") {
		t.Error("the tag stayed here, and the history would call it released")
	}
}

func TestATagIsNeverMoved(t *testing.T) {
	r := newRepo(t)
	r.withRemote()
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "first"); err != nil {
		t.Fatal(err)
	}
	was := r.git("rev-parse", "v0.1.0")
	r.commit("later")
	r.git("push", "-q", "origin", "main")
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "again"); !errors.Is(err, release.ErrTagExists) {
		t.Errorf("err = %v", err)
	}
	if got := r.git("rev-parse", "v0.1.0"); got != was {
		t.Error("the tag was changed")
	}

	// It exists on the remote only, as after a release from another computer.
	r.git("tag", "-d", "v0.1.0")
	err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "again")
	if _, ok := errors.AsType[*place.Refused](err); !ok {
		t.Errorf("err = %v", err)
	}
}

// What was merged on the host is released although the branch of the folder does not have it yet.
func TestTagOnACommitThatOnlyTheRemoteBranchHas(t *testing.T) {
	r := newRepo(t)
	remote := r.withRemote()
	r.commit("merged on the host")
	order := r.order("v0.1.0")
	r.git("push", "-q", "origin", "main")
	r.git("reset", "-q", "--hard", "HEAD^")
	if err := release.Tag(t.Context(), computer.New(), order, "first"); err != nil {
		t.Fatal(err)
	}
	if got := (repo{t, remote}).git("rev-parse", "v0.1.0^{commit}"); got != order.Commit {
		t.Errorf("the tag of the remote is on %s, want %s", got, order.Commit)
	}
}

func TestWhatCannotBeReleased(t *testing.T) {
	r := newRepo(t)
	r.withRemote()
	r.commit("not pushed")
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "x"); !errors.Is(err, release.ErrNotPushed) {
		t.Errorf("a commit that is only here: %v", err)
	}
	r.git("switch", "-q", "-c", "side")
	r.commit("side")
	if err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "x"); !errors.Is(err, release.ErrNotOnBranch) {
		t.Errorf("a commit of another branch: %v", err)
	}
	for _, tag := range []string{"", "-d", "v1 0", "v1;rm", "a..b", "$(id)", "v1.lock"} {
		if err := release.Tag(t.Context(), computer.New(), r.order(tag), "x"); !errors.Is(err, release.ErrTagForm) {
			t.Errorf("the tag %q: %v", tag, err)
		}
	}
	if got := r.git("tag"); got != "" {
		t.Errorf("tags were made: %s", got)
	}
}

func TestCommandMakesTheRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the commands are written for sh")
	}
	const notes = "echo {version} > notes.txt && git add notes.txt && git commit -q -m 'notes of {version}' && git tag {version} && echo made"
	for _, c := range []struct {
		name, command, output string
		want                  error
	}{
		{"makes and pushes it", notes + " && git push -q origin main {version}", "made", nil},
		{"forgets to push", notes, "made", release.ErrTagNotSent},
		{"makes no tag", "echo skipped", "skipped", release.ErrNoTag},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			r.withRemote()
			out, err := release.Command(t.Context(), computer.New(), r.order("v0.1.0"), c.command)
			if !errors.Is(err, c.want) || c.want == nil && err != nil {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if out != c.output {
				t.Errorf("output = %q", out)
			}
		})
	}

	t.Run("fails", func(t *testing.T) {
		r := newRepo(t)
		out, err := release.Command(t.Context(), computer.New(), r.order("v0.1.0"), "echo checks are red && exit 1")
		if err == nil || out != "checks are red" {
			t.Errorf("output %q, err %v", out, err)
		}
	})
}

func TestCommandNeedsAFolderThatIsReady(t *testing.T) {
	r := newRepo(t)
	before := r.order("v0.1.0")
	if err := os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := release.Command(t.Context(), computer.New(), before, "echo ran"); !errors.Is(err, release.ErrNotReady) {
		t.Errorf("with uncommitted changes: %v", err)
	}
	r.git("commit", "-q", "-a", "-m", "later")
	if _, err := release.Command(t.Context(), computer.New(), before, "echo ran"); !errors.Is(err, release.ErrNotReady) {
		t.Errorf("on a later commit: %v", err)
	}
	now := r.order("v0.1.0")
	r.git("switch", "-q", "-c", "side")
	if _, err := release.Command(t.Context(), computer.New(), now, "echo ran"); !errors.Is(err, release.ErrNotReady) {
		t.Errorf("on another branch: %v", err)
	}
}

// A folder that git cannot read is no folder without releases.
func TestAFolderThatIsNoRepository(t *testing.T) {
	dir := t.TempDir()
	if _, err := release.Read(t.Context(), computer.New(), dir, "HEAD", 3); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("Read = %v", err)
	}
	if first, err := release.First(t.Context(), computer.New(), dir, "HEAD"); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("First = %v, %v", first, err)
	}
	order := release.Order{Dir: dir, Branch: "main", Commit: "HEAD", Tag: "v0.1.0"}
	if err := release.Tag(t.Context(), computer.New(), order, "x"); err == nil {
		t.Error("a tag was made")
	}
	if out, err := release.Command(t.Context(), computer.New(), order, "echo ran"); err == nil || out != "" {
		t.Errorf("Command = %q, %v", out, err)
	}
}

// Git signs tags when its settings say so, and makes none when it cannot.
func TestTagThatGitDoesNotMake(t *testing.T) {
	r := newRepo(t)
	remote := r.withRemote()
	r.git("config", "tag.gpgSign", "true")
	r.git("config", "gpg.program", filepath.Join(r.dir, "no-such-program"))
	err := release.Tag(t.Context(), computer.New(), r.order("v0.1.0"), "x")
	if err == nil || !strings.Contains(err.Error(), "make the tag v0.1.0") {
		t.Errorf("err = %v", err)
	}
	if r.hasTag("v0.1.0") || (repo{t, remote}).hasTag("v0.1.0") {
		t.Error("there is a tag")
	}
}
