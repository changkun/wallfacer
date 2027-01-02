// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boardkey_test

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

const address = "git@example.com:acme/app.git"

// in returns the repository of a folder.
func in(folder string) place.Repository { return computer.New().Repository(folder) }

// member returns a copy of a repository at a host, for somebody with this access to it.
func member(t *testing.T, host string, access testrepo.Access) string {
	t.Helper()
	folder := testrepo.New(t, "a.txt", "a\n")
	testrepo.Behind(t, folder, address, host, access)
	return folder
}

func TestAKeyIsReadByWhoCanReadTheRepository(t *testing.T) {
	ctx, host := t.Context(), testrepo.New(t, "a.txt", "a\n")
	ada, bo := member(t, host, testrepo.Write), member(t, host, testrepo.Read)
	put := func(was string) string {
		t.Helper()
		key, err := boardkey.Put(ctx, in(ada), "b1", was)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	is := func(want map[string]string) {
		t.Helper()
		if keys, err := boardkey.Find(ctx, in(bo)); err != nil || !maps.Equal(keys.Boards, want) || keys.Comments != "" {
			t.Fatalf("keys = %v, %v, want %v", keys, err, want)
		}
	}
	is(nil)
	first := put("")
	is(map[string]string{"b1": first})
	second := put(first)
	if first == second {
		t.Error("the new key is the last one")
	}
	is(map[string]string{"b1": second})

	// It is among no branches, and says nothing about who made it.
	out, err := exec.CommandContext(ctx, "git", "-C", host, "for-each-ref", "--format=%(refname) %(authorname) %(authoremail)").Output()
	if want := "refs/heads/main Test <test@example.com>\nrefs/wallfacer/access/b1 Wallfacer <wallfacer@localhost>"; err != nil || strings.TrimSpace(string(out)) != want {
		t.Errorf("the host has %q, %v", out, err)
	}
	if _, err := boardkey.Put(ctx, in(ada), "b1", first); !isRefused(err) {
		t.Errorf("a key that somebody else has made since was overwritten: %v", err)
	}
	if err := in(ada).RemoveKey(ctx, "b1", second); err != nil {
		t.Fatal(err)
	}
	is(nil)

	testrepo.Behind(t, bo, address, host, testrepo.Nothing)
	if _, err := boardkey.Find(ctx, in(bo)); err == nil {
		t.Error("somebody whom the host refuses can read keys")
	}
}

func isRefused(err error) bool {
	_, ok := errors.AsType[*place.Refused](err)
	return ok
}

func TestWhoMayNotPushMakesNoKey(t *testing.T) {
	host := testrepo.New(t, "a.txt", "a\n")
	if _, err := boardkey.Put(t.Context(), in(member(t, host, testrepo.Read)), "b1", ""); err == nil {
		t.Error("somebody who may only read has made a key")
	}
	if _, err := boardkey.Put(t.Context(), in(t.TempDir()), "b1", ""); err == nil {
		t.Error("a folder without a repository has a key")
	}
}

// The databases of servers have the hashes of keys, so a key has the same one in every version.
func TestHash(t *testing.T) {
	if got, want := boardkey.Hash("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; got != want {
		t.Errorf("the hash is %s, want %s", got, want)
	}
}
