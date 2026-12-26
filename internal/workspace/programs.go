// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"slices"

	"latere.ai/x/wallfacer/internal/preview"
)

// checkPrograms makes the programs ready to be stored. had are the folders of the
// workspace before: the programs of one that has left it go with it.
func (w *Workspace) checkPrograms(had []string) error {
	programs, err := preview.Tidy(w.Programs)
	if err != nil {
		return err
	}
	kept := make([]preview.Program, 0, len(programs))
	for at, p := range programs {
		switch {
		case slices.Contains(w.Folders, p.Folder):
			kept = append(kept, p)
		case !slices.Contains(had, p.Folder):
			return &preview.ProgramError{At: at, Err: ErrFolderNotOf}
		}
	}
	w.Programs = kept
	return nil
}
