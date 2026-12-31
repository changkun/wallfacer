// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
)

var failProjectsNotRead = failure.New(failure.Fault, "projects_not_read",
	"The projects could not be loaded.")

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
	Projects []core.ProjectHere `json:"projects"`
}

// ListProjects answers with the projects of the workspace.
func (b *Board) ListProjects(w http.ResponseWriter, r *http.Request) {
	all, err := b.ProjectsHere()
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
	made, refused := b.AddProject(req.Name, req.Goal)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusCreated, made)
}

// ChangeProject changes the name or the goal of a project or what its agents do by themselves,
// closes it or opens it again.
func (b *Board) ChangeProject(w http.ResponseWriter, r *http.Request) {
	change, ok := decodeBody[project.Change](w, r)
	if !ok {
		return
	}
	changed, refused := b.ReviseProject(r.Context(), projectInURL(r.PathValue("project")), *change)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, changed)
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

// MoveToProject has tasks, chats, notes and specs belong to a project, all of them or none.
func (b *Board) MoveToProject(w http.ResponseWriter, r *http.Request) {
	work, ok := decodeBody[core.ProjectWork](w, r)
	if !ok {
		return
	}
	to := projectInURL(r.PathValue("project"))
	if refused := b.CheckProject(to); refused != nil {
		refuse(w, r, refused)
		return
	}
	if refused := b.CheckWork(r.Context(), work); refused != nil {
		refuse(w, r, refused)
		return
	}
	if err := b.MoveWork(r.Context(), work, to); err != nil {
		fail(w, r, core.FailProjectNotSaved, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
