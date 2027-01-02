// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

// keyRefs is where the remote has the refs of all keys, each with the name of its key behind it. A key is
// the ID of a commit without files that has nothing but chance in it. The one before it is its parent.
const keyRefs = "refs/wallfacer/access/"

func (r repository) Keys(ctx context.Context) (map[string]string, error) {
	return gitremote.Refs(ctx, string(r), keyRefs)
}

func (r repository) PutKey(ctx context.Context, name, was, says string) (string, error) {
	key, err := r.makeKey(ctx, says)
	if err != nil {
		return "", err
	}
	if err := r.replaceKey(ctx, name, was, key); err != nil {
		return "", err
	}
	return key, nil
}

func (r repository) ContinueKey(ctx context.Context, name, was, says string, most int) ([]string, time.Time, error) {
	var parent []string
	if was != "" { // whose commit has to be here
		if _, _, err := r.KeyHistory(ctx, name, was, most); err != nil {
			return nil, time.Time{}, err
		}
		parent = []string{"-p", was}
	}
	key, err := r.makeKey(ctx, says, parent...)
	if err != nil {
		return nil, time.Time{}, err
	}
	if err := r.replaceKey(ctx, name, was, key); err != nil {
		return nil, time.Time{}, err
	}
	return r.keysHere(ctx, key, most)
}

func (r repository) RemoveKey(ctx context.Context, name, was string) error {
	return r.replaceKey(ctx, name, was, "")
}

func (r repository) KeyHistory(ctx context.Context, name, key string, most int) ([]string, time.Time, error) {
	if keys, made, err := r.keysHere(ctx, key, most); err == nil {
		return keys, made, nil // git removes what no ref names after a while, so this can fail at any time
	}
	if err := gitremote.FetchCommits(ctx, string(r), keyRefs+name); err != nil {
		return nil, time.Time{}, err
	}
	return r.keysHere(ctx, key, most)
}

func (r repository) keysHere(ctx context.Context, key string, most int) (keys []string, made time.Time, err error) {
	out, err := r.onKey(ctx, "rev-list", "--timestamp", "--first-parent", "--max-count="+strconv.Itoa(most), key)
	if err != nil {
		return nil, time.Time{}, err
	}
	for line := range strings.Lines(out) {
		at, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
		if len(keys) == 0 {
			seconds, err := strconv.ParseInt(at, 10, 64)
			if err != nil {
				return nil, time.Time{}, fmt.Errorf("read when a key in %s was made: %w", r, err)
			}
			made = time.Unix(seconds, 0)
		}
		keys = append(keys, commit)
	}
	return keys, made, nil
}

// makeKey writes the commit of a new key, which has the name of nobody.
func (r repository) makeKey(ctx context.Context, says string, parent ...string) (string, error) {
	tree, err := r.onKey(ctx, "mktree")
	if err != nil {
		return "", err
	}
	return r.onKey(ctx, append([]string{
		"-c", "user.name=Wallfacer", "-c", "user.email=wallfacer@localhost", "commit-tree", tree,
		"-m", says + "\n\n" + rand.Text() + rand.Text(),
	}, parent...)...)
}

// replaceKey has the remote put a key in the place of another, or take that one away when key is empty.
func (r repository) replaceKey(ctx context.Context, name, was, key string) error {
	return refused(gitremote.Replace(ctx, string(r), keyRefs+name, was, key))
}

// onKey leaves out what git says about a failure, because it can name a key.
func (r repository) onKey(ctx context.Context, args ...string) (string, error) {
	out, err := cmdexec.Git(string(r), args...).WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("work on a key in %s: %w", r, err)
	}
	return out, nil
}
