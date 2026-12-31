// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package specplace

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/relpath"
)

// A Choice is where a person wants the specs of a repository.
//
//ts:export SpecsChoice
type Choice struct {
	// Folder is relative to the repository, with slashes. It is empty for specs in the app.
	Folder string `json:"folder"`
}

// ErrFolder is returned for a folder that cannot have specs: the repository itself, one outside
// of it, or one that belongs to git or to this program.
var ErrFolder = errors.New("specs cannot be in this folder")

// notForSpecs are the folders of a repository that have another owner.
var notForSpecs = []string{".git", ".latere", ".wallfacer", ".neutron"}

// Tidy returns the choice as it is stored, or [ErrFolder].
func (c Choice) Tidy() (Choice, error) {
	folder := strings.TrimSpace(filepath.ToSlash(c.Folder))
	if folder == "" {
		return Choice{}, nil
	}
	clean, err := relpath.Clean(folder)
	if err != nil {
		return Choice{}, errors.Join(ErrFolder, err)
	}
	if clean == "." || filepath.IsAbs(c.Folder) || slices.ContainsFunc(strings.Split(clean, "/"), hasOwner) {
		return Choice{}, ErrFolder
	}
	return Choice{Folder: clean}, nil
}

func hasOwner(name string) bool {
	return slices.ContainsFunc(notForSpecs, func(own string) bool { return strings.EqualFold(name, own) })
}

// Choices are those that count for one repository.
type Choices struct {
	Workspace Choice
	Own       *Choice // of the repository, nil when it goes by the workspace
}
