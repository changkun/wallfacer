// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// Where [Reapply] and [Replace] have the files of a repository for the time of a rebase.
const (
	copyPrefix = "wallfacer-rebase-" // begins the name of a folder in the temporary one
	copyName   = "copy"              // is the working copy in that
)

// ForgetCopies removes the working copies that [Reapply] and [Replace] have left in the folder
// temporary, because their process was killed. When only the folder is deleted, the repository of
// the person lists them for months.
func ForgetCopies(ctx context.Context, temporary string) error {
	entries, err := os.ReadDir(temporary)
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), copyPrefix) {
			continue
		}
		copied := filepath.Join(temporary, entry.Name(), copyName)
		repo, ok := gitfolder.Beside(copied)
		if !ok { // the repository is gone, or git had not begun
			continue
		}
		// It is forced twice, because git locks a copy until it is complete.
		_, failed := git(ctx, repo.Common, "worktree", "remove", "--force", "--force", copied)
		err = errors.Join(err, failed)
	}
	return err
}
