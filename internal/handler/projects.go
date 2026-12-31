// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
)

// What can be wrong with a project, or in the way of a change.
var (
	failProjectNotFound = newFailure(http.StatusNotFound, "project_not_found",
		"This project no longer exists. Reload the page.")
	failProjectLead = newFailure(http.StatusForbidden, "project_not_led",
		"Only the lead of this project and the owner of the board can change it.")
	failProjectClosed = newFailure(http.StatusConflict, "project_closed",
		"This project is closed. Reopen it, or choose another one.")
	failProjectName = newFailure(http.StatusUnprocessableEntity, "project_name_invalid",
		"Enter a name of at most 80 characters.")
	failProjectGoal = newFailure(http.StatusUnprocessableEntity, "project_goal_too_long",
		"The goal can have at most 2,000 characters.")
	failProjectTaken = newFailure(http.StatusConflict, "project_name_taken",
		"A project with this name already exists.")
	failProjectFirst = newFailure(http.StatusConflict, "project_is_first",
		"The first project cannot be closed. You can rename it.")
	failProjectHasWork = newFailure(http.StatusConflict, "project_has_open_tasks",
		"This project has open tasks. Finish, cancel or move them first.")
	failProjectNotSaved = newFailure(http.StatusInternalServerError, "project_not_saved",
		"The project could not be saved.")
	failProjectsNotRead = newFailure(http.StatusInternalServerError, "projects_not_read",
		"The projects could not be loaded.")
	failChatFollowsTask = newFailure(http.StatusConflict, "chat_follows_task",
		"This chat belongs to a task. Move the task instead.")
)

// projectRefusal is why a project cannot be used, or become what was asked for.
func projectRefusal(err error) *refusal {
	for reason, f := range map[error]failure{
		project.ErrNotFound: failProjectNotFound, project.ErrName: failProjectName, project.ErrGoal: failProjectGoal,
		project.ErrTaken: failProjectTaken, project.ErrFirst: failProjectFirst,
	} {
		if errors.Is(err, reason) {
			return &refusal{failure: f}
		}
	}
	return &refusal{failure: failProjectNotSaved, cause: err}
}

// firstInURL stands for the first project of a workspace in an address, where its ID, which is
// empty, cannot be.
const firstInURL = "first"

func projectInURL(id string) string {
	if id != firstInURL {
		return id
	}
	return project.First
}

// projectList has the projects of a workspace: the first one, then the others by name, and
// those that are closed at the end.
//
//ts:export ProjectList
type projectList struct {
	Projects []projectHere `json:"projects"`
}

// projectHere is a project as it is in the workspace.
//
//ts:export ProjectHere
type projectHere struct {
	project.Project
	// AloneHeld is the sentence that says why the agents of its chats change nothing by
	// themselves, whatever Alone says. It is empty when nothing holds them.
	AloneHeld string `json:"alone_held,omitempty"`
}

// here returns a project as it is in the workspace.
func (b *Board) here(p project.Project) projectHere {
	shown := projectHere{Project: p}
	if !b.may(rules.Start) {
		shown.AloneHeld = b.rules.From(b.Folders()...).Organization + " does not allow automatic starts."
	}
	return shown
}

// projectsHere returns the projects of the workspace.
func (b *Board) projectsHere() ([]projectHere, error) {
	all, err := b.store.Projects().List()
	shown := make([]projectHere, len(all))
	for i, p := range all {
		shown[i] = b.here(p)
	}
	return shown, err
}

// ListProjects answers with the projects of the workspace.
func (b *Board) ListProjects(w http.ResponseWriter, r *http.Request) {
	all, err := b.projectsHere()
	if err != nil {
		fail(w, r, failProjectsNotRead, err)
		return
	}
	reply.JSON(w, http.StatusOK, projectList{all})
}

// CreateProject makes a project.
func (b *Board) CreateProject(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Name string `json:"name"`
		Goal string `json:"goal"`
	}](w, r)
	if !ok {
		return
	}
	made, refused := b.addProject(req.Name, req.Goal)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusCreated, made)
}

// addProject makes a project.
func (b *Board) addProject(name, goal string) (projectHere, *refusal) {
	made, err := b.store.Projects().Create(name, goal)
	if err != nil {
		return projectHere{}, projectRefusal(err)
	}
	b.boardsChanged()
	return b.here(made), nil
}

// ChangeProject changes the name or the goal of a project or what its agents do by themselves,
// closes it or opens it again.
func (b *Board) ChangeProject(w http.ResponseWriter, r *http.Request) {
	change, ok := decodeBody[project.Change](w, r)
	if !ok {
		return
	}
	changed, refused := b.reviseProject(r.Context(), projectInURL(r.PathValue("project")), *change)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, changed)
}

// reviseProject changes a project, unless that is for its lead to do, a rule is against it, or
// it is to be closed with open work.
func (b *Board) reviseProject(ctx context.Context, id string, change project.Change) (projectHere, *refusal) {
	if d := b.Desk(); d != nil && change.IsForAll() && !d.MayChangeProject(id) {
		return projectHere{}, &refusal{failure: failProjectLead}
	}
	if optional.Value(change.Alone) && !b.may(rules.Start) {
		return projectHere{}, b.against(failRuleAlone, rules.RuleAlone, false, b.Folders()...)
	}
	if optional.Value(change.Closed) {
		if open := b.openWorkOf(ctx, id); open > 0 {
			return projectHere{}, &refusal{failure: failProjectHasWork, details: map[string]any{"open": open}}
		}
	}
	changed, err := b.store.Projects().Change(id, change)
	if err != nil {
		return projectHere{}, projectRefusal(err)
	}
	b.boardsChanged()
	return b.here(changed), nil
}

// HandOnProject makes another member of the team the lead of a project.
func (b *Board) HandOnProject(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[teamboard.NewLead](w, r)
	if !ok {
		return
	}
	if d, ok := b.teamDesk(w, r); ok {
		b.tellTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) error {
			return at.HandOn(ctx, d.Board(), r.PathValue("project"), *req)
		})
	}
}

// openWorkOf counts the tasks of a project that somebody works on or will, also somebody else
// on the team, and the routines that make more of them.
func (b *Board) openWorkOf(ctx context.Context, id string) (open int) {
	here := map[string]bool{} // by the IDs on the board of the team
	for _, t := range b.store.ListTasks(ctx, false) {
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

// checkProject returns why nothing new can belong to a project, or nil.
func (b *Board) checkProject(id string) *refusal {
	p, err := b.store.Projects().Find(id)
	switch {
	case err != nil:
		return projectRefusal(err)
	case !p.Closed.IsZero():
		return &refusal{failure: failProjectClosed}
	}
	return nil
}

// projectAfter returns the project of what comes from something in the project with this ID.
// Nobody looks at a closed one, so then it is the first.
func (b *Board) projectAfter(id string) string {
	if b.checkProject(id) != nil {
		return project.First
	}
	return id
}

// projectOfChat returns the project of a chat. One about a task belongs to that of the task.
func (b *Board) projectOfChat(ctx context.Context, id string) string {
	if about, pinned := b.taskOfChat(id); pinned {
		if task, exists := b.store.FindTask(ctx, about); exists {
			return task.Project
		}
	}
	chat, err := b.agentSession.Sessions().Meta(id)
	if err != nil {
		return project.First
	}
	return chat.Project
}

// projectWork names what belongs to a project.
type projectWork struct {
	Tasks []uuid.UUID `json:"tasks"`
	Chats []string    `json:"chats"`
	Notes []string    `json:"notes"`
	// Specs go with those below them.
	Specs []project.Spec `json:"specs"`
}

// MoveToProject has tasks, chats, notes and specs belong to a project, all of them or none.
func (b *Board) MoveToProject(w http.ResponseWriter, r *http.Request) {
	work, ok := decodeBody[projectWork](w, r)
	if !ok {
		return
	}
	to := projectInURL(r.PathValue("project"))
	if refused := b.checkProject(to); refused != nil {
		refused.answer(w, r)
		return
	}
	if refused := b.checkWork(r.Context(), work); refused != nil {
		refused.answer(w, r)
		return
	}
	if err := b.moveWork(r.Context(), work, to); err != nil {
		fail(w, r, failProjectNotSaved, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkWork returns why something cannot go to another project, or nil.
func (b *Board) checkWork(ctx context.Context, work *projectWork) *refusal {
	for _, id := range work.Tasks {
		if _, ok := b.store.FindTask(ctx, id); !ok {
			return &refusal{failure: failTaskNotFound}
		}
	}
	for _, id := range work.Chats {
		if _, err := b.chatMeta(id); err != nil {
			return chatRefusal(err)
		}
		if _, pinned := b.taskOfChat(id); pinned {
			return &refusal{failure: failChatFollowsTask}
		}
	}
	for _, id := range work.Notes {
		if _, err := b.Notes().Read(id); err != nil {
			return &refusal{failure: failNoteNotFound}
		}
	}
	for _, s := range work.Specs {
		if _, ok := b.findSpec(s.Folder, s.Path); !ok {
			return &refusal{failure: failSpecNotFound}
		}
	}
	return nil
}

// chatMeta returns a chat that the person sees.
func (b *Board) chatMeta(id string) (agentsession.SessionMeta, error) {
	chats := b.agentSession.Sessions()
	if chats == nil {
		return agentsession.SessionMeta{}, agentsession.ErrThreadNotFound
	}
	return chats.Meta(id)
}

// moveWork gives work to a project.
func (b *Board) moveWork(ctx context.Context, work *projectWork, to string) error {
	for _, id := range work.Tasks {
		if err := b.store.MoveToProject(ctx, id, to); err != nil {
			return err
		}
	}
	for _, id := range work.Chats {
		if err := b.agentSession.Sessions().MoveToProject(id, to); err != nil {
			return err
		}
	}
	for _, id := range work.Notes {
		if err := b.Notes().MoveToProject(id, to); err != nil {
			return err
		}
	}
	if len(work.Notes) > 0 {
		b.toldOfNotes()
	}
	if len(work.Specs) == 0 {
		return nil
	}
	defer b.boardsChanged()
	return b.store.Projects().TakeSpecs(to, work.Specs)
}

// projectOfSpec returns the project of a spec.
func (b *Board) projectOfSpec(folder, path string) string {
	all, err := b.store.Projects().List()
	if err != nil {
		logger.Handler.Warn("a spec counts to the first project", "spec", path, "error", err)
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
	places, projects := b.specPlaces(), b.store.Projects()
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
			logger.Handler.Warn("new specs count to the first project", "specs", added, "error", err)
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
