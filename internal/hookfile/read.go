// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hookfile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"latere.ai/x/wallfacer/internal/place"
)

// Read returns the file as it is in a commit of the repository that a folder is in. Without a
// commit, for a folder that is in none, it is the file in the folder. It is nil when there is
// no such file.
func Read(ctx context.Context, code place.Place, folder, commit string) (*File, error) {
	content, err := code.Repository(folder).TopText(ctx, commit, Name, largest)
	tooLong, isTooLong := errors.AsType[*place.TooLong](err)
	switch {
	case err == nil:
		return newFile(folder, content), nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case errors.Is(err, place.ErrNoFile):
		return &File{Folder: folder, Fault: errNoFile.Error(), Sum: sum(folder, nil)}, nil
	case isTooLong:
		version := []byte("\x00" + tooLong.Version) // no file that can be read begins like this
		return &File{Folder: folder, Fault: errTooLong.Error(), Sum: sum(folder, version), content: version}, nil
	}
	return nil, fmt.Errorf("read %s of %s: %w", Name, folder, err)
}
