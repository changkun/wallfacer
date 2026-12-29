// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/teamboard"
)

// SharedWork is what an instance shows of one workspace to the organization that it
// belongs to. Each replaces the one before.
type SharedWork struct {
	Type      string `json:"type"`      // always FrameWork
	Workspace string `json:"workspace"` // its ID, the same for as long as it exists
	Name      string `json:"name"`
	Shown     bool   `json:"shown"` // false takes it off the board
	// Repositories are those of all its folders, in the form of NormalizeRemoteURL. Others see
	// the workspace when they can read every one of them, so there are none when one of
	// them cannot be named.
	Repositories []string     `json:"repositories"`
	Tasks        []SharedTask `json:"tasks"`
}

// SharedTask is all that others see of a task. The prompt, the results, the folders and
// the reasons of failures stay where the task is.
//
//ts:export
type SharedTask struct {
	ID     string           `json:"id"`
	Title  string           `json:"title"` // empty for one without
	Status teamboard.Status `json:"status"`
	// NeedsPerson is set when it goes no further without the person whose task it is.
	NeedsPerson bool      `json:"needs_person"`
	Since       time.Time `json:"since"` // when the work began, or came to rest
	Pulls       []string  `json:"pulls"` // the addresses of its pull requests
	// Remarks are the latest things that people said about it, the first sent first.
	Remarks []SharedRemark `json:"remarks"`
}

// SharedRemark is what a member said about a task to the person whose task it is, or
// this person to them.
//
//ts:export
type SharedRemark struct {
	Person string    `json:"person,omitempty"` // the ID of the member; empty for the person whose task it is
	Name   string    `json:"name,omitempty"`   // of the member, as it was then
	Text   string    `json:"text"`
	Sent   time.Time `json:"sent"`
}

// TaskRemark brings what a member says about a task to the instance that shows it. The
// server says who it is.
type TaskRemark struct {
	Type      string `json:"type"` // always FrameRemark
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Task      string `json:"task"`
	Person    string `json:"person,omitempty"` // empty when it is the person whose task it is
	Name      string `json:"name,omitempty"`
	Text      string `json:"text"`
}

// RemarkTaken says what became of a TaskRemark.
type RemarkTaken struct {
	Type  string `json:"type"` // always FrameRemarkTaken
	ID    string `json:"id"`   // of the remark
	Taken bool   `json:"taken"`
}

// What a workspace shows at most.
const (
	MostSharedTasks = 300
	longestTitle    = 200 // letters
	mostPulls       = 20
	mostRepos       = 100
	mostRemarks     = 20
	allRemarks      = 200 << 10 // bytes of all remarks of a workspace

	LongestRemark = 2000 // letters
)

var sharedStatuses = []teamboard.Status{
	teamboard.Backlog, teamboard.InProgress, teamboard.Waiting, teamboard.Committing, teamboard.Failed, teamboard.Done,
}

// Cleaned returns w with what others can be shown. An instance is somebody's own
// program, so what it sends is checked before others see it: an address could be a
// script.
func (w SharedWork) Cleaned() SharedWork {
	w.Name = cutTitle(w.Name)
	if len(w.Repositories) > mostRepos || slices.Contains(w.Repositories, "") {
		w.Repositories = nil // without some of them, too many people would see it
	}
	tasks, room := make([]SharedTask, 0, min(len(w.Tasks), MostSharedTasks)), allRemarks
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
		t.Remarks, room = latestRemarks(t.Remarks, room)
		tasks = append(tasks, t)
	}
	w.Tasks = tasks
	return w
}

// latestRemarks returns the latest remarks for which there is room, and how much is left.
func latestRemarks(all []SharedRemark, room int) ([]SharedRemark, int) {
	latest := []SharedRemark{}
	for _, r := range slices.Backward(all) {
		r.Name, r.Text = cutTitle(r.Name), CutRemark(r.Text)
		if r.Text == "" {
			continue
		}
		if room -= len(r.Text); room < 0 || len(latest) == mostRemarks {
			break
		}
		latest = append(latest, r)
	}
	slices.Reverse(latest)
	return latest, max(0, room)
}

// CutRemark returns the text of a remark as it is kept and shown.
func CutRemark(s string) string { return cut(s, LongestRemark) }

func cutTitle(s string) string { return cut(s, longestTitle) }

// cut returns a text of so many letters at most.
func cut(s string, most int) string {
	letters := []rune(strings.TrimSpace(s))
	if len(letters) <= most {
		return string(letters)
	}
	return string(letters[:most-1]) + "…"
}
