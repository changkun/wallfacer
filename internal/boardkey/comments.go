// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boardkey

import (
	"context"
	"time"
)

// comments is the name of the key for the comments. No board has it for an ID.
const comments = "comments"

const (
	// commentsLast is how long a key for comments is used for new ones.
	commentsLast = 7 * 24 * time.Hour
	// mostComments is how many of them are read, which is ten years. It keeps what
	// somebody has put in the place of a key, such as a branch, from going to a server as a whole.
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

// ReadComments returns the key for comments that [Find] has found in a repository, with all before it.
// The host is asked for those that are not here.
func ReadComments(ctx context.Context, in Repository, key string) (c Comments, err error) {
	c.Keys, c.Made, err = in.KeyHistory(ctx, comments, key, mostComments)
	return c, err
}

// RenewComments gives the comments on a repository a new key in place of the one that it was
// found with, or of none. It fails as [Put] does.
func RenewComments(ctx context.Context, in Repository, was string) (c Comments, err error) {
	c.Keys, c.Made, err = in.ContinueKey(ctx, comments, was, opens("the comments on its specs in Wallfacer"), mostComments)
	return c, err
}
