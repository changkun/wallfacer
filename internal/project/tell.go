// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package project

import (
	"cmp"
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
)

// Tell says to an agent of a project what should come out of it and which specs it has. It is
// empty when nobody has said that.
func (f Folder) Tell(id string) string {
	all, err := f.List()
	i := indexOf(all, id)
	if err != nil || i < 0 {
		logger.Store.Warn("an agent is not told of its project", "project", id, "error", cmp.Or(err, ErrNotFound))
		return ""
	}
	p, said := all[i], []string{}
	if p.Goal != "" {
		said = append(said, "What should come out of the project as a whole:\n\n"+p.Goal)
	}
	if specs := tellOfSpecs(all, p); specs != "" {
		said = append(said, specs)
	}
	if len(said) == 0 {
		return ""
	}
	return fmt.Sprintf("This is part of the project %q. ", p.Name) + strings.Join(said, "\n\n")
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
