// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"time"
)

// Keys are texts that nobody can guess, which a repository has at its remote, each under a name. Who can
// read the repository there finds them, and who can write there puts one. No clone has them, and nobody
// sees them among the branches and the tags.
//
// A key gets into the place of another only while that one is still there, and else the error is a
// [*Refused] that has Moved. It is one without that when the remote takes no such key. Errors are logged,
// so none names a key. Only what the remote itself says is passed on as it is.
//
// The methods name no type of this package: who asks for keys is below it.
type Keys interface {
	// Keys returns the present keys by their names. It asks the remote, and fails unless the person can
	// read the repository there now, also when there are no keys.
	Keys(ctx context.Context) (map[string]string, error)
	// PutKey makes a key, and puts it under a name in the place of the one that was there, or of none
	// when was is empty. says is for somebody who comes across the key and wonders what it is.
	PutKey(ctx context.Context, name, was, says string) (key string, err error)
	// ContinueKey is PutKey for a key that keeps the one it takes the place of as the one before it. It
	// returns what KeyHistory says of the new one.
	ContinueKey(ctx context.Context, name, was, says string, most int) (keys []string, made time.Time, err error)
	// RemoveKey takes the key under a name away.
	RemoveKey(ctx context.Context, name, was string) error
	// KeyHistory returns a key that was found under a name and those before it, from the newest to the
	// oldest and no more than most, and when that key was made. The remote is asked only for what is not
	// here.
	KeyHistory(ctx context.Context, name, key string, most int) (keys []string, made time.Time, err error)
}
