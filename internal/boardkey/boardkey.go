// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package boardkey says what the keys are for that a repository has: one for each board that a team
// shares, and one for the comments on specs, which it also says how long to use. Only those find
// them who can read the code.
//
// The place of the code makes and keeps them. No clone has them, nobody sees them among the
// branches, and the question which there are answers whether the person can read the repository
// as well.
package boardkey

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// A Repository is what has the keys. It is a place.Repository, whose package is above this one and
// says what each of these does and how it fails.
type Repository interface {
	Keys(ctx context.Context) (map[string]string, error)
	PutKey(ctx context.Context, name, was, says string) (key string, err error)
	ContinueKey(ctx context.Context, name, was, says string, most int) (keys []string, made time.Time, err error)
	KeyHistory(ctx context.Context, name, key string, most int) (keys []string, made time.Time, err error)
}

// Keys are those that a repository has.
type Keys struct {
	Boards   map[string]string // by the IDs of the boards that the repository is on, which are their names
	Comments string            // the present one for the comments, see [Comments], or empty
}

// Find returns the keys in a repository. It fails unless the host lets the person read it.
func Find(ctx context.Context, in Repository) (Keys, error) {
	all, err := in.Keys(ctx)
	if err != nil {
		return Keys{}, err
	}
	found := Keys{Boards: all, Comments: all[comments]}
	delete(all, comments)
	return found, nil
}

// Hash is what a server keeps of a key, so that nobody can use what is in its database.
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// Put gives a board a new key in a repository, in place of the one it was found with, or of none.
// A host that does not let the person write there answers with an error, and one that has another
// key by now with a place.Refused that has Moved.
func Put(ctx context.Context, in Repository, board, was string) (key string, err error) {
	return in.PutKey(ctx, board, was, opens("a board of Wallfacer"))
}

// opens is what a key says to whoever comes across it.
func opens(something string) string { return "Whoever can read this can see " + something + "." }
