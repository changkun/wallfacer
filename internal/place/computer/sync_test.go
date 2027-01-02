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
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// synced returns a repository that can be synced, and its remote. The folder for what is temporary has
// to be empty after the test.
func synced(t *testing.T) (repo place.Repository, folder, origin string) {
	t.Helper()
	folder = testrepo.New(t, "a.txt", "a")
	origin = testrepo.Publish(t, folder)
	temporary := t.TempDir()
	t.Cleanup(func() {
		if left, err := os.ReadDir(temporary); err != nil || len(left) > 0 {
			t.Errorf("there is still %v (%v)", left, err)
		}
	})
	return computer.With(nil, "", temporary).Repository(folder), folder, origin
}

func TestTargets_Sync(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		there, here bool // who has a commit that the other lacks
		push        bool
		want        place.Exchange
	}{
		"nothing is new":        {push: true},
		"the remote has more":   {there: true, push: true, want: place.Exchange{Got: 1}},
		"the branch has more":   {here: true, push: true},
		"both have more":        {there: true, here: true, push: true, want: place.Exchange{Got: 1}},
		"and nothing is pushed": {there: true, here: true, want: place.Exchange{Got: 1, Kept: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, folder, origin := synced(t)
			if c.there {
				theirs(t, origin, "theirs.txt", "theirs")
			}
			if c.here {
				commit(t, folder, "mine.txt", "mine")
			}
			write(t, folder, "draft.txt", "not committed")
			if got, err := repo.Sync(t.Context(), place.Syncing{Push: c.push}); got != c.want || err != nil {
				t.Errorf("the sync has done %+v (%v), want %+v", got, err, c.want)
			}
			if c.push && testrepo.Tip(t, folder, "main") != testrepo.Tip(t, origin, "main") {
				t.Error("the two sides are not the same")
			}
			if exists(filepath.Join(folder, "theirs.txt")) != c.there || exists(filepath.Join(folder, "mine.txt")) != c.here || read(t, filepath.Join(folder, "draft.txt")) == "" {
				t.Error("the folder does not have the files of both and those of the person")
			}
		})
	}
}

// The branch that is synced can be another one than the one that is checked out, and the other side the
// main branch of the remote.
func TestTargets_Sync_OtherBranches(t *testing.T) {
	t.Parallel()
	repo, folder, origin := synced(t)
	git(t, folder, "switch", "-q", "-c", "topic")
	commit(t, folder, "mine.txt", "mine")
	there := theirs(t, origin, "theirs.txt", "theirs")
	if _, err := repo.Sync(t.Context(), place.Syncing{}); !errors.Is(err, place.ErrFollowsNone) {
		t.Errorf("a branch that follows none: %v", err)
	}
	if _, err := repo.Sync(t.Context(), place.Syncing{Branch: "topic"}); !errors.Is(err, place.ErrFollowsNone) {
		t.Errorf("a branch that the remote does not have: %v", err)
	}
	if got, err := repo.Sync(t.Context(), place.Syncing{Branch: "main"}); got != (place.Exchange{Got: 1}) || err != nil || testrepo.Tip(t, folder, "main") != there {
		t.Errorf("another branch: %+v (%v)", got, err)
	}
	if got, err := repo.Sync(t.Context(), place.Syncing{OnMain: true}); got != (place.Exchange{Got: 1, Kept: 1}) || err != nil {
		t.Errorf("onto the main branch: %+v (%v)", got, err)
	}
}

func TestTargets_Sync_Conflict(t *testing.T) {
	t.Parallel()
	repo, folder, origin := synced(t)
	fork := testrepo.Tip(t, folder, "main")
	theirs(t, origin, "a.txt", "theirs")
	mine := commit(t, folder, "a.txt", "mine")
	write(t, folder, "b.txt", "not committed")
	got, err := repo.Sync(t.Context(), place.Syncing{Push: true})
	want := store.Syncs{Folder: folder, Branch: "main", Commit: mine, Onto: "refs/remotes/origin/main", Push: true}
	if err != nil || got.Apart == nil || *got.Apart != want || got.Fork != fork || got.Got+got.Kept != 0 {
		t.Errorf("the two sides are %+v from %s (%v), want %+v from %s", got.Apart, got.Fork, err, want, fork)
	}
	if testrepo.Tip(t, folder, "main") != mine || read(t, filepath.Join(folder, "a.txt")) != "mine" {
		t.Error("the branch has changed")
	}
	write(t, folder, "a.txt", "a draft")
	got, err = repo.Sync(t.Context(), place.Syncing{Push: true})
	blocked, ok := errors.AsType[*place.InTheWay](err)
	if !ok || got != (place.Exchange{}) || blocked.Error() != "uncommitted changes in "+blocked.Folder+": a.txt" {
		t.Errorf("with a draft of the same file: %+v (%v)", got, err)
	}
}

func TestTargets_Sync_Fails(t *testing.T) {
	t.Parallel()
	stopped := func(t *testing.T, folder, _ string) {
		must(t, os.WriteFile(filepath.Join(folder, ".git", "MERGE_HEAD"), []byte(testrepo.Tip(t, folder, "HEAD")+"\n"), 0o600))
	}
	for name, c := range map[string]struct {
		before func(t *testing.T, folder, origin string)
		is     func(error) bool
		want   place.Exchange
	}{
		"the person is in the middle of a merge": {before: stopped, is: func(err error) bool {
			blocked, ok := errors.AsType[*place.InTheWay](err)
			return ok && blocked.Busy && blocked.Error() == "the branch is in use by git in "+blocked.Folder
		}},
		"the remote is gone": {before: func(t *testing.T, _, origin string) { must(t, os.RemoveAll(origin)) }, is: func(err error) bool {
			failed, ok := errors.AsType[*place.RemoteFailed](err)
			return ok && !failed.Push && failed.Error() == failed.Err.Error()
		}},
		"the remote takes nothing": {before: func(t *testing.T, folder, origin string) {
			theirs(t, origin, "theirs.txt", "theirs")
			commit(t, folder, "mine.txt", "mine")
			must(t, os.WriteFile(filepath.Join(origin, "hooks", "pre-receive"), []byte("#!/bin/sh\necho no; exit 1\n"), 0o700))
		}, is: func(err error) bool {
			failed, ok := errors.AsType[*place.RemoteFailed](err)
			_, said := errors.AsType[*place.Refused](err)
			return ok && failed.Push && said
		}, want: place.Exchange{Got: 1}},
		"somebody was faster": {before: func(t *testing.T, folder, origin string) {
			commit(t, folder, "mine.txt", "mine")
			// Git gets the commits of the remote, and somebody pushes before it pushes itself.
			other := clone(t, origin)
			commit(t, other, "theirs.txt", "theirs")
			must(t, os.MkdirAll(filepath.Join(folder, ".git", "hooks"), 0o755))
			must(t, os.WriteFile(filepath.Join(folder, ".git", "hooks", "pre-push"), []byte("#!/bin/sh\nunset GIT_DIR\ngit -C '"+filepath.ToSlash(other)+"' push -q origin HEAD:main\n"), 0o700))
		}, is: func(err error) bool { return errors.Is(err, place.ErrMoved) }},
		"a file without a commit": {before: func(t *testing.T, folder, origin string) {
			theirs(t, origin, "a.txt", "theirs")
			write(t, folder, "a.txt", "a draft")
		}, is: func(err error) bool { _, ok := errors.AsType[*place.InTheWay](err); return ok }},
		"the repository is broken": {before: func(t *testing.T, folder, _ string) {
			must(t, os.Remove(filepath.Join(folder, ".git", "HEAD")))
		}, is: func(err error) bool { return err != nil }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, folder, origin := synced(t)
			c.before(t, folder, origin)
			if got, err := repo.Sync(t.Context(), place.Syncing{Push: true}); !c.is(err) || got != c.want {
				t.Errorf("the sync has done %+v (%v)", got, err)
			}
		})
	}
	git := place.InTheWay{Folder: "/app", Said: "index.lock exists"}
	if git.Error() != "git does not move the branch in /app: index.lock exists" {
		t.Errorf("the error is %q", git.Error())
	}
}
