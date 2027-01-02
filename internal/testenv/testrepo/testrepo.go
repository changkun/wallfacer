// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package testrepo makes git repositories for tests. The first of each kind is
// made with git and the others are copies of its files, because the calls of git
// would take most of the time of a test.
package testrepo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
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
		Git(t, dir, "add", ".")
		Git(t, dir, "commit", "-q", "-m", "init")
	}).copyTo(t, dir)
	return dir
}

// Init makes dir a repository on the branch main without a commit. The files in
// it stay.
func Init(t testing.TB, dir string) {
	t.Helper()
	made(t, "", func(dir string) { initialize(t, dir) }).copyTo(t, dir)
}

// Commit makes a commit without a change on the branch main for each of the subjects, all of them
// with one start of git.
func Commit(t testing.TB, dir string, subjects ...string) {
	t.Helper()
	var stream strings.Builder
	for i, subject := range subjects {
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter a <a@example.com> now\ndata %d\n%s\n", len(subject), subject)
		if i == 0 {
			stream.WriteString("from refs/heads/main^0\n")
		}
	}
	cmd := exec.CommandContext(t.Context(), "git", "-C", dir, "fast-import", "--quiet", "--date-format=now")
	cmd.Stdin = strings.NewReader(stream.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make %d commits: %v\n%s", len(subjects), err, out)
	}
}

// Command returns a command line that runs a script in the repository dir and in its
// worktrees, with what follows the line as its arguments. A server gives such a line to
// the shell of the system, which is cmd on Windows, while git runs the script with sh
// everywhere. A repository has one at a time.
func Command(t testing.TB, dir, script string) string {
	t.Helper()
	// In a worktree git tells the script which repository it works on.
	Configure(t, dir, "alias.from-test", "!f() { unset GIT_DIR GIT_WORK_TREE GIT_PREFIX; "+script+"; }; f")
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
	Configure(t, dir,
		"remote.origin.url", address,
		"remote.origin.fetch", ofOrigin,
		// The second argument is what git runs at the host.
		"core.sshCommand", "f() { case \"$2\" in git-receive-pack*) "+write+";; *) "+read+";; esac; }; f",
		"ssh.variant", "simple") // else git asks the function which ssh it is
}

// Tip returns the commit that a branch of the repository dir is at, or the one that is checked out,
// which is "HEAD".
func Tip(t testing.TB, dir, branch string) string {
	t.Helper()
	if branch != "HEAD" {
		branch = "refs/heads/" + branch
	}
	commit, err := gitref.Tip(t.Context(), dir, branch)
	must(t, err)
	if commit == "" {
		t.Fatalf("%s has no commit at %s", dir, branch)
	}
	return commit
}

const ofOrigin = "+refs/heads/*:refs/remotes/origin/*"

// Publish gives the repository dir a remote that has the branch which is checked out, as the
// first push does, and returns the folder of the remote.
func Publish(t testing.TB, dir string) (origin string) {
	t.Helper()
	origin, repo := t.TempDir(), filepath.Join(dir, ".git")
	head, err := os.ReadFile(filepath.Join(repo, "HEAD"))
	must(t, err)
	branch := strings.TrimSpace(strings.TrimPrefix(string(head), "ref: refs/heads/"))
	commit, err := os.ReadFile(filepath.Join(repo, "refs", "heads", branch))
	must(t, err)
	must(t, os.CopyFS(filepath.Join(origin, "objects"), os.DirFS(filepath.Join(repo, "objects"))))
	template{
		{path: "hooks"}, // for the rules of a test
		{path: path.Dir("refs/heads/" + branch)},
		{path: "HEAD", content: head},
		{path: "refs/heads/" + branch, content: commit},
		{path: "config", content: []byte("[core]\n\trepositoryformatversion = 0\n\tbare = true\n" + tidiesNothing)},
	}.copyTo(t, origin)
	template{
		{path: path.Dir("refs/remotes/origin/" + branch)},
		{path: "refs/remotes/origin/" + branch, content: commit},
	}.copyTo(t, repo)
	Configure(t, dir,
		"remote.origin.url", origin,
		"remote.origin.fetch", ofOrigin,
		"branch."+branch+".remote", "origin",
		"branch."+branch+".merge", "refs/heads/"+branch)
	return origin
}

// Configure gives settings of the repository dir, each a name with a value after it, the value
// that they have from now on, as git config does.
func Configure(t testing.TB, dir string, settings ...string) {
	t.Helper()
	repo := filepath.Join(dir, ".git")
	if link, err := os.ReadFile(repo); err == nil { // the copy of a task has a file that names its repository
		repo = strings.TrimSpace(strings.TrimPrefix(string(link), "gitdir: "))
	}
	file := filepath.Join(repo, "config")
	content, err := os.ReadFile(file)
	must(t, err)
	lines := strings.SplitAfter(string(content), "\n")
	for setting := range slices.Chunk(settings, 2) {
		section, key, _ := strings.Cut(setting[0], ".")
		if part, last, ok := strings.CutLast(key, "."); ok { // of a remote, a branch or an address
			section, key = section+" \""+escaped.Replace(part)+"\"", last
		}
		header := "[" + section + "]\n"
		lines = append(without(lines, header, key), header, "\t"+key+" = \""+escaped.Replace(setting[1])+"\"\n")
	}
	// At once, as git writes it: a server that the test has started can read the file meanwhile.
	must(t, wholefile.Write(file, []byte(strings.Join(lines, "")), 0o644))
}

var escaped = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// without returns the lines of a file of settings without a key in the sections with a header.
func without(lines []string, header, key string) (rest []string) {
	inside := false
	for _, line := range lines {
		if strings.HasPrefix(line, "[") {
			inside = line == header
		}
		if !inside || !strings.HasPrefix(line, "\t"+key+" =") {
			rest = append(rest, line)
		}
	}
	return rest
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
` + tidiesNothing

const tidiesNothing = `[maintenance]
	auto = false
[gc]
	auto = 0
`

func initialize(t testing.TB, dir string) {
	t.Helper()
	// Without the sample hooks a copy is a dozen small files.
	Git(t, dir, "init", "-q", "--template=", "-b", "main")
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString(config)
	must(t, errors.Join(err, f.Close()))
}

// Git runs git in a folder and returns what it prints, without the spaces around it.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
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
		file := filepath.Join(dir, f.path)
		if f.content == nil {
			must(t, os.MkdirAll(file, 0o755))
		} else {
			must(t, os.WriteFile(file, f.content, 0o644))
		}
	}
}
