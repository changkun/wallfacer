// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package testrepo makes git repositories for tests. The first of each kind is
// made with git and the others are copies of its files, because the calls of git
// would take most of the time of a test.
package testrepo

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// New returns a repository on the branch main with one commit, "init", of a
// single file.
func New(t testing.TB, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	made(t, name+"\x00"+content, func(dir string) {
		initialize(t, dir)
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "init")
	}).copyTo(t, dir)
	return dir
}

// Init makes dir a repository on the branch main without a commit. The files in
// it stay.
func Init(t testing.TB, dir string) {
	t.Helper()
	made(t, "", func(dir string) { initialize(t, dir) }).copyTo(t, dir)
}

// Command returns a command line that runs a script in the repository dir and in its
// worktrees, with what follows the line as its arguments. A server gives such a line to
// the shell of the system, which is cmd on Windows, while git runs the script with sh
// everywhere. A repository has one at a time.
func Command(t testing.TB, dir, script string) string {
	t.Helper()
	// In a worktree git tells the script which repository it works on.
	git(t, dir, "config", "alias.from-test", "!f() { unset GIT_DIR GIT_WORK_TREE GIT_PREFIX; "+script+"; }; f")
	return "git from-test"
}

// AtHost gives the repository dir an address at a host, such as
// "git@example.com:acme/app.git", where it can be read and written, or not even read. The
// host has what is in dir.
func AtHost(t testing.TB, dir, address string, readable bool) {
	t.Helper()
	access := Nothing
	if readable {
		access = Write
	}
	Behind(t, dir, address, dir, access)
}

// Access is what a host lets the person of a repository do.
type Access int

// The kinds of access.
const (
	Nothing Access = iota
	Read
	Write
)

// Behind gives the repository dir an address at a host, which has what is in the repository
// host. It can be called again when the access changes. The host is a function of the shell
// in the place of ssh, so nothing leaves the computer.
func Behind(t testing.TB, dir, address, host string, access Access) {
	t.Helper()
	const no = "echo 'ERROR: Repository not found.' >&2; return 1"
	read, write := no, no
	if access >= Read {
		read = "git upload-pack '" + filepath.ToSlash(host) + "'"
	}
	if access >= Write {
		write = "git receive-pack '" + filepath.ToSlash(host) + "'"
	}
	git(t, dir, "config", "remote.origin.url", address)
	git(t, dir, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	// The second argument is what git runs at the host.
	git(t, dir, "config", "core.sshCommand", "f() { case \"$2\" in git-receive-pack*) "+write+";; *) "+read+";; esac; }; f")
	git(t, dir, "config", "ssh.variant", "simple") // else git asks the function which ssh it is
}

// With the default of Git for Windows, a file comes back from the stash with
// other line endings than the test wrote. After a commit git tidies up in a
// process of its own, while the test already copies or removes the folder.
const config = `[user]
	name = Test
	email = test@example.com
[commit]
	gpgsign = false
[core]
	autocrlf = false
[maintenance]
	auto = false
[gc]
	auto = 0
`

func initialize(t testing.TB, dir string) {
	t.Helper()
	// Without the sample hooks a copy is a dozen small files.
	git(t, dir, "init", "-q", "--template=", "-b", "main")
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString(config)
	must(t, errors.Join(err, f.Close()))
}

func git(t testing.TB, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// entry is a file, or a folder when content is nil.
type entry struct {
	path    string
	content []byte
}

// template holds the files of a repository, each folder before what is in it.
type template []entry

var (
	mu        sync.Mutex
	templates = map[string]template{}
)

// made returns the repository of that kind and makes it the first time.
func made(t testing.TB, kind string, fill func(dir string)) template {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	if found, ok := templates[kind]; ok {
		return found
	}
	dir := t.TempDir()
	fill(dir)
	var files template
	must(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			files = append(files, entry{path: rel})
			return nil
		}
		content, err := os.ReadFile(path)
		files = append(files, entry{path: rel, content: append([]byte{}, content...)})
		return err
	}))
	templates[kind] = files
	return files
}

func (files template) copyTo(t testing.TB, dir string) {
	t.Helper()
	for _, f := range files {
		path := filepath.Join(dir, f.path)
		if f.content == nil {
			must(t, os.MkdirAll(path, 0o755))
		} else {
			must(t, os.WriteFile(path, f.content, 0o644))
		}
	}
}
