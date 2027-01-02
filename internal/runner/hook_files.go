// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// hooksFor returns what runs at a moment on the work of a task in a folder. The error is a
// [*hookfile.Held] while the person has to answer to the file of the repository.
func (r *Runner) hooksFor(ctx context.Context, h home, task *store.Task, folder string, at hooks.Moment) ([]hooks.Hook, error) {
	file, err := r.hookFileFor(ctx, h, task, folder, at)
	if err != nil {
		return nil, err
	}
	return r.hookFiles.At(r.choicesOf(h), folder, file, at)
}

// hookFileFor returns the version of the file that counts for the work of a task: at Made the
// one that the work begins on, at Done that of [Runner.hookFileToJudge], at Landing the one of the
// branch that it goes onto, and at Landed the one that is there with the work. It is never the one
// of the working copy, because an agent can write there. A folder that is in no repository has the
// one of the person. At Landing the error is a [*gitbranch.Gone] when the branch is gone.
func (r *Runner) hookFileFor(ctx context.Context, h home, task *store.Task, folder string, at hooks.Moment) (*hookfile.File, error) {
	commit, err := "", error(nil)
	switch {
	case at == hooks.Done:
		return r.hookFileToJudge(ctx, h, task, folder)
	case isPlain(workcopy.Copy{Folder: folder, Dir: task.WorktreePaths[folder]}):
	case at == hooks.Made:
		commit, err = computer.WorkBegins(ctx, task, folder)
	case at == hooks.Landed:
		for _, on := range landedLast(task) {
			if on.folder == folder {
				commit = on.commit
			}
		}
	default:
		commit, err = r.tipFor(ctx, h, task, folder)
	}
	if err != nil {
		return nil, err
	}
	return hookfile.Read(ctx, r.place, folder, commit)
}

// hookFileToJudge returns the version of the file that counts for work that is checked or reviewed
// and not merged: the one of Landing, or the one of Made when the branch is gone. The work can be
// finished and judged without its branch, and the merge says that it is gone.
func (r *Runner) hookFileToJudge(ctx context.Context, h home, task *store.Task, folder string) (*hookfile.File, error) {
	file, err := r.hookFileFor(ctx, h, task, folder, hooks.Landing)
	if _, gone := errors.AsType[*gitbranch.Gone](err); gone {
		return r.hookFileFor(ctx, h, task, folder, hooks.Made)
	}
	return file, err
}

// tipFor returns the commit that the work of a task in a folder would be put on if it landed
// now, as far as this computer knows.
func (r *Runner) tipFor(ctx context.Context, h home, task *store.Task, folder string) (string, error) {
	target, err := computer.Target(ctx, task, folder)
	if err != nil {
		return "", err
	}
	at, err := computer.TipsOf(ctx, folder, target)
	if err != nil {
		return "", err
	}
	if syncs, tip, err := r.toSync(ctx, task, folder, at.Here); err != nil || syncs != nil {
		return tip, err
	}
	tip, err := baseOf(ctx, folder, target, at, r.wayOf(ctx, h, task, folder))
	if _, stands := errors.AsType[*standstill](err); err != nil && !stands {
		return "", err
	}
	if tip = cmp.Or(tip, at.Here, at.Remote); tip == "" {
		return "", &gitbranch.Gone{Repo: folder, Branch: target}
	}
	return tip, nil
}

// HookFiles returns the versions of the file with hooks that work in a folder of a workspace
// meets now, each once: the one on which work lands, the one on which new work begins, and
// those for which tasks wait, or for which nothing has followed yet after a landing. With
// commits, theirs are there as well. There is none in a repository without the file.
func (r *Runner) HookFiles(ctx context.Context, key, folder string, commits ...string) ([]*hookfile.File, error) {
	h := r.homeAt(key)
	all, err := r.hookFilesNow(ctx, h, folder)
	if err != nil {
		return nil, err
	}
	for _, commit := range commits {
		file, err := hookfile.Read(ctx, r.place, folder, commit)
		if err != nil {
			return nil, err
		}
		all = append(all, file)
	}
	for _, task := range h.store.ListWork(ctx, store.TaskStatusWaiting, store.TaskStatusDone) {
		if held := task.HeldHooks; held != nil && held.Folder == folder {
			file, err := r.hookFileFor(ctx, h, &task, folder, held.Moment)
			if _, gone := errors.AsType[*gitbranch.Gone](err); gone {
				continue // no answer helps the task, and its merge says that the branch is gone
			}
			if err != nil {
				return nil, err
			}
			all = append(all, file)
		}
	}
	return distinctFiles(all), nil
}

// NewWorkHeld returns a file that the person of a workspace has to answer to before a new task
// can come to its end there, or nil.
func (r *Runner) NewWorkHeld(ctx context.Context, key string) (*hookfile.File, error) {
	h := r.homeAt(key)
	choices := r.choicesOf(h)
	for _, folder := range h.folders {
		files, err := r.hookFilesNow(ctx, h, folder)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(files, func(f *hookfile.File) bool { return r.hookFiles.Holds(choices, folder, f) }); i >= 0 {
			return files[i], nil
		}
	}
	return nil, nil
}

// hookFilesNow returns the version on which work lands in a folder, and the one on which new
// work begins.
func (r *Runner) hookFilesNow(ctx context.Context, h home, folder string) ([]*hookfile.File, error) {
	commits := []string{""}
	if isRepository(folder) {
		begins, err := gitref.Tip(ctx, folder, "HEAD")
		if err != nil {
			return nil, err
		}
		target, err := gitbranch.CheckedOut(ctx, folder)
		if err != nil {
			return nil, err
		}
		commits = []string{begins}
		if tip, err := r.tipFor(ctx, h, &store.Task{Targets: map[string]string{folder: target}}, folder); err == nil && tip != begins {
			commits = []string{tip, begins} // without a branch there is only the commit
		}
	}
	var all []*hookfile.File
	for _, commit := range commits {
		file, err := hookfile.Read(ctx, r.place, folder, commit)
		if err != nil {
			return nil, err
		}
		all = append(all, file)
	}
	return distinctFiles(all), nil
}

// distinctFiles returns each version once, and none for a file that is not there.
func distinctFiles(all []*hookfile.File) (files []*hookfile.File) {
	for _, file := range all {
		if file != nil && !slices.ContainsFunc(files, func(f *hookfile.File) bool { return f.Sum == file.Sum }) {
			files = append(files, file)
		}
	}
	return files
}

// HooksHold reports whether a task that waits for the answer of its person to the hooks of a
// repository still has to.
func (r *Runner) HooksHold(ctx context.Context, task *store.Task) (bool, error) {
	if task.HeldHooks == nil {
		return false, nil
	}
	_, err := r.hooksFor(ctx, r.homeOf(task.ID), task, task.HeldHooks.Folder, task.HeldHooks.Moment)
	if _, held := errors.AsType[*hookfile.Held](err); held {
		return true, nil
	}
	return false, err
}
