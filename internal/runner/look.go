// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// WorkBegins returns the commit after which the changes of a task in a folder begin. When the
// work shares no history with its target, that is the last one of the target, or the one that the
// work was begun from when the target is gone.
func WorkBegins(ctx context.Context, task *store.Task, folder string) (string, error) {
	if copied := task.WorktreePaths[folder]; foldercopy.Is(copied) {
		return foldercopy.FirstCommit(ctx, copied)
	}
	if base, err := ForkPoint(ctx, task, folder); err == nil {
		return base, nil
	}
	target, err := Target(ctx, task, folder)
	if err != nil {
		return "", err
	}
	at, err := readTips(ctx, folder, target)
	if err != nil {
		return "", err
	}
	start, err := workcopy.Start(ctx, task.WorktreePaths[folder])
	if err != nil {
		return "", err
	}
	if base := cmp.Or(at.here, at.remote, start); base != "" {
		return base, nil
	}
	return "", &gitbranch.Gone{Repo: folder, Branch: target}
}

// lookPaths name the files whose changes a person looks at before the work of the home
// lands in a folder. The file with the hooks is always one: it decides what checks the work.
func (r *Runner) lookPaths(h home, folder string) look.Paths {
	return slices.Concat(look.Paths{"/" + hookfile.Name}, r.rules.Of(folder).Paths(r.choicesOf(h).LookAt))
}

// ToLookAt returns the changes of a task that a person looks at before they land.
func (r *Runner) ToLookAt(ctx context.Context, task *store.Task) ([]look.File, error) {
	h := r.homeOf(task.ID)
	var all []look.File
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		paths, c := r.lookPaths(h, folder), workcopy.Copy{Folder: folder, Dir: task.WorktreePaths[folder]}
		away := c.State() == workcopy.Away
		if !away && !onDisk(c.Dir) {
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
func (l *landing) wantLooks(ctx context.Context, task *store.Task, p *share) error {
	paths := l.r.lookPaths(l.home, p.folder)
	if p.empty || p.published || l.byMerge { // whoever merged it on the host has looked there
		return nil
	}
	from := p.base
	if p.plain {
		var err error
		if from, err = foldercopy.FirstCommit(ctx, p.worktree); err != nil {
			return err
		}
	}
	files, err := look.Read(ctx, p.folder, p.worktree, from, "", paths)
	if err != nil {
		return err
	}
	switch missing := look.Missing(files, task.Landing.LookedAt); {
	case len(missing) == 0:
		return l.allowLookedAt(ctx, p, files)
	case len(task.Landing.LookedAt) == 0:
		return forPerson(store.ProblemLook, nil, "%s must be reviewed by a person before the merge.", few(namesOf(missing)))
	default:
		return forPerson(store.ProblemLook, nil, "%s has changed since your review. Review it, then %s.", few(namesOf(missing)), l.merge())
	}
}

// allowLookedAt allows the hooks of a repository as the work has them, when its person has
// looked at that change. It does so only on top of a version that they know: the change says
// nothing about commands that were there before.
func (l *landing) allowLookedAt(ctx context.Context, p *share, files []look.File) error {
	if !slices.ContainsFunc(files, func(f look.File) bool { return f.Path == hookfile.Name }) {
		return nil
	}
	before, err := hookfile.Read(ctx, p.folder, p.base)
	if err != nil {
		return err
	}
	made, err := hookfile.Read(ctx, p.worktree, p.tip)
	if err != nil || made == nil || made.Fault != "" {
		return err
	}
	made = made.In(p.folder)
	book := l.r.hookFiles
	if before != nil && book.To(before) != hookfile.Allowed || book.To(made) != hookfile.Asks {
		return nil
	}
	l.note(fmt.Sprintf("Allowed the hooks of %s.", p.name()))
	return book.Allow(made)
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
