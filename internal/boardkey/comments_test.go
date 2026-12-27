// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boardkey_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

const commentsRef = "refs/wallfacer/access/comments"

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func renew(t *testing.T, folder, was string) boardkey.Comments {
	t.Helper()
	made, err := boardkey.RenewComments(t.Context(), folder, was)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

// Whoever can read the repository finds the present key for the comments and all before it.
func TestTheKeysForComments(t *testing.T) {
	host := testrepo.New(t, "a.txt", "a\n")
	ada, bo := member(t, host, testrepo.Write), member(t, host, testrepo.Read)
	if _, err := boardkey.Put(t.Context(), ada, "b1", ""); err != nil {
		t.Fatal(err)
	}
	reads := func() boardkey.Comments {
		t.Helper()
		found, err := boardkey.Find(t.Context(), bo)
		if err != nil || len(found.Boards) != 1 || found.Boards["b1"] == "" {
			t.Fatalf("the keys are %v, %v, want one for a board", found, err)
		}
		if found.Comments == "" {
			return boardkey.Comments{}
		}
		all, err := boardkey.ReadComments(t.Context(), bo, found.Comments)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	if got := reads(); got.Present() != "" || got.Due() {
		t.Errorf("a repository without comments has the key %v", got)
	}
	first := renew(t, ada, "")
	second := renew(t, ada, first.Present())
	third := renew(t, ada, second.Present())
	if want := []string{third.Present(), second.Present(), first.Present()}; !slices.Equal(third.Keys, want) || first.Present() == second.Present() {
		t.Errorf("after three keys there are %v, want %v", third.Keys, want)
	}
	got := reads()
	if !slices.Equal(got.Keys, third.Keys) {
		t.Errorf("who can read finds %v, want %v", got.Keys, third.Keys)
	}
	if since := time.Since(got.Made); since < -time.Minute || since > time.Minute || got.Due() {
		t.Errorf("a new key was made at %v and is due: %v", got.Made, got.Due())
	}

	// Nothing in the folder names them, and they come again when git has removed them.
	if refs := git(t, bo, "for-each-ref"); strings.Contains(refs, "wallfacer") || strings.Contains(refs, "origin") {
		t.Errorf("the person sees %s", refs)
	}
	if _, err := os.Stat(filepath.Join(bo, ".git", "FETCH_HEAD")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the person sees a fetch that was not theirs: %v", err)
	}
	git(t, bo, "prune", "--expire=now")
	if got := reads(); !slices.Equal(got.Keys, third.Keys) {
		t.Errorf("after git has tidied up, the keys are %v, want %v", got.Keys, third.Keys)
	}

	// What is here is not asked for again.
	testrepo.Behind(t, bo, address, host, testrepo.Nothing)
	if got, err := boardkey.ReadComments(t.Context(), bo, third.Present()); err != nil || !slices.Equal(got.Keys, third.Keys) {
		t.Errorf("without the host the keys are %v, %v", got.Keys, err)
	}

	// A key is also renewed from a folder that has never seen it, and names nobody.
	other := member(t, host, testrepo.Write)
	if fourth := renew(t, other, third.Present()); !slices.Equal(fourth.Keys[1:], third.Keys) {
		t.Errorf("the keys before the one of another folder are %v, want %v", fourth.Keys[1:], third.Keys)
	}
	if by := git(t, host, "log", "-1", "--format=%an <%ae>|%cn <%ce>|%T", commentsRef); by != "Wallfacer <wallfacer@localhost>|Wallfacer <wallfacer@localhost>|"+git(t, host, "mktree") {
		t.Errorf("the commit says %s", by)
	}
}

// Of two computers that make a key at the same moment, the second one is told so.
func TestTheKeyForCommentsIsMadeOnce(t *testing.T) {
	host := testrepo.New(t, "a.txt", "a\n")
	ada, bo := member(t, host, testrepo.Write), member(t, host, testrepo.Write)
	first := renew(t, ada, "")
	for _, was := range []string{"", renew(t, ada, first.Present()).Keys[1]} {
		_, err := boardkey.RenewComments(t.Context(), bo, was)
		if refused, ok := errors.AsType[*gitremote.Refused](err); !ok || !refused.Moved {
			t.Errorf("a key that somebody else has made since was replaced: %v", err)
		}
	}
	if _, err := boardkey.RenewComments(t.Context(), member(t, host, testrepo.Read), ""); err == nil {
		t.Error("somebody who may only read has made a key")
	}
	if _, err := boardkey.RenewComments(t.Context(), t.TempDir(), ""); err == nil {
		t.Error("a folder without a repository has a key")
	}
}

func TestAKeyForCommentsIsDueAfterAWeek(t *testing.T) {
	const day = 24 * time.Hour
	for _, c := range []struct {
		age time.Duration
		due bool
	}{{time.Minute, false}, {6 * day, false}, {8 * day, true}, {-day, false}, {-30 * day, true}} {
		host := testrepo.New(t, "a.txt", "a\n")
		bo := member(t, host, testrepo.Read)
		at := time.Now().Add(-c.age).Format(time.RFC3339)
		t.Setenv("GIT_COMMITTER_DATE", at)
		renew(t, member(t, host, testrepo.Write), "")
		found, err := boardkey.Find(t.Context(), bo)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := boardkey.ReadComments(t.Context(), bo, found.Comments); err != nil || got.Due() != c.due {
			t.Errorf("a key made at %s is due: %v, %v, want %v", at, got.Due(), err, c.due)
		}
	}
}

// What an error says is logged, and a key is not.
func TestAnErrorDoesNotNameAKey(t *testing.T) {
	host := testrepo.New(t, "a.txt", "a\n")
	bo := member(t, host, testrepo.Write)
	renew(t, bo, "")
	const none = "1234567890123456789012345678901234567890"
	for _, run := range []func() (boardkey.Comments, error){
		func() (boardkey.Comments, error) { return boardkey.ReadComments(t.Context(), bo, none) },
		func() (boardkey.Comments, error) { return boardkey.RenewComments(t.Context(), bo, none) },
	} {
		if _, err := run(); err == nil || strings.Contains(err.Error(), none) {
			t.Errorf("the error is %v", err)
		}
	}
}
