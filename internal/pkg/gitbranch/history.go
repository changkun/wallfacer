// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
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

// A commit has the same parents for good, so what git says about the history of some commits stays
// true, and git is asked for it once. A task asks the same again and again: at each step of a merge,
// and whenever somebody looks at it. The start of git takes longer than the answer, above all on
// Windows.
var answers struct {
	mu sync.Mutex
	of map[string]string // by folder and command
}

// mostAnswers is how many are kept, of a few hundred bytes each. Then it begins anew.
const mostAnswers = 10_000

// ofHistory runs a command of git whose answer follows from the history of the commits in its
// arguments, which are hashes. The answer is "" when git says that there is none.
func ofHistory(ctx context.Context, dir string, args ...string) (string, error) {
	key := dir + "\x00" + strings.Join(args, "\x00")
	answers.mu.Lock()
	known, ok := answers.of[key]
	answers.mu.Unlock()
	if ok {
		return known, nil
	}
	whole := hasWholeHistory(dir) // before git looks, in case that more is fetched meanwhile
	out, err := cmdexec.Git(dir, args...).WithContext(ctx).Output()
	if gitrun.SaidNo(err) {
		out, err = "", nil
	}
	if err != nil || !whole {
		return out, err
	}
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if answers.of == nil || len(answers.of) >= mostAnswers {
		answers.of = map[string]string{}
	}
	answers.of[key] = out
	return out, nil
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

// hashes returns the commits that some names are at now. A name that is at none is an error.
func hashes(ctx context.Context, dir string, names ...string) ([]string, error) {
	at := slices.Clone(names)
	for i, name := range names {
		if gitref.IsHash(name) {
			continue
		}
		commit, err := gitref.Tip(ctx, dir, name)
		if err != nil {
			return nil, err
		}
		if commit == "" {
			return nil, fmt.Errorf("%s has no commit at %s", dir, name)
		}
		at[i] = commit
	}
	return at, nil
}

// common returns the last commit that the first of some commits has in common with any of the
// others, or "" when there is none.
func common(ctx context.Context, dir string, commits []string) (string, error) {
	if slices.Contains(commits[1:], commits[0]) {
		return commits[0], nil
	}
	return ofHistory(ctx, dir, append([]string{"merge-base"}, commits...)...)
}
