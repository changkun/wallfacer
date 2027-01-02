// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitblame"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/place"
)

func (r repository) Main(ctx context.Context) string {
	if gitorigin.IsSet(ctx, string(r)) {
		return gitbranch.OfRemote(ctx, string(r))
	}
	branch, err := gitbranch.CheckedOut(ctx, string(r))
	if err != nil {
		return "main"
	}
	return branch
}

func (r repository) Tips(ctx context.Context, branch string) (place.Tips, error) {
	at, err := tipsAt(ctx, string(r), branch, branch)
	return place.Tips{Here: at.Here, Remote: at.Remote}, err
}

func (r repository) IsIn(ctx context.Context, commit, history string) bool {
	has, err := gitbranch.Has(ctx, string(r), history, commit)
	return has && err == nil // a commit that is not here is in the history of none
}

func (r repository) IsOn(ctx context.Context, commit, branch string) bool {
	return r.IsIn(ctx, commit, gitbranch.Local(branch))
}

func (r repository) IsSent(ctx context.Context, commit, branch string) bool {
	return r.IsIn(ctx, commit, gitbranch.Remote(branch))
}

func (r repository) Hashes(ctx context.Context) ([]string, error) {
	out, err := cmdexec.Git(string(r), "rev-list", "HEAD").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list the history of %s: %w", r, err)
	}
	return strings.Fields(out), nil
}

func (r repository) FilesAt(ctx context.Context, commit string) ([]string, error) {
	return r.names(ctx, "ls-tree", "-r", "-z", "--name-only", commit)
}

// TextsIn starts git once for the names and once for all files, however many there are.
func (r repository) TextsIn(ctx context.Context, commit, folder string, endings ...string) (map[string]string, error) {
	files, err := r.names(ctx, "ls-tree", "--full-tree", "--name-only", "-z", commit, folder+"/")
	if err != nil {
		return nil, fmt.Errorf("list the files in %s at %s of %s: %w", folder, commit, r, err)
	}
	files = slices.DeleteFunc(files, func(file string) bool { return !slices.Contains(endings, path.Ext(file)) })
	if len(files) == 0 {
		return nil, nil
	}
	var asked strings.Builder
	for _, file := range files {
		asked.WriteString(commit + ":" + file + "\n")
	}
	cmd := exec.CommandContext(ctx, "git", "-C", string(r), "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(asked.String())
	said, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("read the files in %s at %s of %s: %w", folder, commit, r, err)
	}
	return contents(files, string(said))
}

// contents takes apart what git says of several files: a line with the object, its kind and its
// size, the content, and the end of the line. Of a file that is not there it has the line alone.
func contents(files []string, said string) (map[string]string, error) {
	texts := map[string]string{}
	for _, file := range files {
		head, rest, _ := strings.Cut(said, "\n")
		said = rest
		about := strings.Fields(head)
		if strings.HasSuffix(head, " missing") || len(about) != 3 {
			continue
		}
		size, err := strconv.Atoi(about[2])
		if err != nil || size >= len(rest) {
			return nil, fmt.Errorf("git says %.80q of %s, and not all of it", head, file)
		}
		if about[1] == "blob" {
			texts[file] = rest[:size]
		}
		said = rest[size+1:]
	}
	return texts, nil
}

func (r repository) Writers(ctx context.Context, file string, from, to int, at string) ([]string, error) {
	about := []string{"-L", strconv.Itoa(from) + "," + strconv.Itoa(to)}
	if at != "" {
		about = append(about, at)
	}
	blame, err := gitblame.Of(ctx, string(r), file, about...)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(blame.Lines, func(l gitblame.Lines) bool { return l.Commit == gitblame.NotCommitted }) {
		return nil, nil
	}
	var commits []string
	for _, c := range blame.Commits {
		commits = append(commits, c.Hash)
	}
	return commits, nil
}

func (r repository) Touched(ctx context.Context, most int) ([]place.Touch, error) {
	touched, err := r.touching(ctx, most)
	if err != nil {
		return nil, err
	}
	changed, err := r.names(ctx, "diff", "-z", "--relative", "--name-only", "--no-renames", "HEAD", "--")
	if err != nil {
		return nil, fmt.Errorf("read which files of %s are not committed: %w", r, err)
	}
	gone := map[string]bool{} // or changed, for each file that was looked at
	for _, file := range changed {
		gone[file] = true
	}
	for i, t := range touched {
		touched[i].Files = slices.DeleteFunc(t.Files, func(file string) bool {
			is, known := gone[file]
			if !known {
				_, err := os.Lstat(filepath.Join(string(r), filepath.FromSlash(file)))
				is = err != nil
				gone[file] = is
			}
			return is
		})
	}
	return touched, nil
}

// touching returns the newest commits with all files that each has changed.
func (r repository) touching(ctx context.Context, most int) ([]place.Touch, error) {
	// A control character stands before each commit and one after its message, since -z ends
	// both the parts of a commit and the names of the files with the same sign.
	const begin, end = "\x01", "\x02"
	out, err := cmdexec.Git(string(r), "log", "-z", "--relative", "--name-only", "--no-renames",
		"--max-count="+strconv.Itoa(most), "--format=%x01%H%x00%ct%x00%B%x02", "HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("read which files the commits of %s changed: %w", r, err)
	}
	var commits []place.Touch
	for part := range strings.SplitSeq(out, begin) {
		head, names, _ := strings.Cut(part, end)
		fields := strings.SplitN(head, "\x00", 3)
		if len(fields) < 3 {
			continue // what stands before the first commit
		}
		c := place.Touch{Hash: fields[0], At: unix(fields[1]), Message: fields[2]}
		for name := range strings.SplitSeq(names, "\x00") {
			if name = strings.TrimPrefix(name, "\n"); name != "" {
				c.Files = append(c.Files, name)
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}

func (r repository) Patch(ctx context.Context, from, to string) (patch string, cut bool, err error) {
	if from == "" {
		if from, err = gitpatch.EmptyTree(ctx, string(r)); err != nil {
			return "", false, err
		}
	}
	patch, cut, err = gitpatch.Read(ctx, string(r), "diff", from, to, "--")
	if err != nil {
		return "", false, fmt.Errorf("read what %s changes: %w", to, err)
	}
	return patch, cut, nil
}
