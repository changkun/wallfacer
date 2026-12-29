// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	failWorkspaceLimit = newFailure(http.StatusUnprocessableEntity, "workspace_limit_out_of_range",
		"Enter a whole number, 0 or more. Leave it empty to use the default.")
	failWorkspaceNotFound = newFailure(http.StatusNotFound, "workspace_not_found",
		"This workspace was not found. It may have been deleted.")
	failWorkspaceNoFolder = newFailure(http.StatusBadRequest, "workspace_without_folder",
		"Choose at least one folder.")
	failWorkspaceFolderGone = newFailure(http.StatusBadRequest, "workspace_folder_invalid",
		"A folder of the workspace was not found on this computer. Choose another one.")
	failShippingFolder = newFailure(http.StatusUnprocessableEntity, "shipping_folder_not_in_workspace",
		"This repository is no longer in the workspace.")
	failFolderPath = newFailure(http.StatusBadRequest, "folder_path_invalid",
		"Enter the full path of the folder, such as ~/code/tally.")
	failFolderNotFound = newFailure(http.StatusBadRequest, "folder_not_found",
		"No folder found at this path.")
	failFolderIsFile = newFailure(http.StatusBadRequest, "folder_is_file",
		"This is a file. Enter the path of a folder.")
	failFolderNotReadable = newFailure(http.StatusForbidden, "folder_not_readable",
		"This folder cannot be read. Check its permissions, or choose another one.")
	failWorkspaceNotRead = newFailure(http.StatusInternalServerError, "workspace_not_read",
		"The workspaces could not be read. See the server log.")
	failWorkspaceNotSaved = newFailure(http.StatusInternalServerError, "workspace_not_saved",
		"The workspace could not be saved. See the server log.")
	failWorkspaceNotOpened = newFailure(http.StatusInternalServerError, "workspace_not_opened",
		"The workspace could not be opened. See the server log.")
	failWorkspaceNotDeleted = newFailure(http.StatusInternalServerError, "workspace_not_deleted",
		"The workspace could not be deleted. See the server log.")
)

// failWorkspace answers a request whose change to a workspace was refused. had
// are the folders that the workspace already has, so that the answer tells one
// that has disappeared from one that the request names. other is the failure
// when the request was not at fault.
func failWorkspace(w http.ResponseWriter, r *http.Request, err error, had []string, other failure) {
	if wrong, ok := errors.AsType[*preview.ProgramError](err); ok {
		failWith(w, r, programFailure(wrong), err, map[string]any{"program": wrong.At})
		return
	}
	if errors.Is(err, preview.ErrMany) {
		fail(w, r, failProgramsMany, err)
		return
	}
	if f, ok := shippingFailure(err); ok {
		fail(w, r, f, err)
		return
	}
	if f, ok := hooks.Failure(err); ok {
		fail(w, r, f, err)
		return
	}
	if f, ok := specsFailure(err); ok {
		fail(w, r, f, err)
		return
	}
	if folder, ok := errors.AsType[*workspace.FolderError](err); ok {
		f := failWorkspaceFolderGone
		if !slices.Contains(had, folder.Path) {
			f = folderFailure(folder)
		}
		failWith(w, r, f, err, map[string]any{"folder": folder.Path})
		return
	}
	switch {
	case errors.Is(err, errWhose):
		fail(w, r, failOrganizationNeeded, nil)
	case errors.Is(err, errNotJoined):
		fail(w, r, failOrganizationUnknown, nil)
	case errors.Is(err, errFixed):
		fail(w, r, failOrganizationFixed, nil)
	case errors.Is(err, look.ErrPath):
		fail(w, r, failLookPath, err)
	case errors.Is(err, workspace.ErrNotFound):
		fail(w, r, failWorkspaceNotFound, nil)
	case errors.Is(err, workspace.ErrNoFolder):
		fail(w, r, failWorkspaceNoFolder, nil)
	default:
		fail(w, r, other, err)
	}
}

// shippingFailure says what is wrong with a choice of how work ships, and reports
// false when err is about something else.
func shippingFailure(err error) (failure, bool) {
	if errors.Is(err, workspace.ErrFolderNotOf) {
		return failShippingFolder, true
	}
	return shipchoice.Failure(err)
}

// folderFailure says what is wrong with the path of a folder.
func folderFailure(err *workspace.FolderError) failure {
	switch {
	case errors.Is(err, workspace.ErrPathNotAbsolute):
		return failFolderPath
	case errors.Is(err, workspace.ErrNotAFolder):
		return failFolderIsFile
	case errors.Is(err, fs.ErrPermission):
		return failFolderNotReadable
	default:
		return failFolderNotFound
	}
}

// parseLimit decodes a limit of a workspace that a request holds: null clears it
// (nil), a whole number of at least 0 sets it, and anything else is not a limit.
func parseLimit(raw jsontext.Value) (limit *int, ok bool) {
	if raw.Kind() == 'n' {
		return nil, true
	}
	var n int
	if err := json.Unmarshal(raw, &n, jsonopt.Read); err != nil || n < 0 {
		return nil, false
	}
	return &n, true
}

// workspaceDTO is a workspace as the console sees it.
//
//ts:export Workspace
type workspaceDTO struct {
	ID              string   `json:"id"`
	Org             string   `json:"org"` // what its address names as the organization
	Name            string   `json:"name"`
	Folders         []string `json:"folders"`
	Dormant         bool     `json:"dormant"`
	MaxParallel     *int     `json:"max_parallel,omitzero"`
	MaxTestParallel *int     `json:"max_test_parallel,omitzero"`
	MaxTurnsAlone   *int     `json:"max_turns_alone,omitzero"`
	// TurnsAlone is the limit that counts: the default when the workspace has none
	// of its own, and 0 for no limit.
	TurnsAlone int `json:"turns_alone"`
	// Workflow is the slug of the one that a new task runs when nothing else is said for it.
	Workflow string `json:"workflow"`
	OpenedAt string `json:"opened_at,omitzero"` // when somebody went to it last, in RFC3339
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
	SpecsAt map[string]specsAt          `json:"specs_at"`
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

func (h *Handler) workspaceDTO(r *http.Request, ws workspace.Workspace) workspaceDTO {
	of := make(map[string]shipchoice.Shipping, len(ws.ShippingOf))
	for folder := range ws.ShippingOf {
		of[folder] = ws.ShippingFor(folder)
	}
	board, organization := "", ""
	if ws.TeamBoard != nil {
		board = ws.TeamBoard.ID
	}
	if t := h.joined(ws.Organization); t != nil {
		organization = t.ID
	}
	usual := flow.Usual
	if h.hasWorkflow(ws.Workflow) {
		usual = ws.Workflow
	}
	return workspaceDTO{
		ID:              ws.ID,
		Org:             orgOf(h.caller(r)),
		Name:            ws.Name,
		Folders:         append([]string{}, ws.Folders...), // [] and not null for one without folders
		Dormant:         ws.Dormant,
		MaxParallel:     ws.MaxParallel,
		MaxTestParallel: ws.MaxTestParallel,
		MaxTurnsAlone:   ws.MaxTurnsAlone,
		TurnsAlone:      ws.TurnsAlone(),
		Workflow:        usual,
		OpenedAt:        ws.OpenedAt,
		Shipping:        ws.ShippingFor(""), // no folder has this name, so it has no choice of its own
		ShippingOf:      of,
		Hooks:           ws.Hooks,
		HooksOf:         ws.HooksOf,
		Specs:           ws.Specs,
		SpecsOf:         ws.SpecsOf,
		SpecsAt:         h.specsOf(ws),
		Programs:        append([]preview.Program{}, ws.Programs...), // [] and not null
		Recorded:        ws.Recorded,
		LookAt:          append(look.Paths{}, ws.LookAt...),
		LinearTeams:     append([]string{}, ws.LinearTeams...),
		NotesHidden:     ws.NotesHidden,
		Organization:    organization,
		Shown:           ws.Shown && organization != "",
		TeamBoard:       board,
	}
}

// caller returns the person whose workspaces a request sees and who owns those
// that it creates. It is nil for a caller who is not signed in, who sees all of
// them, on this computer as well as on a server.
func (h *Handler) caller(r *http.Request) *workspace.Principal { return callerFrom(r.Context()) }

func callerFrom(ctx context.Context) *workspace.Principal {
	if p := principalFrom(ctx); p != nil {
		return &workspace.Principal{Sub: p.Sub, OrgID: p.OrgID}
	}
	return nil
}

// visibleWorkspace returns the workspace with this id, and false when there is
// none that the caller may see.
func (h *Handler) visibleWorkspace(r *http.Request, id string) (workspace.Workspace, bool) {
	ws, found, err := h.workspace.WorkspaceByID(id)
	if err != nil {
		logger.Handler.ErrorContext(r.Context(), "the workspaces cannot be read", "error", err)
	}
	if !found {
		return workspace.Workspace{}, false
	}
	return ws, len(workspace.WorkspacesForPrincipal([]workspace.Workspace{ws}, h.caller(r))) == 1
}

// workspaceList has the workspaces that the caller may see, the one opened last
// first.
//
//ts:export WorkspaceList
type workspaceList struct {
	Workspaces   []workspaceDTO `json:"workspaces"`
	FolderWindow bool           `json:"folder_window"`        // whether POST /api/workspaces/pick-folder can open a window
	StartedIn    *startedIn     `json:"started_in,omitempty"` // not there once one of the workspaces has it
}

// startedIn is the repository in which the person started the server.
//
//ts:export StartedIn
type startedIn struct {
	Folder string `json:"folder"`
	Branch string `json:"branch,omitempty"` // the one that is checked out
	Code   bool   `json:"code"`             // whether there is code, so that an agent has something to look through
}

// proposed is the repository in which the person started the server, or nil when these workspaces
// have it or there is none.
func (h *Handler) proposed(ctx context.Context, known []workspace.Workspace) *startedIn {
	folder := h.host.StartedIn()
	if folder == "" || slices.ContainsFunc(known, func(ws workspace.Workspace) bool { return slices.Contains(ws.Folders, folder) }) {
		return nil
	}
	branch, err := gitref.Branch(ctx, folder)
	if err != nil {
		logger.Handler.WarnContext(ctx, "the branch of the proposed folder is not known", "folder", folder, "error", err)
	}
	return &startedIn{Folder: folder, Branch: branch, Code: hasCode(folder)}
}

// ListWorkspaces returns the workspaces that the caller may see.
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := h.workspace.ListWorkspaces(h.caller(r))
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	out := make([]workspaceDTO, 0, len(list))
	for _, ws := range list {
		out = append(out, h.workspaceDTO(r, ws))
	}
	reply.JSON(w, http.StatusOK, workspaceList{Workspaces: out, FolderWindow: h.host.FolderWindow(r), StartedIn: h.proposed(r.Context(), list)})
}

// CreateWorkspace creates a workspace that belongs to the caller. It does not
// open it, see OpenWorkspace.
func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Name         string   `json:"name"`
		Folders      []string `json:"folders"`
		Organization *string  `json:"organization"` // empty for the person alone
	}](w, r)
	if !ok {
		return
	}
	ws, err := h.workspace.Create(req.Name, req.Folders, h.caller(r), h.asNew(req.Organization))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, h.workspaceDTO(r, ws))
}

// UpdateWorkspace changes those settings of a workspace that the request has. A
// change of its folders leaves its identity and its history as they are.
func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	before, visible := h.visibleWorkspace(r, id)
	if !visible {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	req, ok := decodeBody[struct {
		Name    *string  `json:"name"`
		Folders []string `json:"folders"`
		// RawMessage so a present-but-null value (clear the override) is
		// distinguishable from an absent key (leave the override unchanged).
		MaxParallel     jsontext.Value `json:"max_parallel"`
		MaxTestParallel jsontext.Value `json:"max_test_parallel"`
		MaxTurnsAlone   jsontext.Value `json:"max_turns_alone"`
		// ShippingOf replaces the choices of all repositories that differ, and so do HooksOf and
		// SpecsOf.
		Shipping    *shipchoice.Shipping           `json:"shipping"`
		ShippingOf  map[string]shipchoice.Shipping `json:"shipping_of"`
		Hooks       hooks.Hooks                    `json:"hooks,omitzero"` // of all moments
		HooksOf     map[string]hooks.Hooks         `json:"hooks_of"`
		Specs       *specplace.Choice              `json:"specs"`
		SpecsOf     map[string]specplace.Choice    `json:"specs_of"`
		Recorded    *bool                          `json:"recorded"`
		LookAt      look.Paths                     `json:"look_at,omitzero"` // all of them
		LinearTeams []string                       `json:"linear_teams"`     // all of them
		Programs    []preview.Program              `json:"programs"`         // all of them
		NotesHidden *bool                          `json:"notes_hidden"`
		Workflow    *string                        `json:"workflow"`
		// Organization is empty for the person alone.
		Organization *string `json:"organization"`
		Shown        *bool   `json:"shown"`
	}](w, r)
	if !ok {
		return
	}
	limits := map[string]*int{}
	for field, raw := range map[string]jsontext.Value{
		"max_parallel": req.MaxParallel, "max_test_parallel": req.MaxTestParallel, "max_turns_alone": req.MaxTurnsAlone,
	} {
		if raw == nil {
			continue
		}
		limit, ok := parseLimit(raw)
		if !ok {
			failWith(w, r, failWorkspaceLimit, nil, map[string]any{"field": field, "min": 0})
			return
		}
		limits[field] = limit
	}
	if refused := h.checkWorkflow(value(req.Workflow)); refused != nil {
		refused.answer(w, r)
		return
	}
	if value(req.Shown) && h.joined(cmp.Or(value(req.Organization), before.Organization)) == nil {
		fail(w, r, failNoTeam, nil)
		return
	}
	if of := before.TeamBoard; of != nil && req.Folders != nil && !slices.Equal(slices.Sorted(maps.Keys(repositoriesOf(req.Folders))), of.Repositories) {
		fail(w, r, failTeamFolders, nil)
		return
	}
	ws, err := h.workspace.Update(id, func(ws *workspace.Workspace) error {
		if req.Name != nil {
			ws.Name = *req.Name
		}
		if req.Folders != nil {
			ws.Folders = req.Folders
		}
		if limit, sent := limits["max_parallel"]; sent {
			ws.MaxParallel = limit
		}
		if limit, sent := limits["max_test_parallel"]; sent {
			ws.MaxTestParallel = limit
		}
		if limit, sent := limits["max_turns_alone"]; sent {
			ws.MaxTurnsAlone = limit
		}
		if req.Shipping != nil {
			ws.Shipping = *req.Shipping
		}
		if req.ShippingOf != nil {
			ws.ShippingOf = req.ShippingOf
		}
		if req.Hooks != nil {
			ws.Hooks = req.Hooks
		}
		if req.HooksOf != nil {
			ws.HooksOf = req.HooksOf
		}
		if req.Specs != nil {
			ws.Specs = *req.Specs
		}
		if req.SpecsOf != nil {
			if err := h.checkSpecsShown(ws.SpecsOf, req.SpecsOf); err != nil {
				return err
			}
			ws.SpecsOf = req.SpecsOf
		}
		if req.Recorded != nil {
			ws.Recorded = *req.Recorded
		}
		if req.LookAt != nil {
			ws.LookAt = req.LookAt
		}
		if req.LinearTeams != nil {
			ws.LinearTeams = slices.Compact(slices.Sorted(slices.Values(req.LinearTeams)))
		}
		if req.Programs != nil {
			ws.Programs = req.Programs
		}
		if req.NotesHidden != nil {
			ws.NotesHidden = *req.NotesHidden
		}
		if req.Workflow != nil {
			ws.Workflow = *req.Workflow
		}
		if req.Organization != nil {
			had := ws.Organization
			if err := h.give(ws, *req.Organization); err != nil {
				return err
			}
			if ws.TeamBoard != nil && ws.Organization != had {
				return errFixed
			}
		}
		if req.Shown != nil {
			ws.Shown = *req.Shown && ws.TeamBoard == nil
		}
		return nil
	})
	if err != nil {
		failWorkspace(w, r, err, before.Folders, failWorkspaceNotSaved)
		return
	}
	h.boards.tellSettings()
	if ws.Organization != before.Organization {
		h.TeamsChanged()
	}
	reply.JSON(w, http.StatusOK, h.workspaceDTO(r, ws))
}

// DeleteWorkspace deletes a workspace for good, with its tasks and its chats. The
// requests about it that are still open end.
func (h *Handler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, visible := h.visibleWorkspace(r, id)
	if !visible {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	h.giveTeamItsTasks(r.Context(), ws)
	if err := h.workspace.Delete(id); err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotDeleted)
		return
	}
	h.boards.changed.Publish(struct{}{})
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// OpenWorkspace opens a workspace and notes it as the one that was opened last,
// which is where the console starts the next time. It changes nothing for others:
// each window shows the workspace that its address names.
func (h *Handler) OpenWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, visible := h.visibleWorkspace(r, r.PathValue("id"))
	if !visible {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	h.openWorkspace(w, r, ws)
}

// OpenFolderAsWorkspace opens the workspace that has the folder at a path and no other,
// and makes one when there is none. The answer is that of OpenWorkspace.
func (h *Handler) OpenFolderAsWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Path         string  `json:"path"`         // may start with "~"
		Organization *string `json:"organization"` // of a workspace that is made; empty for the person alone
	}](w, r)
	if !ok {
		return
	}
	ws, err := h.workspace.ForFolder(req.Path, h.caller(r), h.asNew(req.Organization))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotOpened)
		return
	}
	h.openWorkspace(w, r, ws)
}

func (h *Handler) openWorkspace(w http.ResponseWriter, r *http.Request, ws workspace.Workspace) {
	b, leave, err := h.openBoard(ws.ID)
	if err != nil {
		failWorkspace(w, r, err, ws.Folders, failWorkspaceNotOpened)
		return
	}
	defer leave()
	if err := h.workspace.NoteOpened(ws.ID); err != nil {
		// Only the next start of the console goes to another one.
		logger.Handler.WarnContext(r.Context(), "it could not be noted which workspace was opened last", "workspace", ws.ID, "error", err)
	}
	b.GetWorkspace(w, r)
}
