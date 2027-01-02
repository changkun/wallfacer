// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitblame"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// ownSettings keep what a person has set for their own repositories away from one of Wallfacer: a
// hook or a key that asks for a password would end every commit. The name is for a person who has
// none. A backup has no empty directories, and git needs those that packing leaves empty.
const ownSettings = `[user]
	name = Specs
	email = specs@localhost
[core]
	hooksPath = none
	autocrlf = false
	excludesFile =
[commit]
	gpgSign = false
[gc]
	auto = 0
[maintenance]
	auto = false
`

// Keep writes all settings at once, because a start of git for each takes longer than the rest.
func (r repository) Keep(ctx context.Context, begin string) error {
	folder := string(r)
	if r.HasCommit() && gitfolder.IsTop(ctx, folder) {
		return nil
	}
	git := func(args ...string) error {
		if out, err := cmdexec.Git(folder, args...).WithContext(ctx).Combined(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, out)
		}
		return nil
	}
	if err := git("init", "--quiet", "--template="); err != nil {
		return err
	}
	config := filepath.Join(folder, ".git", "config")
	made, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	if err := wholefile.Write(config, append(made, ownSettings...), 0o644); err != nil {
		return err
	}
	return git("commit", "--quiet", "--allow-empty", "--message", begin)
}

func (r repository) Person(ctx context.Context) place.Person {
	return place.Person(workcopy.PersonOf(ctx, string(r)))
}

// --- Commits ---

func (r repository) HasCommit() bool { return gitref.HasCommit(string(r)) }

func (r repository) Commit(ctx context.Context, name string) (string, error) {
	return gitref.Tip(ctx, string(r), name)
}

func (r repository) First(ctx context.Context) (string, error) {
	if !r.HasCommit() {
		return "", nil
	}
	out, err := cmdexec.Git(string(r), "rev-list", "--max-parents=0", "HEAD").WithContext(ctx).Output()
	if err != nil {
		return "", err
	}
	roots := strings.Fields(out) // several when histories were joined, the oldest last
	return roots[len(roots)-1], nil
}

// Log reads the message as an extended expression, whatever a person has set for that: in a basic
// one, a backslash gives a plus sign and a parenthesis a meaning instead of taking it away.
func (r repository) Log(ctx context.Context, which place.Which) ([]place.Logged, error) {
	if !r.HasCommit() {
		return nil, nil
	}
	// A zero ends each field, and a sign that no message has ends each commit.
	args := []string{"log", "--no-show-signature", "--format=%H%x00%P%x00%ct%x00%s%x00%B%x1e"}
	if which.Line != "" {
		args = append(args, "--extended-regexp", "--grep=^"+regexp.QuoteMeta(which.Line))
	}
	if !which.After.IsZero() {
		args = append(args, "--since="+which.After.Format(time.RFC3339))
	}
	if !which.Before.IsZero() {
		args = append(args, "--before="+which.Before.Format(time.RFC3339))
	}
	if which.Most > 0 {
		args = append(args, "--max-count="+strconv.Itoa(which.Most))
	}
	if which.Path != "" {
		args = append(args, "--", which.Path)
	}
	out, err := cmdexec.Git(string(r), args...).WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	var commits []place.Logged
	for record := range strings.SplitSeq(string(out), "\x1e") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x00", 5)
		if len(fields) < 5 {
			continue // what stands behind the last one
		}
		at, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("git log: the time of %s: %w", fields[0], err)
		}
		before, _, _ := strings.Cut(fields[1], " ") // a merge continues several
		commits = append(commits, place.Logged{Hash: fields[0], Before: before, At: time.Unix(at, 0), Subject: fields[3], Message: fields[4]})
	}
	return commits, nil
}

func (r repository) Text(ctx context.Context, commit, file string) ([]byte, error) {
	return cmdexec.Git(string(r), "show", commit+":./"+file).WithContext(ctx).OutputBytes()
}

func (r repository) Added(ctx context.Context, commit, path string) ([]string, error) {
	return r.names(ctx, "diff-tree", "-r", "-z", "--no-commit-id", "--name-only", "--no-renames", "--relative",
		"--diff-filter=A", commit, "--", path)
}

func (r repository) Compare(ctx context.Context, from, to string, files ...string) (c place.Comparison, err error) {
	if from == "" {
		if from, err = gitpatch.EmptyTree(ctx, string(r)); err != nil {
			return c, err
		}
	}
	if len(files) == 0 {
		files = []string{"."}
	}
	what := slices.Concat([]string{from, to, "--"}, files)
	if c.Files, err = r.names(ctx, slices.Concat([]string{"diff", "-z", "--name-only", "--find-renames", "--relative"}, what)...); err != nil {
		return c, err
	}
	c.Patch, c.Cut, err = gitpatch.Read(ctx, string(r), "diff", what...)
	return c, err
}

// names runs a command of git that ends each name with a zero.
func (r repository) names(ctx context.Context, args ...string) ([]string, error) {
	out, err := cmdexec.Git(string(r), args...).WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return byZero(out), nil
}

// byZero returns the names that git has written with a zero behind each.
func byZero(names []byte) []string {
	return strings.FieldsFunc(string(names), func(r rune) bool { return r == 0 })
}

// History compares the address of each author with that of the person, and gives none of them away.
func (r repository) History(ctx context.Context, file string) (place.History, error) {
	blame, err := gitblame.Of(ctx, string(r), file)
	if _, ended := errors.AsType[*exec.ExitError](err); ended && ctx.Err() == nil {
		return place.History{}, nil // git ends with an error for each file that it does not track
	}
	if err != nil {
		return place.History{}, err
	}
	var history place.History
	you := r.Person(ctx).Email
	for _, c := range blame.Commits {
		history.Commits = append(history.Commits, place.Commit{
			Hash: c.Hash, Author: c.Author, IsYou: you != "" && strings.EqualFold(c.Email, you), At: c.At, Subject: c.Subject,
		})
	}
	for _, l := range blame.Lines {
		history.Lines = append(history.Lines, place.Lines(l))
	}
	return history, nil
}

// --- Files ---

func (r repository) Uncommitted(ctx context.Context) (int, error) {
	return gitcommit.Changed(ctx, string(r))
}

func (r repository) Edited(ctx context.Context, path string) ([]place.Edited, error) {
	files, err := gitcommit.Uncommitted(ctx, string(r), []string{path})
	edited := make([]place.Edited, len(files))
	for i, file := range files {
		edited[i].File = file
		if text, err := os.ReadFile(filepath.Join(string(r), filepath.FromSlash(file))); err == nil {
			edited[i].Content = sha256.Sum256(text)
		}
	}
	return edited, err
}

// Outline leaves out what git cannot say, such as in a folder without a commit.
func (r repository) Outline(ctx context.Context, files ...string) string {
	// Git writes other letters than those of ASCII as numbers, unless it is told not to.
	ask := func(args ...string) string {
		out, _ := cmdexec.Git(string(r), slices.Concat([]string{"-c", "core.quotePath=false", "--literal-pathspecs"}, args, []string{"--"}, files)...).
			WithContext(ctx).Output()
		return out
	}
	changed, created := ask("diff", "--stat", "HEAD"), ask("ls-files", "--others")
	if created == "" {
		return changed
	}
	return strings.TrimSpace(changed + "\nNew files:\n" + created)
}

func (r repository) Files(ctx context.Context, ending string) ([]string, error) {
	return r.names(ctx, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ":(icase)*"+ending)
}

func (r repository) Ignores(ctx context.Context, file string) bool {
	return cmdexec.Git(string(r), "check-ignore", "--quiet", "--", file).WithContext(ctx).Run() == nil
}

// --- New commits ---

func (r repository) Save(ctx context.Context, what place.Saving) ([]string, error) {
	var flags []string
	if what.NoHooks {
		flags = append(flags, "--no-verify")
	}
	if what.By == (place.Person{}) {
		what.By = r.Person(ctx)
	}
	return gitcommit.FilesAndEdit(ctx, string(r), workcopy.Person(what.By), what.Message, what.Files, gitcommit.Edit(what.Edit), flags...)
}

func (r repository) Revert(ctx context.Context, commit, message string) ([]string, error) {
	files, err := gitcommit.Revert(ctx, string(r), commit, message)
	switch {
	case errors.Is(err, gitcommit.ErrConflict):
		err = known{err, place.ErrChangedSince}
	case errors.Is(err, gitcommit.ErrEditsStashed):
		err = known{err, place.ErrEditsStashed}
	}
	return files, err
}

// known is an error that has a name at the border.
type known struct {
	error
	name error
}

func (k known) Unwrap() []error { return []error{k.error, k.name} }
