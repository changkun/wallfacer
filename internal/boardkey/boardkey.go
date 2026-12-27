// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package boardkey keeps the key of a board that a team shares in its repositories,
// where only those can read it who can read the code.
//
// The key is the ID of a commit that has nothing but chance in it. A ref that is no
// branch names it, so no clone has it, nobody sees it among the branches, and the
// question which refs there are answers whether the person can read the repository as
// well.
package boardkey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

// prefix is where the refs of all boards are, with the ID of a board behind it.
const prefix = "refs/wallfacer/access/"

// Find returns the keys of the boards that the repository of a folder is on, by the
// IDs of the boards. It fails unless the host lets the person read the repository.
func Find(ctx context.Context, folder string) (map[string]string, error) {
	return gitremote.Refs(ctx, folder, prefix)
}

// Hash is what a server keeps of a key, so that nobody can use what is in its database.
func Hash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// Put gives a board a new key in the repository of a folder, in place of the one it
// was found with, or of none. A host that does not let the person write there answers
// with a [gitremote.Refused] or another error.
func Put(ctx context.Context, folder, board, was string) (key string, err error) {
	if key, err = newKey(ctx, folder); err != nil {
		return "", err
	}
	return key, gitremote.Replace(ctx, folder, prefix+board, was, key)
}

// Remove takes the key of a board away.
func Remove(ctx context.Context, folder, board, was string) error {
	return gitremote.Replace(ctx, folder, prefix+board, was, "")
}

// newKey writes the commit of a new key. It has the name of nobody.
func newKey(ctx context.Context, folder string) (string, error) {
	tree, err := git(ctx, folder, "mktree")
	if err != nil {
		return "", err
	}
	return git(ctx, folder, "-c", "user.name=Wallfacer", "-c", "user.email=wallfacer@localhost", "commit-tree", tree,
		"-m", "Whoever can read this can see a board of Wallfacer.\n\n"+rand.Text()+rand.Text())
}

func git(ctx context.Context, folder string, args ...string) (string, error) {
	out, err := cmdexec.Git(folder, args...).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("make a key in %s: %w", folder, err)
	}
	return strings.TrimSpace(out), nil
}
