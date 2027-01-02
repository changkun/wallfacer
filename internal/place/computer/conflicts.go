// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// Marked implements [place.Landing].
func (c workingCopy) Marked(ctx context.Context, since string) ([]string, error) {
	return gitbranch.Committed(ctx, c.at.Dir, since, "HEAD")
}

// Resolved implements [place.Landing].
func (c workingCopy) Resolved(ctx context.Context, conflict store.LandingConflict) (bool, []string, error) {
	if has, err := gitbranch.Has(ctx, c.at.Dir, "HEAD", conflict.With); err != nil || !has {
		return false, nil, err
	}
	marked, err := gitbranch.Markers(ctx, c.at.Dir, "HEAD", conflict.With, conflict.Work)
	return err == nil, marked, err
}

// Besides implements [place.Landing].
func (c workingCopy) Besides(ctx context.Context, conflict store.LandingConflict) ([]string, error) {
	files, err := gitbranch.Besides(ctx, c.at.Dir, conflict.Work, conflict.With, "HEAD")
	return slices.DeleteFunc(files, func(file string) bool { return slices.Contains(conflict.Files, file) }), err
}

// Undo implements [place.Landing].
func (c workingCopy) Undo(ctx context.Context, ranges []place.Undoing) (did bool, err error) {
	start, err := gitref.Tip(ctx, c.at.Dir, "HEAD")
	if err != nil {
		return false, err
	}
	for _, of := range ranges {
		one, err := gitbranch.Undo(ctx, c.at.Dir, of.From, of.To, of.Message)
		if _, ok := errors.AsType[*gitbranch.Conflict](err); ok {
			if err := gitbranch.Reset(ctx, c.at.Dir, start); err != nil {
				return false, err
			}
		}
		if err != nil {
			return false, named(err)
		}
		did = did || one
	}
	return did, nil
}
