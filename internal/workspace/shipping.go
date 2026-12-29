// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"cmp"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// ErrFolderNotOf says that a repository with choices of its own is in no such workspace.
var ErrFolderNotOf = errors.New("the folder is not in the workspace")

// ShippingFor returns the choices that count for a folder of the workspace: its
// own, or those of the workspace. Work of a workspace without a choice lands on
// this computer and is not released.
func (w Workspace) ShippingFor(folder string) shipchoice.Shipping {
	s, own := w.ShippingOf[folder]
	if !own {
		s = w.Shipping
	}
	s.Land, s.Release = cmp.Or(s.Land, shipchoice.LandHere), cmp.Or(s.Release, shipchoice.ReleaseNone)
	return s
}

// checkShipping makes the choices ready to be stored. had are the folders of the
// workspace before.
func (w *Workspace) checkShipping(had []string) error {
	tidy, err := w.Shipping.Tidy()
	if tidy != (shipchoice.Shipping{}) && err != nil {
		return err
	}
	w.Shipping = tidy
	w.ShippingOf, err = ofFolders(w, had, w.ShippingOf, shipchoice.Shipping.Tidy)
	return err
}

// ofFolders returns what is chosen for single folders of the workspace, each made ready by
// tidy. had are the folders of the workspace before: the choices of one that has left it go
// with it.
func ofFolders[T any](w *Workspace, had []string, chosen map[string]T, tidy func(T) (T, error)) (map[string]T, error) {
	of := make(map[string]T, len(chosen))
	for folder, choice := range chosen {
		switch {
		case slices.Contains(w.Folders, folder):
			choice, err := tidy(choice)
			if err != nil {
				return nil, &FolderError{Path: folder, Err: err}
			}
			of[folder] = choice
		case !slices.Contains(had, folder):
			return nil, &FolderError{Path: folder, Err: ErrFolderNotOf}
		}
	}
	return of, nil
}
