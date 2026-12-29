// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package hooks is what a person has set to run at a moment in the life of a task, and how
// it runs. When a moment is there, and what follows from how a hook ends, is decided by
// package runner.
package hooks

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
)

// Moment is a point in the life of a task at which hooks run.
//
//ts:export HookMoment
type Moment string

// Landing is when accepted work has its turn: a hook sees exactly what is about to be
// published, and nothing is published when it fails.
const Landing Moment = "landing"

// The limits on what can be set.
const (
	MostHooks = 20 // at one moment

	usualLimit  = 30 * time.Minute
	mostMinutes = 240
)

// Hook is a command that runs at a moment.
//
//ts:export
type Hook struct {
	Run string `json:"run"`
	// Name is for the person. Without one a hook is called by its command.
	Name string `json:"name,omitempty"`
	// Within is the folder below the repository in which the command runs, with slashes, or
	// empty.
	Within string `json:"within,omitempty"`
	// Windows is the command there, where it is another one.
	Windows string `json:"windows,omitempty"`
	// Minutes is how long the hook may take. 0 is the usual limit.
	Minutes int `json:"minutes,omitzero"`
}

// Hooks are those of each moment, in the order in which they run. A moment with an empty list
// has been set, to nothing.
type Hooks map[Moment][]Hook

// Line is the command that runs on this computer.
func (h Hook) Line() string {
	if runtime.GOOS == "windows" {
		return cmp.Or(h.Windows, h.Run)
	}
	return h.Run
}

// Label is what the hook is called.
func (h Hook) Label() string { return cmp.Or(h.Name, h.Line()) }

// Of tells what runs from everything else that could: two hooks with the same Of do the same
// in the same repository.
func (h Hook) Of() string {
	sum := sha256.Sum256([]byte(h.Within + "\n" + h.Line()))
	return hex.EncodeToString(sum[:8])
}

// Limit is how long the hook may take.
func (h Hook) Limit() time.Duration {
	return cmp.Or(time.Duration(h.Minutes)*time.Minute, usualLimit)
}

// The reasons why hooks are not taken.
var (
	ErrMoment  = errors.New("there is no such moment")
	ErrRun     = errors.New("a hook has no command")
	ErrWithin  = errors.New("a hook runs outside of its repository")
	ErrMinutes = errors.New("a hook has a limit that cannot be kept")
	ErrMany    = errors.New("a moment has too many hooks")
)

// Tidy returns the hooks without the space around what a person typed. It fails when one of
// them cannot run.
func (h Hooks) Tidy() (Hooks, error) {
	tidy := make(Hooks, len(h))
	for moment, list := range h {
		switch {
		case moment != Landing:
			return nil, fmt.Errorf("%w: %q", ErrMoment, moment)
		case len(list) > MostHooks:
			return nil, fmt.Errorf("%s: %w", moment, ErrMany)
		}
		tidy[moment] = make([]Hook, 0, len(list))
		for at, hook := range list {
			hook, err := hook.tidy()
			if err != nil {
				return nil, fmt.Errorf("hook %d of %s: %w", at+1, moment, err)
			}
			tidy[moment] = append(tidy[moment], hook)
		}
	}
	return tidy, nil
}

func (h Hook) tidy() (Hook, error) {
	h.Run, h.Name, h.Windows = strings.TrimSpace(h.Run), strings.TrimSpace(h.Name), strings.TrimSpace(h.Windows)
	h.Within = path.Clean(filepath.ToSlash(strings.TrimSpace(h.Within)))
	switch {
	case h.Run == "":
		return h, ErrRun
	case !filepath.IsLocal(filepath.FromSlash(h.Within)):
		return h, ErrWithin
	case h.Minutes < 0 || h.Minutes > mostMinutes:
		return h, ErrMinutes
	}
	if h.Within == "." {
		h.Within = ""
	}
	return h, nil
}

var (
	failMoment = failure.New(http.StatusUnprocessableEntity, "hook_moment_unknown",
		"Hooks cannot run at this moment.")
	failRun = failure.New(http.StatusUnprocessableEntity, "hook_without_command",
		"Enter a command.")
	failWithin = failure.New(http.StatusUnprocessableEntity, "hook_outside_repository",
		"The folder must be inside the repository.")
	failMinutes = failure.New(http.StatusUnprocessableEntity, "hook_minutes_invalid",
		fmt.Sprintf("Enter a time limit between 1 and %d minutes.", mostMinutes))
	failMany = failure.New(http.StatusUnprocessableEntity, "hooks_too_many",
		fmt.Sprintf("No more than %d hooks can run at the same moment.", MostHooks))
)

// Failure returns how to answer a request with hooks that were refused here, and false when
// err is about something else.
func Failure(err error) (failure.Failure, bool) {
	for reason, answer := range map[error]failure.Failure{
		ErrMoment: failMoment, ErrRun: failRun, ErrWithin: failWithin, ErrMinutes: failMinutes, ErrMany: failMany,
	} {
		if errors.Is(err, reason) {
			return answer, true
		}
	}
	return failure.Failure{}, false
}
