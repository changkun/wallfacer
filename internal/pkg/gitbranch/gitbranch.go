// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitbranch brings commits onto a branch of a repository that a person
// works in at the same time.
//
// What the person has not committed is never touched: there is no stash, and
// where git would have to write over a change, nothing happens and an [InTheWay]
// says which files it is about. The branch that they have checked out stays the
// one that is checked out.
package gitbranch

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// git runs one command in dir. What git said is in the error.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).Combined()
	if err != nil {
		if said := strings.TrimSpace(out); said != "" {
			err = fmt.Errorf("%w: %s", err, said)
		}
		return "", fmt.Errorf("git %s in %s: %w", verb(args), dir, err)
	}
	return out, nil
}

// verb returns the name of the command in the arguments of git.
func verb(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

// saidNo reports whether git answered a question with no, which is the exit code 1.
func saidNo(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return ok && exit.ExitCode() == 1
}

// Local is the full name of a branch of the repository itself.
func Local(branch string) string { return "refs/heads/" + branch }

// Remote is the full name of a branch as the remote had it when it was fetched
// last.
func Remote(branch string) string { return "refs/remotes/origin/" + branch }

// Tip returns the commit that a ref is at, or "" when there is no such ref.
func Tip(ctx context.Context, repo, ref string) (string, error) {
	out, err := cmdexec.Git(repo, "rev-parse", "--quiet", "--verify", ref+"^{commit}").WithContext(ctx).Output()
	if saidNo(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s of %s: %w", ref, repo, err)
	}
	return out, nil
}

// Tips returns the commits that branches are at, by their full names. One that is not there is
// left out.
func Tips(ctx context.Context, repo string, refs ...string) (map[string]string, error) {
	out, err := git(ctx, repo, append([]string{"for-each-ref", "--format=%(refname) %(objectname)"}, refs...)...)
	if err != nil {
		return nil, err
	}
	at := make(map[string]string, len(refs))
	for _, line := range lines(out) {
		ref, commit, _ := strings.Cut(line, " ")
		at[ref] = commit
	}
	return at, nil
}

// Create makes a branch at a commit. It follows no branch of the remote.
func Create(ctx context.Context, repo, branch, commit string) error {
	_, err := git(ctx, repo, "branch", "--no-track", branch, commit)
	return err
}

// Upstream returns the name that the branch has on the remote, which is its own
// name unless the person has set another one.
func Upstream(ctx context.Context, repo, branch string) string {
	remoteKey, mergeKey := "branch."+branch+".remote", "branch."+branch+".merge"
	out, err := cmdexec.Git(repo, "config", "--get-regexp", `^branch\.`+regexp.QuoteMeta(branch)+`\.(remote|merge)$`).WithContext(ctx).Output()
	if err != nil { // also when there is none
		return branch
	}
	set := map[string]string{}
	for _, line := range lines(out) { // the last one counts
		key, value, _ := strings.Cut(line, " ")
		set[key] = value
	}
	if name, ok := strings.CutPrefix(set[mergeKey], "refs/heads/"); ok && set[remoteKey] == "origin" {
		return name
	}
	return branch
}

// Has reports whether commit is part of the history of ref.
func Has(ctx context.Context, dir, ref, commit string) (bool, error) {
	err := cmdexec.Git(dir, "merge-base", "--is-ancestor", commit, ref).WithContext(ctx).Run()
	if saidNo(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s in %s of %s: %w", commit, ref, dir, err)
	}
	return true, nil
}

// Apart counts the commits that only a has, and those that only b has.
func Apart(ctx context.Context, dir, a, b string) (onlyA, onlyB int, err error) {
	out, err := cmdexec.Git(dir, "rev-list", "--count", "--left-right", a+"..."+b, "--").WithContext(ctx).Output()
	if err != nil {
		return 0, 0, fmt.Errorf("compare %s with %s in %s: %w", a, b, dir, err)
	}
	left, right, _ := strings.Cut(out, "\t")
	onlyA, errA := strconv.Atoi(left)
	onlyB, errB := strconv.Atoi(strings.TrimSpace(right))
	return onlyA, onlyB, errors.Join(errA, errB)
}

// Fork returns the last commit that the work up to commit has in common with any of the refs.
func Fork(ctx context.Context, dir, commit string, refs ...string) (string, error) {
	out, err := cmdexec.Git(dir, append([]string{"merge-base", commit}, refs...)...).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("find where %s of %s left %s: %w", commit, dir, strings.Join(refs, " and "), err)
	}
	return out, nil
}

// Missing counts the commits that at least one of the refs has and the work in
// dir has not.
func Missing(ctx context.Context, dir string, refs ...string) (int, error) {
	if len(refs) == 0 {
		return 0, nil
	}
	args := append(append([]string{"rev-list", "--count"}, refs...), "--not", "HEAD", "--")
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).Output()
	if err != nil {
		return 0, fmt.Errorf("compare %s with %s: %w", dir, strings.Join(refs, " and "), err)
	}
	return strconv.Atoi(out)
}

// Alone counts the commits up to one that no branch has, here or on a remote.
func Alone(ctx context.Context, dir, commit string) (int, error) {
	out, err := cmdexec.Git(dir, "rev-list", "--count", commit, "--not", "--branches", "--remotes", "--").WithContext(ctx).Output()
	if err != nil {
		return 0, fmt.Errorf("look for a branch of %s with %s: %w", dir, commit, err)
	}
	return strconv.Atoi(out)
}

// Subjects returns the first lines of the commits between two others, the newest
// first and at most limit of them, each after its short hash.
func Subjects(ctx context.Context, dir, from, to string, limit int) ([]string, error) {
	out, err := cmdexec.Git(dir, "log", "--no-merges", "--format=%h %s", "-n", strconv.Itoa(limit), from+".."+to, "--").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list what is between %s and %s in %s: %w", from, to, dir, err)
	}
	return lines(out), nil
}

func lines(out string) []string {
	return slices.DeleteFunc(strings.Split(out, "\n"), func(l string) bool { return l == "" })
}

// names splits a list that git ended with NUL after each name.
func names(out []byte) []string {
	return slices.DeleteFunc(strings.Split(string(out), "\x00"), func(n string) bool { return n == "" })
}
