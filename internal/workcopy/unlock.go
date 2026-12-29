// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// Unlock removes the locks that a killed git has left in the repository of dir, in which
// nothing works any more. With one of them, git refuses until somebody deletes it by hand.
func Unlock(ctx context.Context, dir string) error {
	at, err := gitfolder.Of(ctx, dir)
	if err != nil {
		return err
	}
	return unlock(at.Own)
}

func unlock(repo string) error {
	for _, name := range []string{"index", "HEAD", "config", "packed-refs", "shallow"} {
		if err := remove(filepath.Join(repo, name+".lock")); err != nil {
			return err
		}
	}
	err := filepath.WalkDir(filepath.Join(repo, "refs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".lock") { // which no name of a ref ends in
			return err
		}
		return remove(path)
	})
	if errors.Is(err, fs.ErrNotExist) { // a worktree of a repository that has the refs elsewhere
		return nil
	}
	return err
}
