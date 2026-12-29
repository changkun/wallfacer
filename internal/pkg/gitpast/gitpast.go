// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitpast remembers what git has said about commits.
//
// A commit has the same parents and the same files for good, so an answer that follows from some
// commits stays true, and git is asked for it once. A task asks the same again and again: at each
// step of a merge, after each turn, and whenever somebody looks at it. The start of git takes longer
// than the answer, above all on Windows.
package gitpast

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
)

const (
	most    = 16 << 20 // the bytes of all answers together; then it begins anew
	mostOne = 64 << 10 // the bytes of one that is kept
)

var answers struct {
	mu   sync.Mutex
	of   map[string]string // by folder and command
	size int
}

// Ask runs a command of git in dir whose answer follows from the commits in its arguments alone.
// They are there by their hashes, because a name can be at another commit the next time. The answer
// is "" when git ends with 1, which is how it says that there is none.
func Ask(ctx context.Context, dir string, args ...string) (string, error) {
	key := dir + "\x00" + strings.Join(args, "\x00")
	if known, ok := remembered(key); ok {
		return known, nil
	}
	whole := hasWholeHistory(dir) // before git looks, in case that more is fetched meanwhile
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if gitrun.SaidNo(err) {
		out, err = nil, nil
	}
	if err != nil {
		return "", err
	}
	if whole {
		remember(key, string(out))
	}
	return string(out), nil
}

func remembered(key string) (answer string, ok bool) {
	answers.mu.Lock()
	defer answers.mu.Unlock()
	answer, ok = answers.of[key]
	return answer, ok
}

func remember(key, answer string) {
	size := len(key) + len(answer)
	if size > mostOne {
		return
	}
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if _, ok := answers.of[key]; ok { // somebody has asked at the same time
		return
	}
	if answers.of == nil || answers.size+size > most {
		answers.of, answers.size = map[string]string{}, 0
	}
	answers.of[key] = answer
	answers.size += size
}

// hasWholeHistory reports whether the history in a repository cannot become longer at its
// beginning. In one that was cloned with a limit a commit can get its parents later.
func hasWholeHistory(dir string) bool {
	repo, ok := gitfolder.Beside(dir)
	if !ok {
		return false
	}
	_, err := os.Stat(filepath.Join(repo.Common, "shallow"))
	return errors.Is(err, fs.ErrNotExist)
}
