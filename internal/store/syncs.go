// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import "strings"

// Syncs is what a task brings together: the commits that only this computer has of a branch, and
// those that only its remote has. The work of the task is the first ones, which go on top of the
// others when it lands. It is a task because git cannot do that alone.
//
//ts:export
type Syncs struct {
	Folder string `json:"folder"`
	Branch string `json:"branch"` // the one here
	// Commit is the last commit of the branch here whose changes the work has. When the work
	// lands, the branch goes from there to the work, and keeps what came after it.
	Commit string `json:"commit"`
	// Onto is the ref of the remote that the work is on, such as refs/remotes/origin/main.
	Onto string `json:"onto"`
	// Push is set when the work goes to the remote. Otherwise only the branch here gets it.
	Push bool `json:"push,omitzero"`
}

// Remote returns the branch that the work is on as git shows it, such as origin/main.
func (s *Syncs) Remote() string { return strings.TrimPrefix(s.Onto, "refs/remotes/") }

// SyncOf returns the task that syncs the branch of a folder and is not over, or nil.
func SyncOf(tasks []Task, folder string) *Task {
	for i := range tasks {
		if t := &tasks[i]; t.Syncs != nil && !t.Status.IsFinished() && t.Syncs.Folder == folder {
			return t
		}
	}
	return nil
}
