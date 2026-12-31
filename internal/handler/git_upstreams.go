// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

const (
	// fetchEvery is how old the answer of a remote is at most while somebody looks at the console.
	fetchEvery = 3 * time.Minute
	// longestAlone is the longest time that a remote is left alone which did not answer, or which lets
	// nobody in. The time doubles with each failure, because the next one is likely to be the same.
	longestAlone = 48 * time.Minute
	// fetchLook is how often it is looked for a folder whose turn has come.
	fetchLook = 30 * time.Second
)

// upstreams keeps what is known of the remotes of folders fresh, so that the numbers of commits to
// pull are true without a press. All open pages share it, and one folder is fetched at a time.
type upstreams struct {
	turn chan struct{}        // held by who fetches
	next map[string]fetchTime // when a folder is fetched again; guarded by turn
}

type fetchTime struct {
	at    time.Time
	after time.Duration // the last one
}

func newUpstreams() *upstreams {
	return &upstreams{turn: make(chan struct{}, 1), next: map[string]fetchTime{}}
}

// followRemotes keeps what is known of the remotes of the workspace fresh until ctx ends, which is
// when nobody looks any more.
func (b *Board) followRemotes(ctx context.Context) { b.upstreams.follow(ctx, b.Folders) }

// follow fetches the folders that are due, again and again until ctx ends.
func (u *upstreams) follow(ctx context.Context, folders func() []string) {
	look := time.NewTicker(fetchLook)
	defer look.Stop()
	for {
		for _, folder := range folders() {
			u.fetch(ctx, folder)
		}
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}

// fetch gets the new commits of the remote of a folder when its turn has come. A failure is no news for
// the person: they may be on a train, and a press on Pull has the reason.
func (u *upstreams) fetch(ctx context.Context, folder string) {
	select {
	case <-ctx.Done():
		return
	case u.turn <- struct{}{}:
	}
	defer func() { <-u.turn }()
	last := u.next[folder]
	if time.Now().Before(last.at) {
		return
	}
	err := fetchFollowed(ctx, folder)
	if ctx.Err() != nil {
		return // the page was closed, and the next one begins again
	}
	after := fetchEvery
	if err != nil {
		logger.Git.Debug("the remote of a folder could not be asked for new commits", "folder", folder, "error", err)
		after = min(max(2*last.after, fetchEvery), longestAlone)
	}
	u.next[folder] = fetchTime{at: time.Now().Add(after), after: after}
}

// fetchFollowed asks no remote for a branch that follows none.
func fetchFollowed(ctx context.Context, folder string) error {
	if follows, err := gitbranch.Followed(ctx, folder); err != nil || follows == "" {
		return err
	}
	return gitremote.FetchUnseen(ctx, folder)
}
