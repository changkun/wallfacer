// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// clone returns another clone of a repository, as somebody else has it, with what is there now.
func clone(t *testing.T, origin string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "theirs")
	git(t, t.TempDir(), "clone", "-q", origin, dir)
	testrepo.Configure(t, dir, "user.name", "Somebody", "user.email", "somebody@example.com", "core.autocrlf", "false")
	return dir
}

// theirs has somebody else commit a file and push it to the branch main.
func theirs(t *testing.T, origin, name, content string) string {
	t.Helper()
	dir := clone(t, origin)
	at := commit(t, dir, name, content)
	git(t, dir, "push", "-q", "origin", "HEAD:main")
	return at
}

func TestTargets_ID(t *testing.T) {
	t.Parallel()
	here := computer.New()
	folder, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, folder, "sub/b.txt", "b")
	tree := filepath.Join(t.TempDir(), "tree")
	git(t, folder, "worktree", "add", "-q", "--detach", tree)
	id := func(dir string) string { return here.Repository(dir).ID(t.Context()) }
	if one := id(folder); id(filepath.Join(folder, "sub")) != one || id(tree) != one {
		t.Errorf("a folder of %s and a worktree of it are of %q and %q", one, id(filepath.Join(folder, "sub")), id(tree))
	}
	if id(plain) == id(folder) || id(plain) != id(plain+string(filepath.Separator)) {
		t.Errorf("a folder without git is of %q", id(plain))
	}
	if gone := filepath.Join(plain, "gone"); id(gone) != gone {
		t.Errorf("a folder that is gone is of %q", id(gone))
	}
}

func TestTargets_Target(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a")
	testrepo.Publish(t, folder)
	tip := testrepo.Tip(t, folder, "HEAD")
	repo := computer.New().Repository(folder)
	want := place.Target{Branch: "main", Here: tip, Remote: tip, Follows: "main"}
	for _, name := range []string{"main", ""} {
		if at, err := repo.Target(t.Context(), name); at != want || err != nil {
			t.Errorf("%q is %+v (%v), want %+v", name, at, err, want)
		}
	}
	git(t, folder, "switch", "-q", "-c", "mine")
	testrepo.Configure(t, folder, "branch.mine.remote", "origin", "branch.mine.merge", "refs/heads/main")
	want = place.Target{Branch: "mine", Here: tip, Remote: tip, Follows: "main"}
	if at, err := repo.Target(t.Context(), ""); at != want || err != nil {
		t.Errorf("the branch that is checked out is %+v (%v), want %+v", at, err, want)
	}
	must(t, os.Remove(filepath.Join(folder, ".git", "HEAD")))
	if at, err := repo.Target(t.Context(), ""); err == nil {
		t.Errorf("a broken repository has checked out %+v", at)
	}
}

func TestTargets_Base(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a")
	origin := testrepo.Publish(t, folder)
	both := testrepo.Tip(t, folder, "HEAD")
	repo := computer.New().Repository(folder)
	base := func(what, branch string, land shipchoice.Land, syncs *store.Syncs, want place.Base) {
		t.Helper()
		got, err := repo.Base(ctx, branch, land, syncs)
		got.Target = place.Target{}
		if err != nil || got != want {
			t.Errorf("%s: the base is %+v (%v), want %+v", what, got, err, want)
		}
	}
	base("where nothing is new", "main", shipchoice.LandPush, nil, place.Base{Commit: both})
	base("no such branch", "gone", shipchoice.LandPush, nil, place.Base{})

	there := theirs(t, origin, "b.txt", "b")
	must(t, repo.Fetch(ctx))
	base("the remote has more", "main", shipchoice.LandPush, nil, place.Base{Commit: there})
	base("and the work stays here", "main", shipchoice.LandHere, nil, place.Base{Commit: both})

	mine := commit(t, folder, "a.txt", "mine")
	base("both have more", "main", shipchoice.LandPush, nil, place.Base{Ahead: 1, Behind: 1})
	base("and the host merges", "main", shipchoice.LandPull, nil, place.Base{Commit: there})
	git(t, folder, "branch", "ahead", mine)
	git(t, folder, "update-ref", "refs/remotes/origin/ahead", both)
	base("only this computer has more", "ahead", shipchoice.LandPush, nil, place.Base{Commit: mine})
	git(t, folder, "update-ref", "refs/remotes/origin/theirs", there)
	base("only the remote has the branch", "theirs", shipchoice.LandPush, nil, place.Base{Commit: there})

	syncs := store.Syncs{Folder: folder, Branch: "main", Commit: mine, Onto: "refs/remotes/origin/main"}
	base("a sync", "main", shipchoice.LandPush, &syncs, place.Base{Commit: there, Syncs: true})
	gone := syncs
	gone.Onto = "refs/remotes/origin/gone"
	base("a sync with a branch that is gone", "main", shipchoice.LandHere, &gone, place.Base{Commit: mine})
	base("a sync of a branch that is elsewhere", "ahead", shipchoice.LandHere,
		&store.Syncs{Commit: there, Onto: syncs.Onto}, place.Base{Commit: mine})
	git(t, folder, "merge", "-q", "--no-edit", there)
	base("a sync that is done", "main", shipchoice.LandPush, &syncs, place.Base{Commit: testrepo.Tip(t, folder, "main")})

	must(t, os.Remove(filepath.Join(folder, ".git", "HEAD")))
	if got, err := repo.Base(ctx, "main", shipchoice.LandPush, nil); err == nil || got.Branch != "main" {
		t.Errorf("a broken repository has the base %+v", got)
	}
}

func TestTargets_IsPartOf(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a")
	first := testrepo.Tip(t, folder, "HEAD")
	second := commit(t, folder, "b.txt", "b")
	repo := computer.New().Repository(folder)
	for of, want := range map[[2]string]bool{{first, second}: true, {second, first}: false, {second, "HEAD"}: true} {
		if is, err := repo.IsPartOf(t.Context(), of[0], of[1]); is != want || err != nil {
			t.Errorf("%v: %v (%v), want %v", of, is, err, want)
		}
	}
	if is, err := repo.IsPartOf(t.Context(), first, "gone"); is || err == nil {
		t.Errorf("a commit is in a history that is not there: %v", is)
	}
}

func TestTargets_Bring(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a")
	origin := testrepo.Publish(t, folder)
	repo := computer.New().Repository(folder)
	other := clone(t, origin)
	onMain := commit(t, other, "b.txt", "b")
	git(t, other, "push", "-q", "origin", "HEAD:main")
	onBranch := commit(t, other, "c.txt", "c")
	git(t, other, "push", "-q", "origin", "HEAD:carried/one")
	inPull := commit(t, other, "d.txt", "d")
	git(t, other, "push", "-q", "origin", "HEAD:refs/pull/7/head")
	nowhere := commit(t, other, "e.txt", "e")

	bring := func(what, commit string, from place.Source, want bool) {
		t.Helper()
		if here, err := repo.Bring(ctx, commit, from); here != want || err != nil {
			t.Errorf("%s: %v (%v), want %v", what, here, err, want)
		}
	}
	bring("a branch that only begins like another one", onBranch, place.Source{Branch: "carried"}, false)
	bring("of a branch", onBranch, place.Source{Branch: "carried/one"}, true)
	bring("of any branch", onMain, place.Source{}, true)
	bring("of a pull request", inPull, place.Source{Pull: 7}, true)
	bring("of nowhere", nowhere, place.Source{}, false)
	must(t, os.RemoveAll(origin))
	bring("is here", inPull, place.Source{}, true)
	for _, from := range []place.Source{{}, {Branch: "main"}, {Pull: 7}} {
		if here, err := repo.Bring(ctx, nowhere, from); here || err == nil {
			t.Errorf("%+v: without a remote the commit is here: %v", from, here)
		}
	}
}

func TestTargets_BeforeMerge(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a")
	git(t, folder, "switch", "-q", "-c", "work")
	tip := commit(t, folder, "b.txt", "b")
	head := commit(t, folder, "b.txt", "more")
	later := commit(t, folder, "b.txt", "later")
	git(t, folder, "switch", "-q", "main")
	before := commit(t, folder, "c.txt", "c")
	git(t, folder, "merge", "-q", "--no-ff", "--no-edit", head)
	merged := testrepo.Tip(t, folder, "main")
	repo := computer.New().Repository(folder)
	if at, all, err := repo.BeforeMerge(t.Context(), merged, head, tip); at != before || !all || err != nil {
		t.Errorf("the branch was at %q (%v, %v), want %q", at, all, err, before)
	}
	if at, all, err := repo.BeforeMerge(t.Context(), merged, head, later); at != "" || all || err != nil {
		t.Errorf("a commit that came later was merged: %q, %v, %v", at, all, err)
	}
	if _, all, err := repo.BeforeMerge(t.Context(), "gone", head, tip); all || err == nil {
		t.Error("a commit that is not there has merged something")
	}
}

func TestTargets_PublishAndUnpublish(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a")
	origin := testrepo.Publish(t, folder)
	repo := computer.New().Repository(folder)
	work := commit(t, folder, "b.txt", "b")
	must(t, repo.Publish(ctx, work, "task/x"))
	if at := testrepo.Tip(t, origin, "task/x"); at != work {
		t.Errorf("the branch of the remote is at %s, want %s", at, work)
	}
	refusal := func(what string, err error, moved bool) {
		t.Helper()
		if said, ok := errors.AsType[*place.Refused](err); !ok || said.Moved != moved || said.Output == "" || said.Error() == "" {
			t.Errorf("%s: the error is %v", what, err)
		}
	}
	there := theirs(t, origin, "c.txt", "c")
	refusal("the remote has a newer commit", repo.Publish(ctx, work, "main"), true)
	if at := testrepo.Tip(t, origin, "main"); at != there {
		t.Errorf("the branch of the remote has moved to %s", at)
	}
	refusal("somebody has pushed since", repo.Unpublish(ctx, "task/x", there), true)
	must(t, repo.Unpublish(ctx, "task/x", work))
	if left := git(t, origin, "for-each-ref", "--format=%(refname)", "refs/heads/task"); left != "" {
		t.Errorf("the remote still has %s", left)
	}
	git(t, origin, "config", "receive.denyDeletes", "true")
	refusal("the remote lets nobody remove a branch", repo.Unpublish(ctx, "main", there), false)
	must(t, os.RemoveAll(origin))
	err := repo.Publish(ctx, work, "main")
	if _, ok := errors.AsType[*place.Refused](err); ok || err == nil {
		t.Errorf("a remote that is gone has refused: %v", err)
	}
}
