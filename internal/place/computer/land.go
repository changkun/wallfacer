// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/place"
)

// CanLand implements [place.Landing].
func (c workingCopy) CanLand(ctx context.Context, home place.Home) error {
	switch {
	case c.Plain():
		return nil
	case home.Instead != "":
		return named(gitbranch.CanReplace(ctx, c.at.Folder, home.Branch, home.Instead, home.Commit, c.temporary))
	default:
		return named(gitbranch.CanForward(ctx, c.at.Folder, home.Branch, home.Commit))
	}
}

// Land implements [place.Landing].
func (c workingCopy) Land(ctx context.Context, home place.Home) error {
	switch {
	case c.Plain():
		return bringBack(c.at.Dir, c.at.Folder, home.Files)
	case home.Instead != "":
		return named(gitbranch.Replace(ctx, c.at.Folder, home.Branch, home.Instead, home.Commit, c.temporary))
	default:
		return named(gitbranch.Forward(ctx, c.at.Folder, home.Branch, home.Commit))
	}
}

// Receive implements [place.Landing].
func (c workingCopy) Receive(ctx context.Context, part place.Part) error {
	if !c.Plain() {
		return c.at.Forward(ctx, part.Commit)
	}
	if err := bringBack(part.Dir, c.at.Dir, part.Files); err != nil {
		return err
	}
	if stat, err := c.Pending(ctx); err != nil || stat == "" {
		return err
	}
	return c.Save(ctx, part.Message, true)
}

// bringBack gives a folder the version of some files that a plain copy has. What the folder has of them
// has to be as it was when the work was fitted on it.
func bringBack(copied, into string, files []string) error {
	changes, err := foldercopy.Compare(copied, into)
	if err != nil {
		return err
	}
	if changes.Only(files); len(changes.Clash) > 0 {
		return known{fmt.Errorf("%w: %s", foldercopy.ErrChanged, changes.Clash[0]), place.ErrMoved}
	}
	err = changes.Apply()
	if errors.Is(err, foldercopy.ErrChanged) {
		err = known{err, place.ErrMoved}
	}
	return err
}
