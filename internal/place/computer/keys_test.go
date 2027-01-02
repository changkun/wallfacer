// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestRepository_Address(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	is := func(when, want string) {
		t.Helper()
		if got := computer.New().Repository(folder).Address(); got != want {
			t.Errorf("%s the address is %q, want %q", when, got, want)
		}
	}
	is("outside of a repository", "")
	testrepo.Init(t, folder)
	is("without a remote", "")
	git(t, folder, "remote", "add", "origin", "git@github.com:acme/widgets.git")
	is("with a remote", "git@github.com:acme/widgets.git")
}

// most is more keys than any test makes.
const most = 10

// keyring returns a folder whose person has this access to the repository host.
func keyring(t *testing.T, host string, access testrepo.Access) (string, place.Repository) {
	t.Helper()
	folder := testrepo.New(t, "a.txt", "a\n")
	testrepo.Behind(t, folder, "git@example.com:acme/app.git", host, access)
	return folder, computer.New().Repository(folder)
}

func wantKeys(t *testing.T, repo place.Repository, want map[string]string) {
	t.Helper()
	if got, err := repo.Keys(t.Context()); err != nil || !maps.Equal(got, want) {
		t.Errorf("the keys are %v (%v), want %v", got, err, want)
	}
}

func TestRepository_Keys(t *testing.T) {
	t.Parallel()
	ctx, host := t.Context(), testrepo.New(t, "a.txt", "a\n")
	folder, hers := keyring(t, host, testrepo.Write)
	_, his := keyring(t, host, testrepo.Read)
	wantKeys(t, his, nil)

	first, err := hers.PutKey(ctx, "one", "", "This opens a door.")
	must(t, err)
	other, err := hers.PutKey(ctx, "other", "", "This opens a door.")
	must(t, err)
	second, err := hers.PutKey(ctx, "one", first, "This opens a door.")
	must(t, err)
	if first == other || first == second {
		t.Errorf("the keys %s, %s and %s are not all different", first, other, second)
	}
	wantKeys(t, his, map[string]string{"one": second, "other": other})
	if keys, _, err := hers.KeyHistory(ctx, "one", second, most); err != nil || !slices.Equal(keys, []string{second}) {
		t.Errorf("a key that continues none has %v before it (%v)", keys, err)
	}

	// Whoever comes across it reads what it is, and not who has made it.
	said := git(t, host, "log", "-1", "--format=%an <%ae>|%cn <%ce>|%s|%T", "refs/wallfacer/access/one")
	if want := "Wallfacer <wallfacer@localhost>|Wallfacer <wallfacer@localhost>|This opens a door.|" + git(t, host, "mktree"); said != want {
		t.Errorf("the key says %q, want %q", said, want)
	}
	if refs := git(t, folder, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main" {
		t.Errorf("the person sees %q", refs)
	}

	must(t, hers.RemoveKey(ctx, "one", second))
	wantKeys(t, his, map[string]string{"other": other})

	_, nobody := keyring(t, host, testrepo.Nothing)
	if keys, err := nobody.Keys(ctx); err == nil {
		t.Errorf("who cannot read the repository finds %v", keys)
	}
}

func TestRepository_KeyHistory(t *testing.T) {
	t.Parallel()
	ctx, host := t.Context(), testrepo.New(t, "a.txt", "a\n")
	_, hers := keyring(t, host, testrepo.Write)
	folder, his := keyring(t, host, testrepo.Write)

	var all []string // from the newest to the oldest
	for range 3 {
		was := ""
		if len(all) > 0 {
			was = all[0]
		}
		keys, made, err := hers.ContinueKey(ctx, "one", was, "This opens a door.", most)
		must(t, err)
		if len(keys) != len(all)+1 || !slices.Equal(keys[1:], all) {
			t.Fatalf("the keys are %v, want another one before %v", keys, all)
		}
		if time.Since(made).Abs() > time.Minute {
			t.Errorf("a new key was made at %s", made)
		}
		all = keys
	}
	reads := func(when string, most int, want []string) {
		t.Helper()
		if keys, made, err := his.KeyHistory(ctx, "one", all[0], most); err != nil || !slices.Equal(keys, want) || made.IsZero() {
			t.Errorf("%s the keys are %v of %s (%v), want %v", when, keys, made, err, want)
		}
	}
	reads("in another folder", most, all)
	reads("when two are enough", 2, all[:2])

	// git forgets them after a while, and the person sees nothing of it.
	git(t, folder, "prune", "--expire=now")
	reads("after git has tidied up", most, all)
	if refs := git(t, folder, "for-each-ref", "--format=%(refname)"); refs != "refs/heads/main" {
		t.Errorf("the person sees %q", refs)
	}
	if _, err := os.Stat(filepath.Join(folder, ".git", "FETCH_HEAD")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the person sees a fetch that was not theirs: %v", err)
	}
	testrepo.Behind(t, folder, "git@example.com:acme/app.git", host, testrepo.Nothing)
	reads("without the host", most, all)

	// A folder that has never seen a key can continue it.
	_, third := keyring(t, host, testrepo.Write)
	if keys, _, err := third.ContinueKey(ctx, "one", all[0], "This opens a door.", most); err != nil || len(keys) != 4 || !slices.Equal(keys[1:], all) {
		t.Errorf("continued elsewhere the keys are %v (%v), want another one before %v", keys, err, all)
	}
}

var anyKey = regexp.MustCompile("[0-9a-f]{40}")

// Who replaces a key that is not there any more is told so, and no error can be used as a key.
func TestRepository_KeysNotTaken(t *testing.T) {
	t.Parallel()
	ctx, host := t.Context(), testrepo.New(t, "a.txt", "a\n")
	_, repo := keyring(t, host, testrepo.Write)
	first, err := repo.PutKey(ctx, "one", "", "This opens a door.")
	must(t, err)
	present, _, err := repo.ContinueKey(ctx, "one", first, "This opens a door.", most)
	must(t, err)

	fails := func(what string, err error) *place.Refused {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: there is no error", what)
		}
		refused, _ := errors.AsType[*place.Refused](err)
		if text := err.Error(); anyKey.MatchString(text) || refused != nil && anyKey.MatchString(refused.Output) {
			t.Errorf("%s: the error names a key: %s", what, text)
		}
		return refused
	}
	put := func(repo place.Repository, was string) error {
		_, err := repo.PutKey(ctx, "one", was, "This opens a door.")
		return err
	}
	goOn := func(repo place.Repository, was string) error {
		_, _, err := repo.ContinueKey(ctx, "one", was, "This opens a door.", most)
		return err
	}
	for what, err := range map[string]error{
		"put in the place of an old one": put(repo, first), "put where one is": put(repo, ""),
		"continued from an old one": goOn(repo, first), "continued from none": goOn(repo, ""),
		"an old one taken away": repo.RemoveKey(ctx, "one", first),
	} {
		refused := fails(what, err)
		if refused == nil || !refused.Moved || !strings.HasPrefix(err.Error(), "the remote refused the push: ") {
			t.Errorf("%s: %v", what, err)
		}
	}
	wantKeys(t, repo, map[string]string{"one": present[0]})

	const none = "1234567890123456789012345678901234567890"
	fails("put in the place of one that never was", put(repo, none))
	fails("continued from one that never was", goOn(repo, none))
	fails("one that never was taken away", repo.RemoveKey(ctx, "one", none))
	_, _, err = repo.KeyHistory(ctx, "one", none, most)
	fails("the history of one that never was", err)
	_, _, err = repo.KeyHistory(ctx, "none", none, most)
	fails("the history under a name without a key", err)

	_, reader := keyring(t, host, testrepo.Read)
	outside := computer.New().Repository(t.TempDir())
	for what, repo := range map[string]place.Repository{"who may only read": reader, "outside of a repository": outside} {
		if refused := fails(what, put(repo, "")); refused != nil {
			t.Errorf("%s: a host that was not asked has refused a key: %v", what, refused)
		}
		fails(what, goOn(repo, ""))
	}

	// A host can take keys from nobody.
	hook := filepath.Join(host, ".git", "hooks", "pre-receive")
	must(t, os.MkdirAll(filepath.Dir(hook), 0o700))
	must(t, os.WriteFile(hook, []byte("#!/bin/sh\necho 'no keys here' >&2\nexit 1\n"), 0o700)) //nolint:gosec // git runs it
	if refused := fails("the host takes none", put(repo, present[0])); refused == nil || refused.Moved || !strings.Contains(refused.Output, "no keys here") {
		t.Errorf("a host that takes no keys says %v", refused)
	}
	wantKeys(t, repo, map[string]string{"one": present[0]})
}
