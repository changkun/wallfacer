// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// MoreChanges returns a part of what came with a release of a repository, or of what is not
// released.
func (b *Board) MoreChanges(ctx context.Context, folder string, q shipping.Question) (shipping.MoreChanges, error) {
	return shipping.Changes(ctx, b.place, folder, q, WorkOfTasks(b.Store.ListTasks(ctx, true)))
}

// OlderReleases returns the releases of a repository that came before the one of a tag.
func (b *Board) OlderReleases(ctx context.Context, folder, tag string) (shipping.MoreReleases, error) {
	return shipping.OlderReleases(ctx, b.place, folder, tag, WorkOfTasks(b.Store.ListTasks(ctx, true)))
}

// ShippedChange is one change with all that the page about it shows.
//
//ts:export ShippedChange
type ShippedChange struct {
	record.Whole
	// Tasks are those that the record names, and the one that made the commit where nothing
	// is recorded.
	Tasks []shipping.TaskName `json:"tasks"`
}

// LookIntoChange returns the change that ended with a commit of a repository.
func (b *Board) LookIntoChange(ctx context.Context, folder, commit string) (ShippedChange, error) {
	whole, err := record.Of(ctx, b.place, folder, commit)
	if err != nil {
		return ShippedChange{}, err
	}
	tasks := b.tasksOf(ctx, folder, whole.Change)
	var made *shipping.TaskName
	if len(tasks) == 1 && len(whole.Entries) < 2 {
		made = &tasks[0]
	}
	whole.Title = shipping.ChangeTitle(whole.Change, made)
	return ShippedChange{Whole: whole, Tasks: tasks}, nil
}

// tasksOf returns the tasks that made a change of a folder, as far as they are here.
func (b *Board) tasksOf(ctx context.Context, folder string, change record.Change) []shipping.TaskName {
	tasks := []shipping.TaskName{}
	for _, t := range b.Store.ListTasks(ctx, true) {
		named := slices.ContainsFunc(change.Entries, func(e record.Entry) bool { return strings.HasPrefix(t.ID.String(), e.Task) })
		if named || t.CommitHashes[folder] == change.Commit {
			tasks = append(tasks, shipping.TaskName{ID: t.ID, Title: t.Label()})
		}
	}
	return tasks
}

// ProposalsOfRepositories returns how the repositories of a workspace say that they ship, where
// that differs from what is chosen for them.
func (b *Board) ProposalsOfRepositories(ctx context.Context, ws workspace.Workspace) []shipping.Proposal {
	var proposals []shipping.Proposal
	for _, source := range b.Repositories(ctx, ws) {
		if p, differs := source.Propose(ctx, b.place, ws.ShippingFor(source.Folder)); differs {
			proposals = append(proposals, p)
		}
	}
	return proposals
}

// WaysOf returns how far the work of a task has come, in each repository in which somebody has
// accepted it.
func (b *Board) WaysOf(ctx context.Context, task *store.Task) []shipping.Way {
	parts := map[string][]shipping.Work{} // by folder, the newest first
	for _, work := range WorkOfTasks([]store.Task{*task}) {
		parts[work.Folder] = append(parts[work.Folder], work)
	}
	maps.DeleteFunc(parts, func(folder string, _ []shipping.Work) bool { return folder == "" || !b.HasCommit(folder) })
	names := slices.Sorted(maps.Keys(parts))
	shown, ws := RepositoryNames(names), b.Record()

	ways := []shipping.Way{}
	for i, folder := range names {
		chosen := ws.ShippingFor(folder)
		chosen.Land = b.LandingOf(ctx, task, folder)
		source := b.ShippingOf(ctx, folder, chosen)
		source.Name = shown[i]
		b.FollowPulls(ctx, []shipping.Source{source}, []store.Task{*task})
		for _, work := range parts[folder] {
			if way, accepted := source.Way(ctx, b.place, work, chosen); accepted {
				ways = append(ways, way)
				break
			}
		}
	}
	return ways
}

// TouchedFiles returns the files of the workspace that a task changed last, the newest first.
func (b *Board) TouchedFiles(ctx context.Context) ([]shipping.TouchedFile, error) {
	work := WorkOfTasks(b.Store.ListTasks(ctx, true))
	files := []shipping.TouchedFile{}
	for _, folder := range b.Folders() {
		if !b.HasCommit(folder) {
			continue
		}
		touched, err := shipping.Touched(ctx, b.place, folder, work)
		if err != nil {
			return nil, err
		}
		files = append(files, touched...)
	}
	slices.SortStableFunc(files, func(a, b shipping.TouchedFile) int { return b.At.Compare(a.At) })
	return files, nil
}
