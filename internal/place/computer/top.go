// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/pkg/cache"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
)

// inCommits has the files that were asked about last. The same few are looked at before each step
// of a task, and a commit never changes, in whichever repository it is.
var inCommits = cache.New(0, cache.WithMaxSize[topFile, topText](128))

// topFile names what somebody has asked for.
type topFile struct {
	commit, name string
	most         int
}

type topText struct {
	content []byte
	none    error // why there is no content
}

// TopText does without git for a commit that was looked at before.
func (r repository) TopText(ctx context.Context, commit, name string, most int) ([]byte, error) {
	if commit == "" {
		return textIn(filepath.Join(string(r), name), most)
	}
	file := topFile{commit, name, most}
	if has, ok := inCommits.Get(file); ok {
		return has.content, has.none
	}
	content, err := r.topText(ctx, file)
	_, tooLong := errors.AsType[*place.TooLong](err)
	isAnswer := err == nil || tooLong || errors.Is(err, fs.ErrNotExist) || errors.Is(err, place.ErrNoFile)
	if isAnswer && gitref.IsHash(commit) { // a branch has another commit next time
		inCommits.SetPermanent(file, topText{content, err})
	}
	return content, err
}

func (r repository) topText(ctx context.Context, file topFile) ([]byte, error) {
	entry, err := cmdexec.Git(string(r), "ls-tree", "-z", "--long", "--full-tree", file.commit, "--", file.name).WithContext(ctx).Output()
	if err != nil {
		return nil, err
	}
	if entry == "" {
		return nil, fs.ErrNotExist
	}
	about, _, _ := strings.Cut(entry, "\t")
	is := strings.Fields(about) // the mode, the kind, the object and its size
	if len(is) != 4 || !strings.HasPrefix(is[0], "100") {
		return nil, place.ErrNoFile
	}
	if size, err := strconv.Atoi(is[3]); err != nil {
		return nil, fmt.Errorf("the size of %s in %s: %w", file.name, file.commit, err)
	} else if size > file.most {
		return nil, &place.TooLong{Version: is[2]}
	}
	return cmdexec.Git(string(r), "cat-file", "blob", is[2]).WithContext(ctx).OutputBytes()
}

// textIn is TopText for a file on the disk.
func textIn(path string, most int) ([]byte, error) {
	if is, err := os.Lstat(path); err != nil {
		return nil, err
	} else if !is.Mode().IsRegular() {
		return nil, place.ErrNoFile
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }() // it was only read
	content, err := io.ReadAll(io.LimitReader(file, int64(most)+1))
	if err == nil && len(content) > most {
		sum := sha256.Sum256(content) // of as much as tells that it is too long
		return nil, &place.TooLong{Version: hex.EncodeToString(sum[:])}
	}
	return content, err
}
