// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/spec"
)

// What can be wrong with a project, or in the way of a change.
var (
	failProjectNotFound = failure.New(failure.NotFound, "project_not_found",
		"This project no longer exists. Reload the page.")
	failProjectLead = failure.New(failure.Forbidden, "project_not_led",
		"Only the lead of this project and the owner of the board can change it.")
	failProjectClosed = failure.New(failure.Conflict, "project_closed",
		"This project is closed. Reopen it, or choose another one.")
	failProjectName = failure.New(failure.Unprocessable, "project_name_invalid",
		"Enter a name of at most 80 characters.")
	failProjectGoal = failure.New(failure.Unprocessable, "project_goal_too_long",
		"The goal can have at most 2,000 characters.")
	failProjectTaken = failure.New(failure.Conflict, "project_name_taken",
		"A project with this name already exists.")
	failProjectFirst = failure.New(failure.Conflict, "project_is_first",
		"The first project cannot be closed. You can rename it.")
	failProjectHasWork = failure.New(failure.Conflict, "project_has_open_tasks",
		"This project has open tasks. Finish, cancel or move them first.")
	FailProjectNotSaved = failure.New(failure.Fault, "project_not_saved",
		"The project could not be saved.")
	failChatFollowsTask = failure.New(failure.Conflict, "chat_follows_task",
		"This chat belongs to a task. Move the task instead.")
)

// projectRefusal is why a project cannot be used, or become what was asked for.
func projectRefusal(err error) *Refusal {
	for reason, f := range map[error]failure.Failure{
		project.ErrNotFound: failProjectNotFound, project.ErrName: failProjectName, project.ErrGoal: failProjectGoal,
		project.ErrTaken: failProjectTaken, project.ErrFirst: failProjectFirst,
	} {
		if errors.Is(err, reason) {
			return &Refusal{Failure: f}
		}
	}
	return &Refusal{Failure: FailProjectNotSaved, Cause: err}
}

// ProjectHere is a project as it is in the workspace.
//
//ts:export ProjectHere
type ProjectHere struct {
	project.Project
	// AloneHeld is the sentence that says why the agents of its chats change nothing by
	// themselves, whatever Alone says. It is empty when nothing holds them.
	AloneHeld string `json:"alone_held,omitempty"`
}

// here returns a project as it is in the workspace.
func (b *Board) here(p project.Project) ProjectHere {
	shown := ProjectHere{Project: p}
	if !b.may(rules.Start) {
		shown.AloneHeld = b.rules.From(b.Folders()...).Organization + " does not allow automatic starts."
	}
	return shown
}

// ProjectsHere returns the projects of the workspace.
func (b *Board) ProjectsHere() ([]ProjectHere, error) {
	all, err := b.Store.Projects().List()
	shown := make([]ProjectHere, len(all))
	for i, p := range all {
		shown[i] = b.here(p)
	}
	return shown, err
}

// AddProject makes a project.
func (b *Board) AddProject(name, goal string) (ProjectHere, *Refusal) {
	made, err := b.Store.Projects().Create(name, goal)
	if err != nil {
		return ProjectHere{}, projectRefusal(err)
	}
	b.BoardsChanged()
	return b.here(made), nil
}

// ReviseProject changes a project, unless that is for its lead to do, a rule is against it, or
// it is to be closed with open work.
func (b *Board) ReviseProject(ctx context.Context, id string, change project.Change) (ProjectHere, *Refusal) {
	if d := b.Desk(); d != nil && change.IsForAll() && !d.MayChangeProject(id) {
		return ProjectHere{}, &Refusal{Failure: failProjectLead}
	}
	if optional.Value(change.Alone) && !b.may(rules.Start) {
		return ProjectHere{}, b.AgainstRule(failRuleAlone, rules.RuleAlone, false, b.Folders()...)
	}
	if optional.Value(change.Closed) {
		if open := b.openWorkOf(ctx, id); open > 0 {
			return ProjectHere{}, &Refusal{Failure: failProjectHasWork, Details: map[string]any{"open": open}}
		}
	}
	changed, err := b.Store.Projects().Change(id, change)
	if err != nil {
		return ProjectHere{}, projectRefusal(err)
	}
	b.BoardsChanged()
	return b.here(changed), nil
}

// openWorkOf counts the tasks of a project that somebody works on or will, also somebody else
// on the team, and the routines that make more of them.
func (b *Board) openWorkOf(ctx context.Context, id string) (open int) {
	here := map[string]bool{} // by the IDs on the board of the team
	for _, t := range b.Store.ListTasks(ctx, false) {
		over := t.Status.IsFinished()
		if t.IsRoutine() {
			over = !t.RoutineEnabled
		}
		if t.Project == id && !over {
			open++
		}
		if t.Shared != nil && !t.HasLeft() {
			here[t.Shared.ID] = true
		}
	}
	if team := b.Desk(); team != nil {
		for _, other := range team.Open(id) {
			if !here[other] {
				open++
			}
		}
	}
	return open
}

// CheckProject returns why nothing new can belong to a project, or nil.
func (b *Board) CheckProject(id string) *Refusal {
	p, err := b.Store.Projects().Find(id)
	switch {
	case err != nil:
		return projectRefusal(err)
	case !p.Closed.IsZero():
		return &Refusal{Failure: failProjectClosed}
	}
	return nil
}

// ProjectAfter returns the project of what comes from something in the project with this ID.
// Nobody looks at a closed one, so then it is the first.
func (b *Board) ProjectAfter(id string) string {
	if b.CheckProject(id) != nil {
		return project.First
	}
	return id
}

// projectOfChat returns the project of a chat. One about a task belongs to that of the task.
func (b *Board) projectOfChat(ctx context.Context, id string) string {
	if about, pinned := b.TaskOfChat(id); pinned {
		if task, exists := b.Store.FindTask(ctx, about); exists {
			return task.Project
		}
	}
	chat, err := b.Chats.Sessions().Meta(id)
	if err != nil {
		return project.First
	}
	return chat.Project
}

// ProjectWork names what belongs to a project.
type ProjectWork struct {
	Tasks []uuid.UUID `json:"tasks"`
	Chats []string    `json:"chats"`
	Notes []string    `json:"notes"`
	// Specs go with those below them.
	Specs []project.Spec `json:"specs"`
}

// CheckWork returns why something cannot go to another project, or nil.
func (b *Board) CheckWork(ctx context.Context, work *ProjectWork) *Refusal {
	for _, id := range work.Tasks {
		if _, ok := b.Store.FindTask(ctx, id); !ok {
			return &Refusal{Failure: FailTaskNotFound}
		}
	}
	for _, id := range work.Chats {
		if _, err := b.chatMeta(id); err != nil {
			return ChatRefusal(err)
		}
		if _, pinned := b.TaskOfChat(id); pinned {
			return &Refusal{Failure: failChatFollowsTask}
		}
	}
	for _, id := range work.Notes {
		if _, err := b.Notes().Read(id); err != nil {
			return &Refusal{Failure: FailNoteNotFound}
		}
	}
	for _, s := range work.Specs {
		if _, ok := b.findSpec(s.Folder, s.Path); !ok {
			return &Refusal{Failure: FailSpecNotFound}
		}
	}
	return nil
}

// chatMeta returns a chat that the person sees.
func (b *Board) chatMeta(id string) (agentsession.SessionMeta, error) {
	chats := b.Chats.Sessions()
	if chats == nil {
		return agentsession.SessionMeta{}, agentsession.ErrThreadNotFound
	}
	return chats.Meta(id)
}

// MoveWork gives work to a project.
func (b *Board) MoveWork(ctx context.Context, work *ProjectWork, to string) error {
	for _, id := range work.Tasks {
		if err := b.Store.MoveToProject(ctx, id, to); err != nil {
			return err
		}
	}
	for _, id := range work.Chats {
		if err := b.Chats.Sessions().MoveToProject(id, to); err != nil {
			return err
		}
	}
	for _, id := range work.Notes {
		if err := b.Notes().MoveToProject(id, to); err != nil {
			return err
		}
	}
	if len(work.Notes) > 0 {
		b.ToldOfNotes()
	}
	if len(work.Specs) == 0 {
		return nil
	}
	defer b.BoardsChanged()
	return b.Store.Projects().TakeSpecs(to, work.Specs)
}

// projectOfSpec returns the project of a spec.
func (b *Board) projectOfSpec(folder, path string) string {
	all, err := b.Store.Projects().List()
	if err != nil {
		logger.Core.Warn("a spec counts to the first project", "spec", path, "error", err)
	}
	id, _ := project.OfSpec(all, project.Spec{Folder: folder, Path: path})
	return id
}

// newSpecsTo returns what gives a project the specs that are written from now on. One below a
// spec that a project names goes along with that.
func (b *Board) newSpecsTo(id string) func() {
	if id == project.First {
		return func() {} // it has all that no other project names
	}
	places, projects := b.SpecPlaces(), b.Store.Projects()
	before := specsIn(places)
	return func() {
		all, err := projects.List()
		var added []project.Spec
		for s := range specsIn(places) {
			if _, named := project.OfSpec(all, s); !named && !before[s] {
				added = append(added, s)
			}
		}
		if err == nil && len(added) > 0 {
			slices.SortFunc(added, func(a, b project.Spec) int { return len(a.Path) - len(b.Path) }) // what is above others first
			err = projects.TakeSpecs(id, added)
		}
		if err != nil {
			logger.Core.Warn("new specs count to the first project", "specs", added, "error", err)
		}
	}
}

func specsIn(places []spec.Place) map[project.Spec]bool {
	all := map[project.Spec]bool{}
	for _, place := range places {
		tree, err := place.Tree()
		if err != nil {
			continue // the folder has no specs
		}
		for path := range tree.All {
			all[project.Spec{Folder: place.Folder, Path: path}] = true
		}
	}
	return all
}
