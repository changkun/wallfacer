// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"context"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// copies is the folder that has the working copies of all tasks.
func (m *migration) copies() string { return filepath.Join(m.Config, "worktrees") }

// haveMoved reports whether the working copies are not in the folder that the tasks name, or
// that is "" for tasks that do not say it. It is so after the folder of Neutron got another name,
// after somebody has moved it, and for a restored backup. While the other folder is still there,
// the tasks belong to that one.
func (m *migration) haveMoved(copies string) bool {
	return copies != m.copies() && product.IsGone(copies)
}

// moveCopies has all tasks name their working copies by where they are now, if they have moved.
// It returns the folder that the tasks name then.
func (m *migration) moveCopies(tasks []string, copies string) (string, error) {
	if !m.haveMoved(copies) {
		return copies, nil
	}
	m.leaveNote(copies)
	return m.copies(), each(tasks, m.moveCopiesOf)
}

// leaveNote leaves the note in the place of the folder that has another name now, where the start
// that gave it that name was cut off before. The tasks then still name the working copies as they
// were; those of a version that knew only the first name do not say where they were.
func (m *migration) leaveNote(copies string) {
	f, err := product.UsualFolders()
	if err != nil || m.Config != f.Now || copies != "" && product.Moved(copies) != m.copies() {
		return
	}
	if err := f.LeaveNote(); err != nil {
		logger.Main.Warn("an earlier version would begin with an empty board", "error", err)
	}
}

// moveCopiesOf does it for one task, and has git find the copies where they are.
func (m *migration) moveCopiesOf(dir string) error {
	id := filepath.Base(dir)
	return m.data.replaceRecord(filepath.Join(dir, taskFile), func(raw []byte) (*record, error) {
		var was struct {
			Worktrees folders `json:"worktree_paths"`
			Review    string  `json:"review_session_dir"`
		}
		r, err := parse(raw, &was)
		if err != nil {
			return nil, err
		}
		now, moved := folders{}, false
		for folder, copied := range was.Worktrees {
			if now[folder] = m.whereIs(copied, id); now[folder] == copied {
				continue
			}
			moved = true
			relink(folder, copied, now[folder])
		}
		if moved {
			r.set("worktree_paths", now)
		}
		if review := m.whereIs(was.Review, id); review != was.Review {
			r.set("review_session_dir", review)
		}
		return r, nil
	})
}

// whereIs returns where a file of a task is that was among the working copies.
func (m *migration) whereIs(path, task string) string {
	around := string(filepath.Separator) + task + string(filepath.Separator)
	copies, in, found := strings.Cut(path, around)
	if !found || copies == m.copies() || !product.IsGone(copies) {
		return path
	}
	return m.copies() + around + in
}

// relink is no reason not to start when it fails: the repository can be on a disk that is not
// there. The task says what is wrong when somebody goes on with it.
func relink(folder, was, now string) {
	if foldercopy.Is(now) { // git knows it by nothing but its own folder
		return
	}
	if err := (workcopy.Copy{Folder: folder, Dir: now}).MovedFrom(context.Background(), was); err != nil {
		logger.Main.Warn("git does not find a working copy in its new place", "copy", now, "error", err)
	}
}
