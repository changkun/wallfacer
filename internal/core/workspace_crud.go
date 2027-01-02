// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Workspace is a workspace as the console sees it.
//
//ts:export Workspace
type Workspace struct {
	ID            string   `json:"id"`
	Org           string   `json:"org"` // what its address names as the organization
	Name          string   `json:"name"`
	Folders       []string `json:"folders"`
	MaxParallel   *int     `json:"max_parallel,omitzero"`
	MaxChecks     *int     `json:"max_checks,omitzero"`
	MaxTurnsAlone *int     `json:"max_turns_alone,omitzero"`
	// TurnsAlone is the limit that counts: the default when the workspace has none
	// of its own, and 0 for no limit.
	TurnsAlone int `json:"turns_alone"`
	// Workflow is the slug of the one that a new task runs when nothing else is said for it.
	Workflow string `json:"workflow"`
	// Shipping is how the work of all repositories gets to its users. ShippingOf
	// has the choices of those that differ, by folder.
	Shipping   shipchoice.Shipping            `json:"shipping"`
	ShippingOf map[string]shipchoice.Shipping `json:"shipping_of"`
	// Hooks are what runs at the moments of a task in all repositories. HooksOf has the lists
	// of those that differ, by folder: one that is there counts in place of the one of the
	// workspace, also when it is empty.
	Hooks   hooks.Hooks            `json:"hooks"`
	HooksOf map[string]hooks.Hooks `json:"hooks_of"`
	// Specs is where repositories keep their specs that have none yet, and SpecsOf has the
	// choices for single ones, by folder. SpecsAt says of all where they are.
	Specs   specplace.Choice            `json:"specs"`
	SpecsOf map[string]specplace.Choice `json:"specs_of"`
	SpecsAt map[string]SpecsPlace       `json:"specs_at"`
	// Recorded is whether each commit says who accepted the work.
	Recorded bool `json:"recorded"`
	// LookAt names the files whose changes a person looks at before work lands.
	LookAt look.Paths `json:"look_at"`
	// LinearTeams are the keys of the teams in Linear whose issues are offered, and empty for
	// all.
	LinearTeams []string `json:"linear_teams"`
	// Programs are those that a preview starts.
	Programs []preview.Program `json:"programs"`
	// NotesHidden is whether the agents are not told of the notes.
	NotesHidden bool `json:"notes_hidden"`
	// Organization is the ID of the one that it belongs to, as in the list of those that this
	// computer has joined, and empty for one that is the person's alone.
	Organization string `json:"organization"`
	// Shown is whether the members of the organization see the tasks.
	Shown bool `json:"shown"`
	// TeamBoard is the ID of the board of a team that it shows, or empty.
	TeamBoard string `json:"team_board"`
}

// ShownWorkspace returns a workspace as the console sees it.
func (a *App) ShownWorkspace(ws workspace.Workspace) Workspace {
	of := make(map[string]shipchoice.Shipping, len(ws.ShippingOf))
	for folder := range ws.ShippingOf {
		of[folder] = ws.ShippingFor(folder)
	}
	board, organization, joined := "", "", a.TeamByID(ws.Organization) != nil
	if ws.TeamBoard != nil {
		board = ws.TeamBoard.ID
	}
	if joined || strings.HasPrefix(ws.Organization, workspace.AtLatere) {
		organization = ws.Organization
	}
	usual := flow.Usual
	if a.HasWorkflow(ws.Workflow) {
		usual = ws.Workflow
	}
	return Workspace{
		ID:            ws.ID,
		Org:           localOrg,
		Name:          ws.Name,
		Folders:       append([]string{}, ws.Folders...), // [] and not null for one without folders
		MaxParallel:   ws.MaxParallel,
		MaxChecks:     ws.MaxChecks,
		MaxTurnsAlone: ws.MaxTurnsAlone,
		TurnsAlone:    ws.TurnsAlone(),
		Workflow:      usual,
		Shipping:      ws.ShippingFor(""), // no folder has this name, so it has no choice of its own
		ShippingOf:    of,
		Hooks:         ws.Hooks,
		HooksOf:       ws.HooksOf,
		Specs:         ws.Specs,
		SpecsOf:       ws.SpecsOf,
		SpecsAt:       a.specsOf(ws),
		Programs:      append([]preview.Program{}, ws.Programs...), // [] and not null
		Recorded:      ws.Recorded,
		LookAt:        append(look.Paths{}, ws.LookAt...),
		LinearTeams:   append([]string{}, ws.LinearTeams...),
		NotesHidden:   ws.NotesHidden,
		Organization:  organization,
		Shown:         ws.Shown && joined,
		TeamBoard:     board,
	}
}

// FindWorkspace returns the workspace with this id, and false when there is none.
func (a *App) FindWorkspace(ctx context.Context, id string) (workspace.Workspace, bool) {
	ws, found, err := a.Workspaces.WorkspaceByID(id)
	if err != nil {
		logger.Core.ErrorContext(ctx, "the workspaces cannot be read", "error", err)
	}
	return ws, found
}

// StartedIn is the repository in which the person started the server.
//
//ts:export StartedIn
type StartedIn struct {
	Folder string `json:"folder"`
	Branch string `json:"branch,omitempty"` // the one that is checked out
	Code   bool   `json:"code"`             // whether there is code, so that an agent has something to look through
}

// ProposedRepository is the repository in which the person started the server, or nil when these workspaces
// have it or there is none.
func (a *App) ProposedRepository(ctx context.Context, known []workspace.Workspace) *StartedIn {
	folder := a.host.StartedIn()
	if folder == "" || slices.ContainsFunc(known, func(ws workspace.Workspace) bool { return slices.Contains(ws.Folders, folder) }) {
		return nil
	}
	branch, err := a.place.Repository(folder).Branch(ctx)
	if err != nil {
		logger.Core.WarnContext(ctx, "the branch of the proposed folder is not known", "folder", folder, "error", err)
	}
	return &StartedIn{Folder: folder, Branch: branch, Code: a.hasCode(folder)}
}

// ProposedPrograms returns how the repositories of the workspace say that they start.
func (b *Board) ProposedPrograms(ctx context.Context) []preview.Found {
	return preview.Find(ctx, b.place, b.Folders())
}

// RemoveWorkspace deletes a workspace, after its person has given their tasks on the board of a
// team back.
func (a *App) RemoveWorkspace(ctx context.Context, ws workspace.Workspace) error {
	a.giveTeamItsTasks(ctx, ws)
	if err := a.Workspaces.Delete(ws.ID); err != nil {
		return err
	}
	a.BoardsChanged()
	return nil
}

// localOrg is the organization in the address of every workspace. All of them are those of the
// person at the computer, and to whom one belongs is said by the workspace.
const localOrg = "local"
