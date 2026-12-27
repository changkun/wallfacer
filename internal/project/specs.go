// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package project

import (
	"fmt"
	"slices"
	"strings"
)

// A Spec is a file of a repository, so it does not say itself which project it belongs to. The
// project names it, and it stands for the specs below it as well.
//
//ts:export ProjectSpec
type Spec struct {
	Folder string `json:"folder"` // of the workspace
	Path   string `json:"path"`   // in the folder, as "specs/…"
}

// holds reports whether o is this spec or one below it.
func (s Spec) holds(o Spec) bool {
	return s.Folder == o.Folder && (s.Path == o.Path || strings.HasPrefix(o.Path, strings.TrimSuffix(s.Path, ".md")+"/"))
}

// OfSpec returns the project of a spec: the one that names it, or else the one that names the
// nearest spec above it. named is false when none does, and then it is [First].
func OfSpec(all []Project, s Spec) (id string, named bool) {
	nearest := 0
	for _, p := range all {
		for _, has := range p.Specs {
			if has.holds(s) && len(has.Path) > nearest {
				id, named, nearest = p.ID, true, len(has.Path)
			}
		}
	}
	return id, named
}

// TakeSpecs has specs belong to a project, each with those below it.
func (f Folder) TakeSpecs(id string, specs []Spec) error {
	return f.change(func(all []Project) ([]Project, error) {
		to := indexOf(all, id)
		if to < 0 {
			return nil, ErrNotFound
		}
		for _, s := range specs {
			for i := range all {
				all[i].Specs = slices.DeleteFunc(all[i].Specs, s.holds)
			}
			if in, _ := OfSpec(all, s); in != id {
				all[to].Specs = append(all[to].Specs, s)
			}
		}
		return all, nil
	})
}

const maxSpecsTold = 40

// tellOfSpecs says which specs are those of a project, and nothing when no project names any.
func tellOfSpecs(all []Project, p Project) string {
	what, specs := "The specs of this project, each with those below it", p.Specs
	if isFirst(p) {
		what, specs = "These specs, each with those below it, belong to other projects", nil
		for _, o := range all {
			if !isFirst(o) {
				specs = append(specs, o.Specs...)
			}
		}
	}
	if len(specs) == 0 {
		return ""
	}
	var said strings.Builder
	said.WriteString(what + ":\n")
	for _, s := range specs[:min(len(specs), maxSpecsTold)] { // utf8-safe: element slice, not a string
		said.WriteString("\n- `" + s.Path + "`")
	}
	if more := len(specs) - maxSpecsTold; more > 0 {
		fmt.Fprintf(&said, "\n- and %d more", more)
	}
	return said.String()
}
