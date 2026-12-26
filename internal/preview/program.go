// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// PortWord is the word of a command that stands for the port of its program.
const PortWord = "{port}"

// MostPrograms is how many programs an app can have.
const MostPrograms = 12

// A Program is one of those that make an app, as a person chose it.
//
//ts:export AppProgram
type Program struct {
	Name string `json:"name"`
	// Folder is a folder of the workspace, and Within the one below it where the
	// program runs, with slashes, or empty.
	Folder string `json:"folder"`
	Within string `json:"within"`
	// Prepare runs before the first start in each copy of the folder, or is empty.
	Prepare string `json:"prepare"`
	Start   string `json:"start"`
	// Variables is a file with variables for the program, or empty. A path that is not
	// complete begins where the program runs, in the folder of the person.
	Variables string `json:"variables"`
}

// The reasons why programs are not taken.
var (
	ErrName   = errors.New("a program has no name that its variables can have too")
	ErrTwice  = errors.New("two programs have the same name")
	ErrStart  = errors.New("a program has no command that starts it")
	ErrWithin = errors.New("a program runs outside of its folder")
	ErrMany   = errors.New("an app has too many programs")
)

// A ProgramError says which program was not taken, by its place in the list.
type ProgramError struct {
	At  int
	Err error
}

func (e *ProgramError) Error() string { return fmt.Sprintf("program %d: %v", e.At+1, e.Err) }

// Unwrap returns the reason.
func (e *ProgramError) Unwrap() error { return e.Err }

var names = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ._-]{0,39}$`)

// Tidy returns the programs without the space around what a person typed. It fails with a
// ProgramError when one of them cannot run.
func Tidy(programs []Program) ([]Program, error) {
	if len(programs) > MostPrograms {
		return nil, ErrMany
	}
	tidy := make([]Program, 0, len(programs))
	for at, p := range programs {
		p.Name, p.Prepare, p.Start = strings.TrimSpace(p.Name), strings.TrimSpace(p.Prepare), strings.TrimSpace(p.Start)
		p.Variables = strings.TrimSpace(p.Variables)
		p.Within = path.Clean(filepath.ToSlash(strings.TrimSpace(p.Within)))
		var wrong error
		switch {
		case !names.MatchString(p.Name):
			wrong = ErrName
		case slices.ContainsFunc(tidy, func(other Program) bool { return other.prefix() == p.prefix() }):
			wrong = ErrTwice
		case p.Start == "":
			wrong = ErrStart
		case !filepath.IsLocal(filepath.FromSlash(p.Within)):
			wrong = ErrWithin
		}
		if wrong != nil {
			return nil, &ProgramError{At: at, Err: wrong}
		}
		if p.Within == "." {
			p.Within = ""
		}
		tidy = append(tidy, p)
	}
	return tidy, nil
}

// prefix is what the variables that tell others of the program begin with.
func (p Program) prefix() string {
	return strings.ToUpper(strings.NewReplacer(" ", "_", ".", "_", "-", "_").Replace(p.Name))
}

// A Place is a program where it runs.
type Place struct {
	Program

	dir       string
	variables string // the file, or empty
}

// In returns the program as it runs in root, which is its folder or a copy of it. Its
// variables come from the folder, because a copy has no file that git ignores.
func (p Program) In(root string) Place {
	place := Place{Program: p, dir: filepath.Join(root, filepath.FromSlash(p.Within))}
	switch {
	case p.Variables == "":
	case filepath.IsAbs(p.Variables):
		place.variables = p.Variables
	default:
		place.variables = filepath.Join(p.Folder, filepath.FromSlash(p.Within), filepath.FromSlash(p.Variables))
	}
	return place
}
