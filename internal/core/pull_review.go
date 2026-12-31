// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pullreview"
	"latere.ai/x/wallfacer/internal/store"
)

// Shelf returns what agents found in the pull requests of the workspace.
func (b *Board) Shelf() pullreview.Shelf {
	return pullreview.Of(filepath.Join(b.Workspaces.DataDir, b.key))
}

// NameOfPull returns how a pull request is called where its readings are kept.
func NameOfPull(sub github.Submission) pullreview.Pull {
	return pullreview.Pull{Repository: sub.Repo.String(), Number: sub.Number}
}

// ErrNotFetched is a pull request whose commits cannot be fetched.
var ErrNotFetched = errors.New("fetch the commits of the pull request")

// ChangeOfPull returns what a pull request changes, and fetches its commits into folder when
// they are not there.
func ChangeOfPull(ctx context.Context, folder string, sub github.Submission) (pullreview.Change, error) {
	var missing []string
	for _, commit := range []string{sub.Target, sub.Head} {
		here, err := gitref.Tip(ctx, folder, commit)
		if err != nil {
			return pullreview.Change{}, err
		}
		if here == "" {
			missing = append(missing, commit)
		}
	}
	if len(missing) > 0 {
		if err := gitremote.FetchCommits(ctx, folder, missing...); err != nil {
			return pullreview.Change{}, fmt.Errorf("%w: %w", ErrNotFetched, err)
		}
	}
	return pullreview.Between(ctx, folder, sub.Target, sub.Head)
}

// StartReading has two agents read a pull request.
func (b *Board) StartReading(sub github.Submission, folder string) {
	at := atwork.Piece{Kind: atwork.Pull, ID: strconv.Itoa(sub.Number), Folder: folder, Name: sub.Title}
	agents := pullreview.Agents{
		Finder:  b.withoutTools(at, store.SandboxActivityPullReview, false),
		Checker: b.withoutTools(at, store.SandboxActivityPullReview, true),
	}
	err := b.Shelf().Fill(b.open, NameOfPull(sub), func(ctx context.Context) (pullreview.Subject, error) {
		change, err := ChangeOfPull(ctx, folder, sub)
		return pullreview.Subject{Title: sub.Title, Author: sub.Author, Text: sub.Text, Change: change}, err
	}, agents)
	if err != nil {
		logger.Core.Warn("a pull request was not read, or its findings were not checked", "workspace", b.id, "repository", sub.Repo, "pull", sub.Number, "error", err)
	}
}
