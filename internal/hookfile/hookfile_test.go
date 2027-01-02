// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hookfile_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func write(t *testing.T, folder, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, hookfile.Name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, folder, commit string) *hookfile.File {
	t.Helper()
	f, err := hookfile.Read(t.Context(), computer.New(), folder, commit)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// of returns the file with a content, in a folder of its own.
func of(t *testing.T, content string) *hookfile.File {
	t.Helper()
	folder := t.TempDir()
	write(t, folder, content)
	return read(t, folder, "")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := cmdexec.Git(dir, args...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRead_TheHooksOfAFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		content string
		want    hooks.Hooks
	}{
		"each of its keys": {`
# What runs for a task.
hooks:
  made:
    - {run: npm ci, within: ./frontend/, again: [frontend/package-lock.json], minutes: 5}
  done:
    - run: "make lint"
      windows: 'build.cmd lint'
      name: Lint
    - ask: |
        Look at the names.

        Are they plain?
      changes: true
      model: haiku
`, hooks.Hooks{
			hooks.Made: {{Run: "npm ci", Within: "frontend", Again: []string{"frontend/package-lock.json"}, Minutes: 5}},
			hooks.Done: {{Run: "make lint", Windows: "build.cmd lint", Name: "Lint"}, {Ask: "Look at the names.\n\nAre they plain?", Changes: true, Model: "haiku"}},
		}},
		"a moment at which nothing runs": {"hooks: {landing: []}", hooks.Hooks{hooks.Landing: {}}},
		"a moment without a value":       {"hooks:\n  landing:\n", hooks.Hooks{}},
		"nothing":                        {"", hooks.Hooks{}},
		"only a remark":                  {"# later\n", hooks.Hooks{}},
		"as Windows writes it":           {"\uFEFFhooks:\r\n  done:\r\n    - run: make\r\n", hooks.Hooks{hooks.Done: {{Run: "make"}}}},
		"with an anchor":                 {"hooks:\n  done: &all [{run: make}]\n  landing: *all\n", hooks.Hooks{hooks.Done: {{Run: "make"}}, hooks.Landing: {{Run: "make"}}}},
	} {
		if got := of(t, c.content); got.Fault != "" || !reflect.DeepEqual(got.Hooks, c.want) {
			t.Errorf("%s: got %#v, %q", name, got.Hooks, got.Fault)
		}
	}
}

// A person reads one sentence that says what to change, and nothing of the file is taken.
func TestRead_WhyAFileCannotBeUsed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ content, want string }{
		"an unknown key":                  {"hooks: {}\npreview: {}\n", "Line 2 of wallfacer.yaml has the unknown key “preview”."},
		"an unknown key of a hook":        {"hooks:\n  done:\n    - run: make\n      runs: make\n", "Line 4 of wallfacer.yaml has the unknown key “runs”."},
		"variables of the person":         {"hooks:\n  landed:\n    - run: make deploy\n      variables: ~/deploy.env\n", "Line 4 of wallfacer.yaml has the unknown key “variables”."},
		"an unknown moment":               {"hooks: {maed: [{run: make}]}", "wallfacer.yaml has the unknown key “maed” in its hooks."},
		"no YAML":                         {"hooks:\n  done: [\n", "wallfacer.yaml is not valid YAML, see line 2."},
		"a key twice":                     {"hooks:\n  done: []\n  done: [{run: make}]\n", "Line 3 of wallfacer.yaml has the key “done” a second time."},
		"a text for a list":               {"hooks:\n  done: make\n", "Line 2 of wallfacer.yaml has a value that does not belong there."},
		"a list for a text":               {"hooks:\n  done:\n    - run: [make]\n", "Line 3 of wallfacer.yaml has a value that does not belong there."},
		"only a text":                     {"make check", "Line 1 of wallfacer.yaml has a value that does not belong there."},
		"another document":                {"hooks: {}\n---\nhooks: {done: [{run: make}]}\n", "wallfacer.yaml has more than one document."},
		"what cannot be seen":             {"# a\nhooks: {done: [{run: \"ma\u200bke\"}]}", "Line 2 of wallfacer.yaml has an invisible character (U+200B)."},
		"in a remark":                     {"# a\u202eb\nhooks: {}", "Line 1 of wallfacer.yaml has an invisible character (U+202E)."},
		"written with an escape":          {"hooks:\n  done:\n    - run: \"make\\u202e\"", "The value in line 3 of wallfacer.yaml has an invisible character (U+202E)."},
		"written as bytes":                {"hooks: {done: [{run: !!binary bWFrZQ==}]}", "Line 1 of wallfacer.yaml has a value that does not belong there."},
		"no UTF-8":                        {"hooks: {}\n# \xff", "wallfacer.yaml is not a text in UTF-8."},
		"too large":                       {"#" + strings.Repeat(" ", 64<<10), "wallfacer.yaml is larger than 64 KB."},
		"a hook without a command":        {"hooks: {done: [{run: make}, {name: Lint}]}", "Hook 2 of “done” in wallfacer.yaml is not valid. Enter a command or an instruction."},
		"a hook outside":                  {"hooks: {made: [{run: make, within: ../other}]}", "Hook 1 of “made” in wallfacer.yaml is not valid. The folder must be inside the repository."},
		"an agent before there is a copy": {"hooks: {made: [{ask: Look around}]}", "Hook 1 of “made” in wallfacer.yaml is not valid. An agent cannot work at this moment. Enter a command."},
		"two commands in one":             {"hooks:\n  done:\n    - run: |\n        make lint\n        make test\n", "Hook 1 of “done” in wallfacer.yaml is not valid. A command has to be on one line."},
		"too many":                        {"hooks: {done: [" + strings.Repeat("{run: make},", 21) + "]}", "The list “done” in wallfacer.yaml is not valid. No more than 20 hooks can run at the same moment."},
	} {
		if got := of(t, c.content); got.Fault != c.want || len(got.Hooks) != 0 {
			t.Errorf("%s: got %q with %d moments", name, got.Fault, len(got.Hooks))
		}
	}
}

// The version of a commit counts, whatever is in the folder of the person, and also for a folder
// inside of the repository.
func TestRead_OfACommit(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "app/a.txt", "a")
	if f := read(t, repo, "HEAD"); f != nil {
		t.Fatalf("a repository without the file has %+v", f)
	}
	write(t, repo, "hooks: {done: [{run: first}]}")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "hooks")
	first := git(t, repo, "rev-parse", "HEAD")
	write(t, repo, "hooks: {done: [{run: second}]}")
	git(t, repo, "commit", "-q", "-a", "-m", "other hooks")
	write(t, repo, "hooks: {done: [{run: third}]}")

	inside := filepath.Join(repo, "app")
	for _, c := range []struct{ folder, commit, want string }{{repo, first, "first"}, {repo, "main", "second"}, {inside, first, "first"}, {repo, "", "third"}} {
		if f := read(t, c.folder, c.commit); f == nil || f.Hooks[hooks.Done][0].Run != c.want {
			t.Errorf("%s at %q has %+v, want %s", c.folder, c.commit, f, c.want)
		}
	}
	if f := read(t, inside, ""); f != nil {
		t.Errorf("the folder has %+v", f)
	}
	if f, err := hookfile.Read(t.Context(), computer.New(), repo, "no-such-branch"); err == nil {
		t.Errorf("a commit that is not there has %+v", f)
	}
}

// A commit is looked at once, also when it has no file, and a branch each time.
func TestRead_TheSameCommitAgain(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "a.txt", t.Name())
	without := git(t, repo, "rev-parse", "HEAD")
	commit := func(command string) string {
		write(t, repo, "hooks: {done: [{run: "+command+"}]}")
		git(t, repo, "add", ".")
		git(t, repo, "commit", "-q", "-m", command)
		return git(t, repo, "rev-parse", "HEAD")
	}
	want := func(commit, command string) {
		t.Helper()
		got := ""
		if f := read(t, repo, commit); f != nil {
			got = f.Hooks[hooks.Done][0].Run
		}
		if got != command {
			t.Errorf("%s has the hook %q, want %q", commit, got, command)
		}
	}
	want(without, "")
	want("main", "")
	with := commit("first")
	want(with, "first")
	want("main", "first")
	commit("second")
	want("main", "second")
	if err := os.RemoveAll(filepath.Join(repo, ".git", "objects")); err != nil {
		t.Fatal(err)
	}
	want(without, "")
	want(with, "first")
}

func TestRead_WhatIsNoFile(t *testing.T) {
	t.Parallel()
	const want = "wallfacer.yaml has to be a file, not a folder or a link."
	repo := testrepo.New(t, hookfile.Name+"/a.txt", "a")
	if f := read(t, repo, "HEAD"); f == nil || f.Fault != want {
		t.Errorf("a folder in a commit is read as %+v", f)
	}
	if f := read(t, repo, ""); f == nil || f.Fault != want {
		t.Errorf("a folder is read as %+v", f)
	}
	link := testrepo.New(t, "a.txt", "hooks: {done: [{run: make}]}")
	object := git(t, link, "rev-parse", "HEAD:a.txt")
	git(t, link, "update-index", "--add", "--cacheinfo", "120000,"+object+","+hookfile.Name)
	git(t, link, "commit", "-q", "-m", "a link")
	if f := read(t, link, "HEAD"); f == nil || f.Fault != want {
		t.Errorf("a link is read as %+v", f)
	}
	large := testrepo.New(t, hookfile.Name, "#"+strings.Repeat("a", 64<<10))
	if f := read(t, large, "HEAD"); f == nil || f.Fault != "wallfacer.yaml is larger than 64 KB." {
		t.Errorf("a large file is read as %+v", f)
	}
}

// The mark that some editors write at the beginning counts as well, in a commit and on the disk.
func TestRead_TooLargeWithAMark(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, hookfile.Name, "\uFEFFhooks: {done: [{run: make}]}\n#"+strings.Repeat("a", 64<<10))
	for _, commit := range []string{"HEAD", ""} {
		if f := read(t, repo, commit); f == nil || f.Fault != "wallfacer.yaml is larger than 64 KB." {
			t.Errorf("at %q it is read as %+v", commit, f)
		}
	}
}

// Nobody reads a file that is too large, and still its versions are told from each other.
func TestRead_VersionsThatAreTooLarge(t *testing.T) {
	t.Parallel()
	const line = "#"
	repo := testrepo.New(t, hookfile.Name, line+strings.Repeat("a", 64<<10))
	seen := map[string]string{}
	for _, letter := range []string{"a", "b"} {
		write(t, repo, line+strings.Repeat(letter, 64<<10))
		git(t, repo, "commit", "-q", "--allow-empty", "-a", "-m", letter)
		for _, commit := range []string{"HEAD", ""} {
			f := read(t, repo, commit)
			if f == nil || f.Fault != "wallfacer.yaml is larger than 64 KB." || len(f.Hooks) != 0 {
				t.Fatalf("with %s at %q it is read as %+v", letter, commit, f)
			}
			for _, in := range []*hookfile.File{f, f.In("/elsewhere")} {
				if before, known := seen[in.Sum]; known {
					t.Errorf("with %s at %q in %s it is the same version as with %s", letter, commit, in.Folder, before)
				}
				seen[in.Sum] = letter
			}
		}
	}
}

// The same file means something else in another folder.
func TestFile_SumIsOfTheFolderAndTheContent(t *testing.T) {
	t.Parallel()
	const content = "hooks: {done: [{run: make}]}\n"
	f := of(t, content)
	want := sha256.Sum256([]byte(f.Folder + "\n" + content))
	if f.Sum != hex.EncodeToString(want[:]) {
		t.Errorf("got %s", f.Sum)
	}
	if other := of(t, content); other.Sum == f.Sum {
		t.Error("the same file in two folders has one sum")
	}
}
