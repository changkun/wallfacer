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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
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
	out, _, err := ask(ctx, dir, args)
	return out, err
}

// AskWith is Ask for an answer that follows from the refs below a name too, such as "refs/tags".
func AskWith(ctx context.Context, dir, refs string, args ...string) (string, error) {
	are, err := gitref.Below(ctx, dir, refs)
	if err != nil {
		return "", err
	}
	out, asked, err := ask(ctx, dir, args, digest(are))
	if err != nil || !asked {
		return out, err
	}
	// When a ref has changed meanwhile, it is not known which of them git has seen.
	if now, err := gitref.Below(ctx, dir, refs); err != nil || !slices.Equal(now, are) {
		forget(keyOf(dir, args, digest(are)))
	}
	return out, nil
}

func digest(refs []gitref.Ref) string {
	all := sha256.New()
	for _, ref := range refs {
		_, _ = fmt.Fprintf(all, "%s %s %s\n", ref.Name, ref.Object, ref.SameAs) // a hash takes everything
	}
	return hex.EncodeToString(all.Sum(nil))
}

func keyOf(dir string, args []string, given ...string) string {
	return strings.Join(slices.Concat([]string{dir}, args, given), "\x00")
}

// ask also says whether git was asked, and not the memory. The answer is kept for the same command
// in the same repository, given the same.
func ask(ctx context.Context, dir string, args []string, given ...string) (answer string, asked bool, err error) {
	key := keyOf(dir, args, given...)
	keeps := isFinal(dir) // before git looks, in case that more is fetched meanwhile
	if known, ok := remembered(key); ok && keeps {
		return known, false, nil
	}
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).OutputBytes()
	if gitrun.SaidNo(ctx, err) {
		out, err = nil, nil
	}
	if err != nil {
		return "", true, err
	}
	if keeps {
		remember(key, string(out))
	}
	return string(out), true, nil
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

func forget(key string) {
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if answer, ok := answers.of[key]; ok {
		delete(answers.of, key)
		answers.size -= len(key) + len(answer)
	}
}

// isFinal reports whether git reads the commits of a repository as they are for good. In one that was
// cloned with a limit a commit can get its parents later, and a person can have git read another one
// in the place of a commit. Of one with its refs in a table only git knows whether that is so.
func isFinal(dir string) bool {
	repo, ok := gitfolder.Beside(dir)
	return ok && !slices.ContainsFunc([]string{"shallow", "info/grafts", "refs/replace", "reftable"}, func(name string) bool {
		_, err := os.Stat(filepath.Join(repo.Common, name))
		return !errors.Is(err, fs.ErrNotExist)
	})
}
