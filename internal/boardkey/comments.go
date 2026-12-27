// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boardkey

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

// comments is what stands behind the prefix for the key of the comments. No board has it
// for an ID.
const comments = "comments"

const (
	// commentsLast is how long a key for comments is used for new ones.
	commentsLast = 7 * 24 * time.Hour
	// mostComments is how many of them are read, which is ten years. It keeps a ref that
	// somebody has set to a branch from sending all commits of the branch to a server.
	mostComments = 520
)

// Comments are the key for the comments on the specs of a repository and all that were there
// before it. What was written under an earlier one stays with that, so all are shown.
type Comments struct {
	Keys []string  // the present one first
	Made time.Time // when the present one was made
}

// Present returns the key for what is written now, or nothing when there is none.
func (c Comments) Present() string {
	if len(c.Keys) == 0 {
		return ""
	}
	return c.Keys[0]
}

// Due reports whether it is time for another key. One from the future is of a computer
// whose clock was wrong, and would stay for as long.
func (c Comments) Due() bool {
	return len(c.Keys) > 0 && time.Since(c.Made).Abs() >= commentsLast
}

// ReadComments returns the key for comments that [Find] has found in the repository of a folder, with
// all before it. It asks the host for their commits unless they are here.
func ReadComments(ctx context.Context, folder, key string) (Comments, error) {
	if c, err := readComments(ctx, folder, key); err == nil {
		return c, nil // git removes what no ref names after a while, so this can fail at any time
	}
	if err := gitremote.FetchCommits(ctx, folder, prefix+comments); err != nil {
		return Comments{}, err
	}
	return readComments(ctx, folder, key)
}

func readComments(ctx context.Context, folder, key string) (c Comments, err error) {
	out, err := git(ctx, folder, "rev-list", "--timestamp", "--first-parent", "--max-count="+strconv.Itoa(mostComments), key)
	if err != nil {
		return Comments{}, err
	}
	for line := range strings.Lines(out) {
		at, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
		if len(c.Keys) == 0 {
			seconds, err := strconv.ParseInt(at, 10, 64)
			if err != nil {
				return Comments{}, fmt.Errorf("read when a key in %s was made: %w", folder, err)
			}
			c.Made = time.Unix(seconds, 0)
		}
		c.Keys = append(c.Keys, commit)
	}
	return c, nil
}

// RenewComments gives the comments on a repository a new key in place of the one that it was
// found with, or of none. It fails as [Put] does.
func RenewComments(ctx context.Context, folder, was string) (Comments, error) {
	if was != "" { // whose commit has to be here to be a parent
		if _, err := ReadComments(ctx, folder, was); err != nil {
			return Comments{}, err
		}
	}
	key, err := newKey(ctx, folder, "the comments on its specs in Wallfacer", was)
	if err != nil {
		return Comments{}, err
	}
	if err := gitremote.Replace(ctx, folder, prefix+comments, was, key); err != nil {
		return Comments{}, err
	}
	return readComments(ctx, folder, key)
}
