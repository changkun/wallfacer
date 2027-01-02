// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// TaskPullRequest answers for the branch of a task in one repository.
//
//ts:export TaskPullRequest
type TaskPullRequest struct {
	Repository string `json:"repository"` // "owner/name"
	Branch     string `json:"branch"`
	// PullRequest is the open pull request, if there is one.
	PullRequest *TaskPull `json:"pull_request"`
	// Unknown is whether GitHub did not answer for this repository, while it did for another.
	Unknown bool `json:"unknown"`
}

// TaskPull is an open pull request as a task shows it.
//
//ts:export TaskPull
type TaskPull struct {
	Number int              `json:"number"`
	Title  string           `json:"title"`
	State  github.PullState `json:"state"`
	Author string           `json:"author"`
	Draft  bool             `json:"draft"`
	URL    string           `json:"html_url"`
}

func newTaskPull(p github.Pull) TaskPull {
	return TaskPull{Number: p.Number, Title: p.Title, State: p.State, Author: p.Author, Draft: p.Draft, URL: p.URL}
}

// FoldersOnGitHub returns the folders of a task, by path, whose branch can have a pull request.
func (a *App) FoldersOnGitHub(task *store.Task) []string {
	if task.BranchName == "" || a.github == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(task.WorktreePaths)), func(folder string) bool {
		_, ok := a.repoOnGitHub(folder)
		return !ok
	})
}

// repoOnGitHub returns the repository that a folder comes from.
func (a *App) repoOnGitHub(folder string) (github.Repo, bool) {
	return shipping.GitHub{Connection: a.github, Code: a.place}.RepoOf(folder)
}

// ChangedOnGitHub returns those of FoldersOnGitHub that the task has changed, or has a pull
// request in.
func (b *Board) ChangedOnGitHub(ctx context.Context, task *store.Task) ([]string, error) {
	folders := b.FoldersOnGitHub(task)
	if len(folders) == 0 {
		return nil, nil
	}
	task, patches, err := b.readPatches(ctx, task)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(folders, func(folder string) bool {
		_, pull := task.Pulls[folder]
		return !pull && !slices.ContainsFunc(patches, func(p place.Patch) bool { return p.Folder == folder })
	}), nil
}

// PullOf asks GitHub for the open pull request of a task's branch in one of its folders.
func (b *Board) PullOf(ctx context.Context, task *store.Task, folder string) (TaskPullRequest, error) {
	repo, _ := b.repoOnGitHub(folder)
	of := TaskPullRequest{Repository: repo.String(), Branch: cmp.Or(task.Pulls[folder].Branch, task.BranchName)}
	pull, err := b.github.PullOf(ctx, repo, of.Branch)
	of.Unknown = err != nil
	if pull != nil {
		of.PullRequest = new(newTaskPull(*pull))
	}
	return of, err
}
