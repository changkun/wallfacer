// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"latere.ai/x/wallfacer/internal/failure"
	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// Several files refuse something with these.
var (
	FailNoWorkspace = failure.New(failure.Unavailable, "no_workspace",
		"This workspace has no folder. Add one first.")
	FailTaskNotFound = failure.New(failure.NotFound, "task_not_found",
		"This task was not found. It may have been deleted.")
	FailInvalidID = failure.New(failure.Invalid, "invalid_id",
		"The task or routine was not found. Reload the page.")
	FailFolderNotInWorkspace = failure.New(failure.Invalid, "folder_not_in_workspace",
		"This folder is not in the workspace. Reload the page.")
)

// Refusal is why something that was asked for cannot be used.
type Refusal struct {
	Failure failure.Failure
	Cause   error
	Details map[string]any
	Theirs  *joining.Refusal // of the server of the team, which is told in its own words
}

// About names the task of a batch that is refused.
func (f *Refusal) About(ref string) *Refusal {
	if f.Details == nil {
		f.Details = map[string]any{}
	}
	f.Details["ref"] = ref
	return f
}
