// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package boardkey keeps keys in repositories, where only those can read them who can
// read the code: one for each board that a team shares, and one for the comments on specs.
//
// A key is the ID of a commit that has nothing but chance in it. A ref that is no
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
	"latere.ai/x/wallfacer/internal/product"
)

// prefix is where the refs of all keys are, with the ID of a board behind it, or comments.
const prefix = "refs/wallfacer/access/"

// Keys are those that a repository has.
type Keys struct {
	Boards   map[string]string // by the IDs of the boards that the repository is on
	Comments string            // the present one for the comments, see [Comments], or empty
}

// Find returns the keys in the repository of a folder. It fails unless the host lets the
// person read the repository.
func Find(ctx context.Context, folder string) (Keys, error) {
	refs, err := gitremote.Refs(ctx, folder, prefix)
	if err != nil {
		return Keys{}, err
	}
	found := Keys{Boards: refs, Comments: refs[comments]}
	delete(refs, comments)
	return found, nil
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
	if key, err = newKey(ctx, folder, "a board of Neutron", ""); err != nil {
		return "", err
	}
	return key, gitremote.Replace(ctx, folder, prefix+board, was, key)
}

// Remove takes the key of a board away.
func Remove(ctx context.Context, folder, board, was string) error {
	return gitremote.Replace(ctx, folder, prefix+board, was, "")
}

// newKey writes the commit of a new key, for whoever may see something. It has the name of
// nobody. The commit was is its parent, unless that is empty.
func newKey(ctx context.Context, folder, something, was string) (string, error) {
	tree, err := git(ctx, folder, "mktree")
	if err != nil {
		return "", err
	}
	args := []string{"-c", "user.name=" + product.Name, "-c", "user.email=wallfacer@localhost", "commit-tree", tree,
		"-m", "Whoever can read this can see " + something + ".\n\n" + rand.Text() + rand.Text()}
	if was != "" {
		args = append(args, "-p", was)
	}
	return git(ctx, folder, args...)
}

// git leaves out what git says about a failure, because it can name a key.
func git(ctx context.Context, folder string, args ...string) (string, error) {
	out, err := cmdexec.Git(folder, args...).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("work on a key in %s: %w", folder, err)
	}
	return strings.TrimSpace(out), nil
}
