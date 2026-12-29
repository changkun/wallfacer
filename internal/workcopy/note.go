// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// noted is a file in the repository of a copy with what somebody knows about its files.
const noted = "wallfacer-note"

// Note returns what was noted about the files in the copy at dir, or nothing when they were
// written since: what git ignores, such as installed packages, does not come back with them.
// The copy can be that of a folder without git.
func Note(ctx context.Context, dir string) ([]byte, error) {
	at, err := gitfolder.Of(ctx, dir)
	if err != nil {
		return nil, err
	}
	note, err := wholefile.Read(filepath.Join(at.Own, noted))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return note, err
}

// SetNote keeps a note about the files in the copy at dir for as long as they are there.
func SetNote(ctx context.Context, dir string, note []byte) error {
	at, err := gitfolder.Of(ctx, dir)
	if err != nil {
		return err
	}
	return replace(filepath.Join(at.Own, noted), note)
}
