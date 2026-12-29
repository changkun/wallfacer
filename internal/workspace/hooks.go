// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"maps"

	"latere.ai/x/wallfacer/internal/hooks"
)

// HooksAt returns what runs at a moment for the work in a folder: the list of the folder,
// or that of the workspace. The two are never mixed, and a list of the folder that is empty
// means that nothing runs there.
func (w Workspace) HooksAt(folder string, moment hooks.Moment) []hooks.Hook {
	if own, chosen := w.HooksOf[folder][moment]; chosen {
		return own
	}
	return w.Hooks[moment]
}

// checkHooks makes the hooks ready to be stored. had are the folders of the workspace before.
func (w *Workspace) checkHooks(had []string) (err error) {
	if w.Hooks, err = w.Hooks.Tidy(); err != nil {
		return err
	}
	w.HooksOf, err = ofFolders(w, had, w.HooksOf, hooks.Hooks.Tidy)
	maps.DeleteFunc(w.HooksOf, func(_ string, own hooks.Hooks) bool { return len(own) == 0 })
	return err
}
