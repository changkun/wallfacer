// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package project

import (
	"fmt"

	"latere.ai/x/wallfacer/internal/logger"
)

// Tell says to an agent of a project what should come out of it. It is empty when nobody has
// said that.
func (f Folder) Tell(id string) string {
	p, err := f.Find(id)
	if err != nil {
		logger.Store.Warn("an agent is not told of its project", "project", id, "error", err)
		return ""
	}
	if p.Goal == "" {
		return ""
	}
	return fmt.Sprintf("This is part of the project %q. What should come out of the project as a whole:\n\n%s", p.Name, p.Goal)
}

// Name returns the name of a project, and its ID when that cannot be read.
func (f Folder) Name(id string) string {
	p, err := f.Find(id)
	if err != nil {
		logger.Store.Warn("a project is called by its ID", "project", id, "error", err)
		return id
	}
	return p.Name
}
