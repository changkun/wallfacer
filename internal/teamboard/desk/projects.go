// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// met are the projects as both sides had them last, by their IDs. What differs from that on
// one side was changed there.
type met map[string]teamboard.Project

// metFile is beside the projects of the workspace.
const metFile = "team-projects.json"

type metOnDisk struct {
	Board    string              `json:"board"`
	Projects []teamboard.Project `json:"projects"`
}

func (d *Desk) readMet() (met, error) {
	var kept metOnDisk
	data, err := wholefile.Read(filepath.Join(d.tasks.DataDir(), metFile))
	if err == nil {
		err = json.Unmarshal(data, &kept, jsonopt.Read)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read what the team knows of the projects: %w", err)
	}
	known := met{}
	if kept.Board == d.board {
		for _, p := range kept.Projects {
			known[p.ID] = p
		}
	}
	return known, nil
}

func (d *Desk) writeMet(known met) error {
	kept := metOnDisk{Board: d.board}
	for _, p := range known {
		kept.Projects = append(kept.Projects, p)
	}
	if err := wholefile.WriteJSON(filepath.Join(d.tasks.DataDir(), metFile), kept, 0o600); err != nil {
		return fmt.Errorf("store what the team knows of the projects: %w", err)
	}
	return nil
}

// sameProjects gives both sides the same projects. Each part of one that was changed on one
// side only is that of this side, and otherwise the server has the last word.
func (r *round) sameProjects(ctx context.Context) error {
	return r.try(ctx, "projects", func() error {
		here, err := r.tasks.Projects().List()
		if err != nil {
			return err
		}
		// Most rounds are about tasks, and to compare the specs asks git about each folder.
		now := settled{here, r.told.Projects}
		if reflect.DeepEqual(now, r.settled) {
			return nil
		}
		all, err := r.bringProjects(ctx, here)
		if err == nil && all && !r.did {
			r.settled = now
		}
		return err
	})
}

// settled are projects that are the same on both sides.
type settled struct {
	here  []project.Project
	there []teamboard.Project
}

// bringProjects reports whether none is left out.
func (r *round) bringProjects(ctx context.Context, here []project.Project) (all bool, err error) {
	known, err := r.readMet()
	if err != nil {
		return false, err
	}
	m := &merging{round: r, known: known}
	all = true
	bring := func(id string, mine *project.Project) error {
		key := "project " + id
		err := r.try(ctx, key, func() error { return m.bring(ctx, id, mine) })
		all = all && !r.refused[key]
		return err
	}
	for _, p := range here {
		if err := bring(p.ID, &p); err != nil {
			return false, err
		}
	}
	for _, p := range r.told.Projects {
		if !slices.ContainsFunc(here, func(h project.Project) bool { return h.ID == p.ID }) {
			if err := bring(p.ID, nil); err != nil {
				return false, err
			}
		}
	}
	return all, nil
}

// A merging brings the projects of both sides together.
type merging struct {
	*round
	known   met
	folders map[string]string // by their repositories, once a spec is spoken of
}

// bring has a project be the same on both sides. mine is nil when it is not here.
func (m *merging) bring(ctx context.Context, id string, mine *project.Project) error {
	i := indexOf(m.told, id)
	if i < 0 && mine.IsUntouched() {
		return nil // everybody has it
	}
	var theirs teamboard.Project
	switch {
	case i >= 0:
		theirs = m.told.Projects[i]
	case id == project.First:
		theirs = m.of(project.Untouched())
	}
	both := theirs
	if mine != nil {
		both = m.merged(*mine, theirs)
	}
	if theirs.Name == "" || !same(both, theirs) {
		var err error
		if both, err = m.at.PutProject(ctx, m.board, both); err != nil {
			return err
		}
		m.did = true
	}
	if mine == nil || !same(m.withFolders(both), m.of(*mine)) {
		if err := m.take(mine, m.from(both, mine)); err != nil {
			return err
		}
	}
	if last, ok := m.known[id]; ok && last.Version == both.Version {
		return nil
	}
	m.known[id] = both
	return m.writeMet(m.known)
}

// take has a project here become another one.
func (m *merging) take(was *project.Project, now project.Project) error {
	m.did = true
	err := m.tasks.Projects().Take(was, now)
	if errors.Is(err, project.ErrChanged) {
		return nil // the next round knows
	}
	if err != nil {
		return err
	}
	m.here.Changed()
	return nil
}

// MayChangeProject reports whether the person may change a project of the board, and not only
// say what belongs to it.
func (d *Desk) MayChangeProject(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return mayChange(d.view, id)
}

// mayChange is true for one that the board does not have yet, too, because whoever has made it
// leads it, and while nothing is known of the board.
func mayChange(v teamboard.View, id string) bool {
	return v.You == "" || id != project.First && indexOf(v, id) < 0 ||
		teamboard.May(v.You, teamboard.ActProject, teamboard.Held{teamboard.PartLead: v.LeadOf(id), teamboard.PartHolder: v.Board.Owner})
}

func indexOf(v teamboard.View, id string) int {
	return slices.IndexFunc(v.Projects, func(p teamboard.Project) bool { return p.ID == id })
}

// merged returns what a project becomes that is here and that is theirs on the server, which
// has no name when it is not there. The name, the goal and whether it is open are
// theirs when the person may not change them, which was so when they did or has come since.
func (m *merging) merged(here project.Project, theirs teamboard.Project) teamboard.Project {
	mine := m.of(here)
	last, ok := m.known[mine.ID]
	switch {
	case theirs.Name == "":
		return mine
	case theirs.Version == 0:
		last = theirs
	case !ok:
		return theirs
	}
	both, may := theirs, mayChange(m.told, mine.ID)
	if may && mine.Name != last.Name {
		both.Name = mine.Name
	}
	if may && mine.Goal != last.Goal {
		both.Goal = mine.Goal
	}
	if may && !mine.Closed.Equal(last.Closed) {
		both.Closed = mine.Closed
	}
	both.Specs = slices.Clone(theirs.Specs)
	was := m.withFolders(last).Specs
	// One in a folder that the workspace has no more can be one of those that seem to be gone.
	if len(mine.Specs) == len(here.Specs) {
		both.Specs = slices.DeleteFunc(both.Specs, func(s teamboard.ProjectSpec) bool {
			return slices.Contains(was, s) && !slices.Contains(mine.Specs, s)
		})
	}
	for _, s := range mine.Specs {
		if !slices.Contains(was, s) && !slices.Contains(both.Specs, s) {
			both.Specs = append(both.Specs, s)
		}
	}
	return both
}

// same reports whether two are the same for people. The order of the specs says nothing.
func same(a, b teamboard.Project) bool {
	return a.Name == b.Name && a.Goal == b.Goal && a.Closed.Equal(b.Closed) && len(a.Specs) == len(b.Specs) &&
		!slices.ContainsFunc(a.Specs, func(s teamboard.ProjectSpec) bool { return !slices.Contains(b.Specs, s) })
}

// of returns a project that is here as the board has it. A spec that the others cannot have is
// not in it.
func (m *merging) of(p project.Project) teamboard.Project {
	on := teamboard.Project{ID: p.ID, Name: p.Name, Goal: p.Goal, Created: p.Created, Closed: p.Closed}
	for _, s := range p.Specs {
		if !m.here.SharesSpecs(s.Folder) {
			continue
		}
		for repository, folder := range m.places() {
			if folder == s.Folder {
				on.Specs = append(on.Specs, teamboard.ProjectSpec{Repository: repository, Path: s.Path})
			}
		}
	}
	return on
}

// from returns a project of the board as it is here in place of mine, whose specs that the
// others cannot have stay, as does what its agents may do here.
func (m *merging) from(p teamboard.Project, mine *project.Project) project.Project {
	here := project.Project{ID: p.ID, Name: p.Name, Goal: p.Goal, Created: p.Created, Closed: p.Closed}
	for _, s := range m.withFolders(p).Specs {
		here.Specs = append(here.Specs, project.Spec{Folder: m.places()[s.Repository], Path: s.Path})
	}
	if mine != nil {
		here.Alone = mine.Alone
		for _, s := range mine.Specs {
			if !slices.ContainsFunc(m.of(*mine).Specs, func(o teamboard.ProjectSpec) bool {
				return m.places()[o.Repository] == s.Folder && o.Path == s.Path
			}) {
				here.Specs = append(here.Specs, s)
			}
		}
	}
	return here
}

// withFolders returns a project without the specs in repositories of which there is no folder
// here.
func (m *merging) withFolders(p teamboard.Project) teamboard.Project {
	p.Specs = slices.DeleteFunc(slices.Clone(p.Specs), func(s teamboard.ProjectSpec) bool { return m.places()[s.Repository] == "" })
	return p
}

func (m *merging) places() map[string]string {
	if m.folders == nil {
		m.folders = m.here.Repositories()
	}
	return m.folders
}
