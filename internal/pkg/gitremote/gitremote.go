// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitremote talks to the remote of a repository, which is origin unless said otherwise,
// with the person's own git credentials. Nothing here asks for a password, and
// nothing overwrites what somebody has pushed.
package gitremote

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

// Limit ends a command that waits for an answer nobody can give.
const Limit = 2 * time.Minute

// askLimit is Limit for a question that a remote answers with a line.
const askLimit = 20 * time.Second

var errLimit = errors.New("the remote took too long; does it ask for a password?")

// git runs one command that reaches the remote.
func git(ctx context.Context, dir string, args ...string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, Limit, errLimit)
	defer cancel()
	return gitrun.Run(ctx, dir, args...)
}

// fetch runs a command that moves the branches of the remote. When another one moves them at the same
// time, git refuses to move one that is no longer where it was. So this one is run again, and finds
// what the other has brought.
func fetch(run func() error) error {
	err := run()
	for range 2 {
		if err == nil || !strings.Contains(err.Error(), "cannot lock ref") {
			break
		}
		err = run()
	}
	return err
}

// Fetch brings the branches of the remote up to date, with the tags on them.
// Branches that the remote no longer has are kept. With refs it gets only their
// commits, which no branch here is moved to.
func Fetch(ctx context.Context, dir string, refs ...string) error {
	return fetch(func() error {
		_, _, err := git(ctx, dir, append([]string{"fetch", "origin"}, refs...)...)
		return err
	})
}

// FetchFollowed is Fetch for the remote of the branch that is checked out, whatever it is called.
func FetchFollowed(ctx context.Context, dir string) error {
	return fetch(func() error {
		_, _, err := git(ctx, dir, "fetch")
		return err
	})
}

// FetchUnseen brings the remote of the branch that is checked out up to date, whatever it is
// called. It is for a look that nobody has asked for: FETCH_HEAD stays that of the person's own
// last fetch, and nothing asks for a password. For a branch that follows none, git takes origin.
func FetchUnseen(ctx context.Context, dir string) error {
	ctx, cancel := context.WithTimeoutCause(ctx, Limit, errLimit)
	defer cancel()
	return fetch(func() error {
		_, _, err := gitrun.RunUnseen(ctx, dir, "fetch", "--quiet", "--no-write-fetch-head", "--no-recurse-submodules")
		return err
	})
}

// FetchCommits gets the commits of refs that no person works on, or single commits by their
// names. Nothing in the repository names them, neither a ref nor FETCH_HEAD, which is of the person's own last fetch. So git
// removes them after some weeks.
func FetchCommits(ctx context.Context, dir string, refs ...string) error {
	_, _, err := git(ctx, dir, append([]string{"fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules", "origin"}, refs...)...)
	return err
}

// Refs returns the commits of the refs that the remote has under a prefix, such as
// "refs/heads/", by the rest of their names. It fails unless the remote lets the person
// read it now, so it also answers whether they can when there are no such refs.
func Refs(ctx context.Context, dir, prefix string) (map[string]string, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, askLimit, errLimit)
	defer cancel()
	out, _, err := git(ctx, dir, "ls-remote", "--quiet", "origin", prefix+"*")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for line := range strings.Lines(out) {
		commit, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if name, ok := strings.CutPrefix(ref, prefix); ok {
			refs[name] = commit
		}
	}
	return refs, nil
}

// Replace has a ref of the remote that no person works on name another commit. It is
// refused with a [Refused] that has Moved unless the ref names the commit was, or
// does not exist when that is empty. With an empty commit the ref is removed. The hooks of
// the person do not run: they are for what the person pushes, and somebody waits here.
func Replace(ctx context.Context, dir, ref, was, commit string) error {
	return push(ctx, dir, "origin", "--no-verify", "--force-with-lease="+ref+":"+was, commit+":"+ref)
}

// HasTag reports whether the remote has tag now.
func HasTag(ctx context.Context, dir, tag string) (bool, error) {
	out, _, err := git(ctx, dir, "ls-remote", "--tags", "origin", "refs/tags/"+tag)
	return strings.TrimSpace(out) != "", err
}

// A Refused is the answer of a remote that did not take what was pushed.
type Refused struct {
	// Moved reports that the remote has commits which are not in what was
	// pushed. Another try on top of them can succeed.
	Moved bool
	// Output is what git and the remote said.
	Output string
}

func (e *Refused) Error() string { return "the remote refused the push: " + e.Output }

// Push sends refspecs, such as "<commit>:refs/heads/main". A remote that does not
// take one of them answers with a [Refused].
func Push(ctx context.Context, dir string, refspecs ...string) error {
	return push(ctx, dir, append([]string{"origin"}, refspecs...)...)
}

// PushFollowed sends the branch that is checked out to where the settings of the person have it
// go. It answers as [Push] does.
func PushFollowed(ctx context.Context, dir string) error { return push(ctx, dir) }

func push(ctx context.Context, dir string, args ...string) error {
	out, said, err := git(ctx, dir, append([]string{"push", "--porcelain"}, args...)...)
	if err == nil {
		return nil
	}
	for line := range strings.Lines(out) {
		if strings.HasPrefix(line, "!") {
			return refusal(line, said)
		}
	}
	return err
}

// refusal reads a line such as "!\t<from>:<to>\t[rejected] (fetch first)".
func refusal(line, said string) *Refused {
	_, reason, _ := strings.Cut(line, "[")
	reason = strings.TrimSpace("[" + reason)
	return &Refused{
		Moved:  slices.ContainsFunc(moved, func(words string) bool { return strings.Contains(reason, words) }),
		Output: strings.TrimSpace(reason + "\n" + said),
	}
}

// moved are the words of git for a remote that has commits which are not in what was pushed.
var moved = []string{
	"fetch first", "non-fast-forward", "stale info",
	// Somebody else pushed between the remote's answer and its write. From version 2.50
	// on, git names the reason in other words.
	"cannot lock ref", "failed to update ref", "incorrect old value", "reference already exists", "reference does not exist",
}
