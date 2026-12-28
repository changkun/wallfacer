// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitrun

import (
	"errors"
	"os"
)

// outer are the variables that tell git which repository to work on, whatever folder it is
// started in: those of `git rev-parse --local-env-vars` but the count of the settings, with
// which a person can set some for every repository.
var outer = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_SHALLOW_FILE", "GIT_GRAFT_FILE",
	"GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
}

// LeaveOuter makes this process, and all that it starts, forget the repository of a git that
// has started it. Git names it for its hooks, its aliases and the commands of a rebase, and
// every command in another folder would then work in that one.
func LeaveOuter() error {
	var errs []error
	for _, name := range outer {
		errs = append(errs, os.Unsetenv(name))
	}
	return errors.Join(errs...)
}
