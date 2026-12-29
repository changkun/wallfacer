// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hookfile

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"sync"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/workspace"
)

// State is what the person has answered to a version of a file.
//
//ts:export HookFileState
type State string

// The states of a version.
const (
	Asks    State = "asks"    // the person has not answered yet, and nothing of it runs
	Allowed State = "allowed" // it runs
	Never   State = "never"   // no version of the file runs, and the hooks of the workspace do
)

// mostAllowed is how many versions of one file stay allowed, the last ones. A task that began
// earlier still has an earlier one.
const mostAllowed = 100

// answered is what the person has answered to the file of one folder.
type answered struct {
	// Never is set when no version of the file runs. The versions stay as they were for when
	// the person changes their mind.
	Never bool `json:"never,omitzero"`
	// Allowed are the sums of the versions that run, the last one at the end.
	Allowed []string `json:"allowed,omitempty"`
	// Last is the content of the last one, to tell what is different in the next.
	Last string `json:"last,omitempty"`
}

// A Book has what the person has answered to the files of repositories. It is about this
// computer, and in no backup. A nil Book has no answer to any.
type Book struct {
	path string

	mu      sync.Mutex
	folders map[string]answered // replaced as a whole
}

// Open reads the book that is kept in a folder. With an error the book is there all the same
// and has no answers, so the person is asked again.
func Open(dir string) (*Book, error) {
	b := &Book{path: filepath.Join(dir, "hook-trust.json"), folders: map[string]answered{}}
	text, err := wholefile.Read(b.path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err == nil {
		read := map[string]answered{}
		if err = json.Unmarshal(text, &read, jsonopt.Read); err == nil {
			b.folders = read
			return b, nil
		}
	}
	return b, fmt.Errorf("read which hooks of repositories are allowed: %w", err)
}

func (b *Book) of(folder string) answered {
	if b == nil {
		return answered{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.folders[folder]
}

// To returns what the person has answered to a version of a file.
func (b *Book) To(f *File) State {
	has := b.of(f.Folder)
	switch {
	case has.Never:
		return Never
	case f.Fault == "" && slices.Contains(has.Allowed, f.Sum):
		return Allowed
	}
	return Asks
}

// Before returns the hooks of the version that the person has allowed last, and false when
// there is none.
func (b *Book) Before(folder string) (hooks.Hooks, bool) {
	has := b.of(folder)
	if len(has.Allowed) == 0 {
		return nil, false
	}
	before, err := parse([]byte(has.Last))
	return before, err == nil // a later version of Wallfacer can read a file in another way
}

// ErrFault is returned for a file that cannot be allowed, because it cannot be used.
var ErrFault = errors.New("the file cannot be used")

// Allow has a version run from now on.
func (b *Book) Allow(f *File) error {
	if f.Fault != "" {
		return fmt.Errorf("%w: %s", ErrFault, f.Fault)
	}
	return b.answer(f.Folder, func(has answered) answered {
		allowed := slices.DeleteFunc(slices.Clone(has.Allowed), func(sum string) bool { return sum == f.Sum })
		allowed = append(allowed, f.Sum)
		return answered{Allowed: allowed[max(0, len(allowed)-mostAllowed):], Last: string(f.content)}
	})
}

// Refuse has no version of the file of a folder run, until one is allowed.
func (b *Book) Refuse(folder string) error {
	return b.answer(folder, func(has answered) answered {
		has.Never = true
		return has
	})
}

func (b *Book) answer(folder string, change func(answered) answered) error {
	if b == nil {
		return errors.New("there is no place to keep which hooks of a repository are allowed")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	next := maps.Clone(b.folders)
	next[folder] = change(next[folder])
	if err := wholefile.WriteJSON(b.path, next, 0o600); err != nil {
		return fmt.Errorf("keep which hooks of a repository are allowed: %w", err)
	}
	b.folders = next
	return nil
}

// Held is a file that the person has to answer to before its hooks run or others run in their
// place.
type Held struct{ File *File }

func (e *Held) Error() string {
	if e.File.Fault != "" {
		return e.File.Fault
	}
	return fmt.Sprintf("The hooks of %s are not allowed yet.", filepath.Base(e.File.Folder))
}

// At returns what runs at a moment for the work in a folder of a workspace whose repository
// has the file f, or nil: the list of the person for the folder, or that of the file, or that
// of the workspace. They are never mixed, and an empty one means that nothing runs. Only the
// review of the workspace stays beside a file that has none, because whoever can write to the
// repository could switch it off otherwise. The error is a [*Held] while it is up to an answer
// of the person.
func (b *Book) At(w workspace.Workspace, folder string, f *File, moment hooks.Moment) ([]hooks.Hook, error) {
	if own, chosen := w.HooksOf[folder][moment]; chosen {
		return own, nil
	}
	if f == nil || b.To(f) == Never {
		return w.Hooks[moment], nil
	}
	list, named := f.Hooks[moment]
	switch {
	case f.Fault == "" && !named:
		return w.Hooks[moment], nil
	case b.To(f) != Allowed:
		return nil, &Held{f}
	}
	if _, has := hooks.ReviewIn(list); !has {
		if review, wanted := hooks.ReviewIn(w.Hooks[moment]); wanted {
			list = append(slices.Clone(list), review)
		}
	}
	return list, nil
}

// Holds reports whether some moment of a task is up to an answer of the person, see [Book.At].
// A release is not one of them.
func (b *Book) Holds(w workspace.Workspace, folder string, f *File) bool {
	return slices.ContainsFunc(hooks.Moments, func(moment hooks.Moment) bool {
		_, err := b.At(w, folder, f, moment)
		return err != nil && moment != hooks.Released
	})
}
