// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// WorkBegins returns the commit after which the changes of a task in a folder begin. It
// is the target when the two share no history.
func WorkBegins(ctx context.Context, task *store.Task, folder string) (string, error) {
	if copied := task.WorktreePaths[folder]; foldercopy.Is(copied) {
		return foldercopy.FirstCommit(copied)
	}
	if base, err := ForkPoint(ctx, task, folder); err == nil {
		return base, nil
	}
	return Target(ctx, task, folder)
}

// lookPaths name the files whose changes a person looks at before the work of the home
// lands in a folder.
func (r *Runner) lookPaths(h home, folder string) look.Paths {
	return r.rules.Of(folder).Paths(r.choicesOf(h).LookAt)
}

// ToLookAt returns the changes of a task that a person looks at before they land.
func (r *Runner) ToLookAt(ctx context.Context, task *store.Task) ([]look.File, error) {
	h := r.homeOf(task.ID)
	var all []look.File
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		paths, c := r.lookPaths(h, folder), workcopy.Copy{Folder: folder, Dir: task.WorktreePaths[folder]}
		away := c.State() == workcopy.Away
		if len(paths) == 0 || !away && !onDisk(c.Dir) {
			continue // it has landed there, or is lost, which the landing says
		}
		from, err := WorkBegins(ctx, task, folder)
		if err != nil {
			return nil, err
		}
		to := ""
		if away {
			if to, err = c.Content(ctx); err != nil {
				return nil, err
			}
		}
		files, err := look.Read(ctx, folder, workcopy.At(c.Dir), from, to, paths)
		if err != nil {
			return nil, err
		}
		all = append(all, files...)
	}
	return all, nil
}

// wantLooks hands the work to its person when it has changes that they look at before it
// lands and have not looked at as they are now: no person has accepted the work, or its
// agent has changed it since.
func (l *landing) wantLooks(ctx context.Context, task *store.Task, p *part) error {
	paths := l.r.lookPaths(l.home, p.folder)
	if len(paths) == 0 || p.empty || p.published || l.byMerge { // whoever merged it on the host has looked there
		return nil
	}
	from := p.base
	if p.plain {
		var err error
		if from, err = foldercopy.FirstCommit(p.worktree); err != nil {
			return err
		}
	}
	files, err := look.Read(ctx, p.folder, p.worktree, from, "", paths)
	if err != nil {
		return err
	}
	switch missing := look.Missing(files, task.Landing.LookedAt); {
	case len(missing) == 0:
		return nil
	case len(task.Landing.LookedAt) == 0:
		return forPerson(store.ProblemLook, nil, "%s must be reviewed by a person before the merge.", few(namesOf(missing)))
	default:
		return forPerson(store.ProblemLook, nil, "%s has changed since you looked at it. Look at it again, and accept the work.", few(namesOf(missing)))
	}
}

func namesOf(files []look.File) []string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Path)
	}
	return names
}

// lookedAt says what the person has looked at in a folder, for the record.
func lookedAt(task *store.Task, folder string) string {
	return strings.Join(namesOf(slices.DeleteFunc(slices.Clone(task.Landing.LookedAt), func(f look.File) bool { return f.Folder != folder })), ", ")
}
