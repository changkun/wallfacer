// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func (w work) Changed(ctx context.Context, folder string) ([]string, error) {
	c := workcopy.Copy{Folder: folder, Dir: w.task.WorktreePaths[folder]}
	base, err := w.builtOn(ctx, folder)
	if err != nil {
		return nil, fmt.Errorf("find what the work is built on: %w", err)
	}
	var changed gitchanges.Files
	if c.State() == workcopy.Away {
		content, err := c.Content(ctx)
		if err != nil {
			return nil, err
		}
		changed.Tracked, err = gitchanges.Between(ctx, workcopy.At(c.Dir), base, content)
		if err != nil {
			return nil, err
		}
	} else if changed, err = gitchanges.Since(ctx, c.Dir, base); err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(slices.Concat(changed.Tracked, changed.Untracked), func(name string) bool {
		return strings.HasSuffix(name, "/") // a repository inside the copy
	})
	slices.Sort(files)
	return slices.Compact(files), nil
}
