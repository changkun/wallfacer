// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitremote talks to the remote of a repository, which is always origin,
// with the person's own git credentials. Nothing here asks for a password, and
// nothing overwrites what somebody has pushed.
package gitremote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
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

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// There is nobody at a terminal who could type a password, and the answers of
	// git are read below.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C")
	cmd.WaitDelay = 5 * time.Second
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	err = procgroup.Run(cmd)
	stderr = strings.TrimSpace(said.String())
	switch {
	case err == nil:
	case ctx.Err() != nil:
		err = fmt.Errorf("git %s: %w", args[0], context.Cause(ctx))
	default:
		err = fmt.Errorf("git %s: %w: %s", args[0], err, stderr)
	}
	return out.String(), stderr, err
}

// Fetch brings the branches of the remote up to date, with the tags on them.
// Branches that the remote no longer has are kept. With refs it gets only their
// commits, which no branch here is moved to.
func Fetch(ctx context.Context, dir string, refs ...string) error {
	_, _, err := git(ctx, dir, append([]string{"fetch", "origin"}, refs...)...)
	return err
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
	return push(ctx, dir, "--no-verify", "--force-with-lease="+ref+":"+was, commit+":"+ref)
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
	// Rule reports that a rule of the remote is the reason, such as a protected
	// branch. Another try meets the same rule.
	Rule bool
	// Output is what git and the remote said.
	Output string
}

func (e *Refused) Error() string { return "the remote refused the push: " + e.Output }

// Push sends refspecs, such as "<commit>:refs/heads/main". A remote that does not
// take one of them answers with a [Refused].
func Push(ctx context.Context, dir string, refspecs ...string) error {
	return push(ctx, dir, refspecs...)
}

func push(ctx context.Context, dir string, args ...string) error {
	out, said, err := git(ctx, dir, append([]string{"push", "--porcelain", "origin"}, args...)...)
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
	refused := &Refused{Output: strings.TrimSpace(reason + "\n" + said)}
	switch {
	case strings.Contains(reason, "fetch first"), strings.Contains(reason, "non-fast-forward"), strings.Contains(reason, "stale info"),
		// Somebody else pushed between the remote's answer and its write. From version 2.50
		// on, git names the reason in other words.
		strings.Contains(reason, "cannot lock ref"), strings.Contains(reason, "failed to update ref"),
		strings.Contains(reason, "incorrect old value"), strings.Contains(reason, "reference already exists"),
		strings.Contains(reason, "reference does not exist"):
		refused.Moved = true
	case strings.HasPrefix(reason, "[remote rejected]"):
		refused.Rule = true
	}
	return refused
}
