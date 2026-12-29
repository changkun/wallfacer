// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// Upstream returns the name that the branch has on the remote, which is its own
// name unless the person has set another one.
func Upstream(ctx context.Context, repo, branch string) string {
	set, known := readFollowed(repo, branch)
	if !known {
		set = askFollowed(ctx, repo, branch)
	}
	if name, ok := strings.CutPrefix(set.merge, "refs/heads/"); ok && set.remote == "origin" {
		return name
	}
	return branch
}

// followed is what the settings of a repository say about the branch of a remote that one of its
// own follows. Without such settings it is empty.
type followed struct{ remote, merge string }

func (f *followed) set(name, value string) { // of several the last one counts
	switch strings.ToLower(name) {
	case "remote":
		f.remote = value
	case "merge":
		f.merge = value
	}
}

func askFollowed(ctx context.Context, repo, branch string) (set followed) {
	of := "branch." + branch + "."
	out, err := cmdexec.Git(repo, "config", "--get-regexp", "^"+regexp.QuoteMeta(of)+"(remote|merge)$").WithContext(ctx).Output()
	if err != nil { // also when there is none
		return followed{}
	}
	for _, line := range lines(out) {
		key, value, _ := strings.Cut(line, " ")
		set.set(strings.TrimPrefix(key, of), value)
	}
	return set
}

var (
	// aBranch begins what is about a branch, and ofBranch is one setting in it, as git writes both. It
	// puts a value between quotation marks when that has a character with another meaning.
	aBranch  = regexp.MustCompile(`^\[branch "([^"\\]+)"\]$`)
	ofBranch = regexp.MustCompile(`^\t([\w-]+) = (?:"([^"\\]*)"|([^\s"\\#;]+))$`)
	// byHand is another way to begin it, which can be anywhere in a line.
	byHand = regexp.MustCompile(`(?i)\[\s*branch`)
	// elsewhere is what makes a line go on in the next one, or has settings in another file.
	elsewhere = regexp.MustCompile(`(?i)\\\r?\n|include|worktreeconfig`)
)

// readFollowed is askFollowed without the start of a git, which takes much longer, above all on
// Windows. It is known when the settings of the repository say it as git writes them. That a
// person has a setting for a branch in the file for all their repositories is not looked for.
func readFollowed(repo, branch string) (set followed, known bool) {
	at, ok := gitfolder.Beside(repo)
	if !ok {
		return followed{}, false
	}
	settings, err := os.ReadFile(filepath.Join(at.Common, "config"))
	if err != nil || elsewhere.Match(settings) {
		return followed{}, false
	}
	var about string // the branch that the lines are about
	for line := range strings.Lines(string(settings)) {
		line = strings.TrimSuffix(line, "\n")
		begins, setting := aBranch.FindStringSubmatch(line), ofBranch.FindStringSubmatch(line)
		switch {
		case begins != nil:
			about = begins[1]
		case byHand.MatchString(line):
			return followed{}, false
		case strings.HasPrefix(line, "["):
			about = ""
		case about != branch:
		case setting != nil:
			set.set(setting[1], setting[2]+setting[3])
		default:
			return followed{}, false
		}
	}
	return set, true
}
