// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hookfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// Read returns the file as it is in a commit of the repository that a folder is in. Without a
// commit, for a folder that is in none, it is the file in the folder. It is nil when there is
// no such file.
func Read(ctx context.Context, folder, commit string) (*File, error) {
	of := ofFolder
	if commit != "" {
		of = func(folder string) ([]byte, error) { return ofCommit(ctx, folder, commit) }
	}
	content, err := of(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case errors.Is(err, errNoFile):
		return &File{Folder: folder, Fault: err.Error(), Sum: sum(folder, nil)}, nil
	case err != nil:
		return nil, fmt.Errorf("read %s of %s: %w", Name, folder, err)
	}
	return newFile(folder, content), nil
}

// ofFolder returns the content, or as much of it as tells that it is too large.
func ofFolder(folder string) ([]byte, error) {
	path := filepath.Join(folder, Name)
	if is, err := os.Lstat(path); err != nil {
		return nil, err
	} else if !is.Mode().IsRegular() {
		return nil, errNoFile
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // it was only read
	return io.ReadAll(io.LimitReader(file, largest+1))
}

// ofCommit is ofFolder for a commit.
func ofCommit(ctx context.Context, folder, commit string) ([]byte, error) {
	entry, err := cmdexec.Git(folder, "ls-tree", "-z", "--long", "--full-tree", commit, "--", Name).WithContext(ctx).Output()
	if err != nil {
		return nil, err
	}
	if entry == "" {
		return nil, fs.ErrNotExist
	}
	about, _, _ := strings.Cut(entry, "\t")
	is := strings.Fields(about) // the mode, the kind, the object and its size
	if len(is) != 4 || !strings.HasPrefix(is[0], "100") {
		return nil, errNoFile
	}
	if size, err := strconv.Atoi(is[3]); err != nil {
		return nil, fmt.Errorf("the size of %s in %s: %w", Name, commit, err)
	} else if size > largest {
		return append(make([]byte, largest+1), is[2]...), nil // which tells it from another one
	}
	return cmdexec.Git(folder, "cat-file", "blob", is[2]).WithContext(ctx).OutputBytes()
}
