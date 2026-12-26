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
// workspace before: the choices of one that has left it go with it.
func (w *Workspace) checkShipping(had []string) error {
	tidy, err := w.Shipping.Tidy()
	if tidy != (shipchoice.Shipping{}) && err != nil {
		return err
	}
	w.Shipping = tidy
	of := make(map[string]shipchoice.Shipping, len(w.ShippingOf))
	for folder, s := range w.ShippingOf {
		switch {
		case slices.Contains(w.Folders, folder):
			tidy, err := s.Tidy()
			if err != nil {
				return &FolderError{Path: folder, Err: err}
			}
			of[folder] = tidy
		case !slices.Contains(had, folder):
			return &FolderError{Path: folder, Err: ErrFolderNotOf}
		}
	}
	w.ShippingOf = of
	return nil
}

// PushByDefault gives the choice to push to all workspaces that have none. It is
// for a setting of the whole server that existed before the choices did.
func (m *Manager) PushByDefault() error {
	return m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		for i := range groups {
			if groups[i].Shipping == (shipchoice.Shipping{}) {
				groups[i].Shipping = shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone}
			}
		}
		return groups, nil
	})
}
