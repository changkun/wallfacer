// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/place"
)

// repository is a folder on this computer, by its path.
type repository string

func (r repository) Exists() bool { return gitfolder.IsIn(string(r)) }

// State starts git only for what has changed since it was asked last. What cannot be read is left out.
func (r repository) State(ctx context.Context) (place.State, bool) {
	folder := string(r)
	if !r.Exists() {
		return place.State{}, false
	}
	var s place.State
	s.Branch, _ = gitref.Branch(ctx, folder)
	followed, _ := gitbranch.Followed(ctx, folder)
	if followed == "" {
		return s, true
	}
	s.Follows = true
	s.Ahead, s.Behind, _ = gitbranch.Apart(ctx, folder, "HEAD", followed)
	s.Main = gitbranch.OfRemote(ctx, folder)
	if s.Branch != s.Main {
		_, s.BehindMain, _ = gitbranch.Apart(ctx, folder, "HEAD", gitbranch.Remote(s.Main)) // which the remote may not have
	}
	return s, true
}

func (r repository) Branch(ctx context.Context) (string, error) {
	return gitref.Branch(ctx, string(r))
}

// Branches does not ask `git branch`, which lists a commit that is checked out as well. A branch with
// the name of a tag keeps its own name.
func (r repository) Branches(ctx context.Context) ([]string, error) {
	out, err := cmdexec.Git(string(r), "for-each-ref", "--format=%(refname:lstrip=2)", "refs/heads").WithContext(ctx).Output()
	return strings.Fields(out), err // the name of a branch has no spaces
}

// Switch does not use `git checkout`, which takes the name of a file as well and puts back what is
// committed of it.
func (r repository) Switch(ctx context.Context, branch string, create bool) error {
	args := []string{"switch"}
	if create {
		args = append(args, "--create")
	}
	out, said, err := gitrun.Run(ctx, string(r), append(args, branch)...)
	if err != nil {
		return &place.Refused{Output: strings.TrimSpace(out + "\n" + said), Err: err}
	}
	return nil
}

func (r repository) Unfinished(ctx context.Context) (bool, error) {
	command, err := gitbranch.Unfinished(ctx, string(r))
	return command != "", err
}

func (r repository) IsMain(ctx context.Context, branch string) bool {
	return gitbranch.IsMain(ctx, string(r), branch)
}

func (r repository) HasRemote(ctx context.Context) bool { return gitorigin.IsSet(ctx, string(r)) }

func (r repository) Address() string { return gitorigin.Address(string(r)) }

func (r repository) Refresh(ctx context.Context) error {
	if followed, err := gitbranch.Followed(ctx, string(r)); err != nil || followed == "" {
		return err
	}
	return gitremote.FetchUnseen(ctx, string(r))
}

func (r repository) Fetch(ctx context.Context) error { return gitremote.Fetch(ctx, string(r)) }

func (r repository) FetchCommits(ctx context.Context, commits ...string) error {
	return gitremote.FetchCommits(ctx, string(r), commits...)
}

func (r repository) HasTag(ctx context.Context, tag string) (bool, error) {
	return gitremote.HasTag(ctx, string(r), tag)
}

func (r repository) Push(ctx context.Context) error {
	folder := string(r)
	branch, err := cmdexec.Git(folder, "branch", "--show-current").WithContext(ctx).Output()
	if err != nil || branch == "" || !gitorigin.IsSet(ctx, folder) {
		return nil //nolint:nilerr // a folder without a branch or a remote has nothing to push
	}
	return gitremote.Push(ctx, folder, "HEAD:refs/heads/"+gitbranch.Upstream(ctx, folder, branch))
}

// refused makes a [*place.Refused] of what a remote says when it does not take something. Any other error
// stays as it is.
func refused(err error) error {
	if said, ok := errors.AsType[*gitremote.Refused](err); ok {
		return &place.Refused{Moved: said.Moved, Output: said.Output, Err: said}
	}
	return err
}
