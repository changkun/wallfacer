// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/place"
)

// repository is a folder on this computer, by its path.
type repository string

// State starts git only for what has changed since it was asked last. What cannot be read is left out.
func (r repository) State(ctx context.Context) (place.State, bool) {
	folder := string(r)
	if !gitfolder.IsIn(folder) {
		return place.State{}, false
	}
	var s place.State
	s.Branch, _ = gitref.Branch(ctx, folder)
	s.Remote = gitorigin.Address(folder)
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

func (r repository) IsMain(ctx context.Context, branch string) bool {
	return gitbranch.IsMain(ctx, string(r), branch)
}

func (r repository) HasCommit() bool { return gitref.HasCommit(string(r)) }

func (r repository) Commit(ctx context.Context, name string) (string, error) {
	return gitref.Tip(ctx, string(r), name)
}

func (r repository) Uncommitted(ctx context.Context) (int, error) {
	return gitcommit.Changed(ctx, string(r))
}

func (r repository) Save(ctx context.Context, message string, files ...string) error {
	_, err := gitcommit.Files(ctx, string(r), message, files, "--no-verify")
	return err
}

func (r repository) HasRemote(ctx context.Context) bool { return gitorigin.IsSet(ctx, string(r)) }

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
