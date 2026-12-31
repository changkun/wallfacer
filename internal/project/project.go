// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package project keeps the projects of a workspace. A project is one goal, with everything
// that is known about it: what belongs to one says so itself, by the ID of the project.
package project

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// First is the ID of the project that every workspace has. It is empty, so what says nothing
// about its project belongs to it.
const First = ""

const firstName = "General" // until somebody gives it another one

// The longest name and goal, in characters.
const (
	maxName = 80
	maxGoal = 2000
)

// The reasons not to change the projects.
var (
	ErrNotFound = errors.New("there is no such project")
	ErrName     = errors.New("a project needs a name of one line, with no more than 80 characters")
	ErrGoal     = errors.New("the goal is too long")
	ErrTaken    = errors.New("another project has this name")
	ErrFirst    = errors.New("the first project of a workspace stays open")
	ErrChanged  = errors.New("the project was changed in the meantime")
)

// A Project is one goal in a workspace.
//
//ts:export Project
type Project struct {
	ID   string `json:"id"` // empty for [First]
	Name string `json:"name"`
	// Goal is what should come out of it, for people and for their agents. It can be empty.
	Goal    string    `json:"goal"`
	Specs   []Spec    `json:"specs,omitempty"`
	Created time.Time `json:"created,omitzero"`
	Closed  time.Time `json:"closed,omitzero"` // zero while it is open
	// Alone is set when the agents of its chats change the board by themselves, as far as the
	// rules of the organization let them. Otherwise a person presses for each change. It is the
	// choice of whoever uses this computer, whose agents these are: a team is not told of it.
	Alone bool `json:"alone,omitzero"`
}

// A Change gives a project what is not nil.
type Change struct {
	Name   *string `json:"name"`
	Goal   *string `json:"goal"`
	Closed *bool   `json:"closed"`
	Alone  *bool   `json:"alone"`
}

// IsForAll reports whether something changes that a team has in common.
func (c Change) IsForAll() bool { return c.Name != nil || c.Goal != nil || c.Closed != nil }

// A Folder has the projects of one workspace. Two of the same folder may be used at once.
type Folder struct{ dir string }

// Of returns the projects of the workspace whose data are in the folder data.
func Of(data string) Folder { return Folder{data} }

const file = "projects.json"

// changing makes reading the file and writing it again one step.
var changing sync.Mutex

// List returns the projects: the first one, then the others by their names, and those that are
// closed after all that are open. There is always one.
func (f Folder) List() ([]Project, error) {
	var kept struct {
		Projects []Project `json:"projects"`
	}
	data, err := wholefile.Read(filepath.Join(f.dir, file))
	if err == nil {
		err = json.Unmarshal(data, &kept, jsonopt.Read)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the projects: %w", err)
	}
	if !slices.ContainsFunc(kept.Projects, isFirst) {
		kept.Projects = append(kept.Projects, Untouched())
	}
	slices.SortStableFunc(kept.Projects, inOrder)
	return kept.Projects, nil
}

func isFirst(p Project) bool { return p.ID == First }

// Untouched returns the first project as each workspace has it at the beginning.
func Untouched() Project { return Project{Name: firstName} }

// IsUntouched reports whether nobody has said anything about the project, which is the first
// one of a workspace.
func (p Project) IsUntouched() bool {
	return isFirst(p) && p.Name == firstName && p.Goal == "" && len(p.Specs) == 0 && !p.Alone
}

func inOrder(a, b Project) int {
	rank := func(p Project) int {
		switch {
		case isFirst(p):
			return 0
		case p.Closed.IsZero():
			return 1
		default:
			return 2
		}
	}
	return cmp.Or(rank(a)-rank(b), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
}

// Find returns the project with this ID.
func (f Folder) Find(id string) (Project, error) {
	all, err := f.List()
	if err != nil {
		return Project{}, err
	}
	if i := indexOf(all, id); i >= 0 {
		return all[i], nil
	}
	return Project{}, ErrNotFound
}

func indexOf(all []Project, id string) int {
	return slices.IndexFunc(all, func(p Project) bool { return p.ID == id })
}

// Create makes a project.
func (f Folder) Create(name, goal string) (Project, error) {
	made := Project{ID: uuid.NewString(), Created: time.Now().UTC().Truncate(time.Second)}
	err := f.change(func(all []Project) ([]Project, error) {
		err := made.take(Change{Name: &name, Goal: &goal}, all)
		return append(all, made), err
	})
	return made, err
}

// Change changes a project and returns what it has become.
func (f Folder) Change(id string, c Change) (Project, error) {
	var changed Project
	err := f.change(func(all []Project) ([]Project, error) {
		i := indexOf(all, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		err := all[i].take(c, all)
		changed = all[i]
		return all, err
	})
	return changed, err
}

// Take has a project be what others have made of it, unless somebody has changed it since it
// was read as was, which is nil when it was not there. Two can have the same name then: nobody
// could know of both.
func (f Folder) Take(was *Project, now Project) error {
	return f.change(func(all []Project) ([]Project, error) {
		i := indexOf(all, now.ID)
		if i < 0 && was == nil {
			return append(all, now), nil
		}
		if i < 0 || was == nil || !reflect.DeepEqual(all[i], *was) {
			return nil, ErrChanged
		}
		all[i] = now
		return all, nil
	})
}

// change writes what do makes of the projects, unless it refuses.
func (f Folder) change(do func([]Project) ([]Project, error)) error {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.List()
	if err != nil {
		return err // a file that cannot be read is not replaced by one that lacks what is in it
	}
	if all, err = do(all); err != nil {
		return err
	}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fmt.Errorf("store the projects: %w", err)
	}
	if err := wholefile.WriteJSON(filepath.Join(f.dir, file), map[string]any{"projects": all}, 0o600); err != nil {
		return fmt.Errorf("store the projects: %w", err)
	}
	return nil
}

// CheckName returns a name as a project has it, or [ErrName].
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName || strings.ContainsAny(name, "\r\n") {
		return "", ErrName
	}
	return name, nil
}

// CheckGoal returns a goal as a project has it, or [ErrGoal].
func CheckGoal(goal string) (string, error) {
	goal = strings.TrimSpace(goal)
	if utf8.RuneCountInString(goal) > maxGoal {
		return "", ErrGoal
	}
	return goal, nil
}

// take changes the project, or says why one of all cannot become this.
func (p *Project) take(c Change, all []Project) error {
	if c.Name != nil {
		name, err := CheckName(*c.Name)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(all, func(o Project) bool { return o.ID != p.ID && strings.EqualFold(o.Name, name) }) {
			return ErrTaken
		}
		p.Name = name
	}
	if c.Goal != nil {
		goal, err := CheckGoal(*c.Goal)
		if err != nil {
			return err
		}
		p.Goal = goal
	}
	if c.Alone != nil {
		p.Alone = *c.Alone
	}
	switch {
	case c.Closed == nil:
	case !*c.Closed:
		p.Closed = time.Time{}
	case isFirst(*p):
		return ErrFirst
	case p.Closed.IsZero():
		p.Closed = time.Now().UTC().Truncate(time.Second)
	}
	return nil
}
