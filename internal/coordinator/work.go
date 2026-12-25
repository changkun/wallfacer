// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"slices"
	"strings"
	"time"
)

// SharedWork is what an instance shows of one workspace to the organization that it
// belongs to. Each replaces the one before.
type SharedWork struct {
	Type      string       `json:"type"`      // always FrameWork
	Workspace string       `json:"workspace"` // its ID, the same for as long as it exists
	Name      string       `json:"name"`
	Shown     bool         `json:"shown"` // false takes it off the board
	Tasks     []SharedTask `json:"tasks"`
}

// SharedTask is all that others see of a task. The prompt, the results, the folders and
// the reasons of failures stay where the task is.
//
//ts:export
type SharedTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`  // empty for one without
	Status string `json:"status"` // as store.TaskStatus has it
	// NeedsPerson is set when it goes no further without the person whose task it is.
	NeedsPerson bool      `json:"needs_person"`
	Since       time.Time `json:"since"` // when the work began, or came to rest
	Pulls       []string  `json:"pulls"` // the addresses of its pull requests
}

// What a workspace shows at most.
const (
	MostSharedTasks = 300
	longestTitle    = 200 // letters
	mostPulls       = 20
)

var sharedStatuses = []string{"backlog", "in_progress", "waiting", "committing", "failed", "done"}

// Cleaned returns w with what others can be shown. An instance is somebody's own
// program, so what it sends is checked before others see it: an address could be a
// script.
func (w SharedWork) Cleaned() SharedWork {
	w.Name = cutTitle(w.Name)
	tasks := make([]SharedTask, 0, min(len(w.Tasks), MostSharedTasks))
	for _, t := range w.Tasks {
		if len(tasks) == MostSharedTasks {
			break
		}
		if t.ID == "" || !slices.Contains(sharedStatuses, t.Status) {
			continue
		}
		t.Title = cutTitle(t.Title)
		t.Pulls = slices.DeleteFunc(slices.Clone(t.Pulls), func(address string) bool { return !strings.HasPrefix(address, "https://") })
		t.Pulls = append([]string{}, t.Pulls[:min(len(t.Pulls), mostPulls)]...)
		tasks = append(tasks, t)
	}
	w.Tasks = tasks
	return w
}

func cutTitle(s string) string {
	letters := []rune(strings.TrimSpace(s))
	if len(letters) <= longestTitle {
		return string(letters)
	}
	return string(letters[:longestTitle-1]) + "…"
}
