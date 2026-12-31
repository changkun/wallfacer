// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failWorkspaceLimit = failure.New(failure.Unprocessable, "workspace_limit_out_of_range",
		"Enter a whole number, 0 or more. Leave it empty to use the default.")
	failWorkspaceNotFound = failure.New(failure.NotFound, "workspace_not_found",
		"This workspace was not found. It may have been deleted.")
	failWorkspaceNoFolder = failure.New(failure.Invalid, "workspace_without_folder",
		"Choose at least one folder.")
	failWorkspaceFolderGone = failure.New(failure.Invalid, "workspace_folder_invalid",
		"A folder of the workspace was not found on this computer. Choose another one.")
	failShippingFolder = failure.New(failure.Unprocessable, "shipping_folder_not_in_workspace",
		"This repository is no longer in the workspace.")
	failFolderPath = failure.New(failure.Invalid, "folder_path_invalid",
		"Enter the full path of the folder, such as ~/code/website.")
	failFolderNotFound = failure.New(failure.Invalid, "folder_not_found",
		"No folder found at this path.")
	failFolderIsFile = failure.New(failure.Invalid, "folder_is_file",
		"This is a file. Enter the path of a folder.")
	failFolderNotReadable = failure.New(failure.Forbidden, "folder_not_readable",
		"This folder cannot be read. Check its permissions, or choose another one.")
	failWorkspaceNotRead = failure.New(failure.Fault, "workspace_not_read",
		"The workspaces could not be read. See the server log.")
	failWorkspaceNotSaved = failure.New(failure.Fault, "workspace_not_saved",
		"The workspace could not be saved. See the server log.")
	failWorkspaceNotOpened = failure.New(failure.Fault, "workspace_not_opened",
		"The workspace could not be opened. See the server log.")
	failWorkspaceNotDeleted = failure.New(failure.Fault, "workspace_not_deleted",
		"The workspace could not be deleted. See the server log.")
)

// failWorkspace answers a request whose change to a workspace was refused. had
// are the folders that the workspace already has, so that the answer tells one
// that has disappeared from one that the request names. other is the failure
// when the request was not at fault.
func failWorkspace(w http.ResponseWriter, r *http.Request, err error, had []string, other failure.Failure) {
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
	case errors.Is(err, core.ErrWhose):
		fail(w, r, failOrganizationNeeded, nil)
	case errors.Is(err, core.ErrNotJoined):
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
func shippingFailure(err error) (failure.Failure, bool) {
	if errors.Is(err, workspace.ErrFolderNotOf) {
		return failShippingFolder, true
	}
	return shipchoice.Failure(err)
}

// folderFailure says what is wrong with the path of a folder.
func folderFailure(err *workspace.FolderError) failure.Failure {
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

// SetFolderWindow names what tells whether the person who sends a request can choose a folder
// in a window of the operating system, which PickFolder opens. Without the call nobody can.
// Call it before the server answers requests.
func (h *Handler) SetFolderWindow(opens func(*http.Request) bool) { h.folderWindow = opens }

// workspaceList has the workspaces, the one opened last first.
//
//ts:export WorkspaceList
type workspaceList struct {
	Workspaces   []core.Workspace `json:"workspaces"`
	FolderWindow bool             `json:"folder_window"`       // whether POST /api/workspaces/pick-folder can open a window
	StartedIn    *core.StartedIn  `json:"started_in,omitzero"` // not there once one of the workspaces has it
}

// ListWorkspaces returns the workspaces.
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := h.Workspaces.ListWorkspaces()
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	out := make([]core.Workspace, 0, len(list))
	for _, ws := range list {
		out = append(out, h.ShownWorkspace(ws))
	}
	reply.JSON(w, http.StatusOK, workspaceList{Workspaces: out, FolderWindow: h.folderWindow(r), StartedIn: h.ProposedRepository(r.Context(), list)})
}

// CreateWorkspace creates a workspace. It does not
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
	ws, err := h.Workspaces.Create(req.Name, req.Folders, core.PersonIn(r.Context()), h.BelongingTo(req.Organization))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, h.ShownWorkspace(ws))
}

// UpdateWorkspace changes those settings of a workspace that the request has. A
// change of its folders leaves its identity and its history as they are.
func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	before, found := h.FindWorkspace(r.Context(), id)
	if !found {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	req, ok := decodeBody[struct {
		Name    *string  `json:"name"`
		Folders []string `json:"folders"`
		// RawMessage so a present-but-null value (clear the override) is
		// distinguishable from an absent key (leave the override unchanged).
		MaxParallel   jsontext.Value `json:"max_parallel"`
		MaxChecks     jsontext.Value `json:"max_checks"`
		MaxTurnsAlone jsontext.Value `json:"max_turns_alone"`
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
		"max_parallel": req.MaxParallel, "max_checks": req.MaxChecks, "max_turns_alone": req.MaxTurnsAlone,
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
	if refused := h.CheckWorkflow(optional.Value(req.Workflow)); refused != nil {
		refuse(w, r, refused)
		return
	}
	if optional.Value(req.Shown) && h.TeamByID(cmp.Or(optional.Value(req.Organization), before.Organization)) == nil {
		fail(w, r, core.FailNoTeam, nil)
		return
	}
	if of := before.TeamBoard; of != nil && req.Folders != nil && !slices.Equal(slices.Sorted(maps.Keys(core.RepositoriesOf(req.Folders))), of.Repositories) {
		fail(w, r, failTeamFolders, nil)
		return
	}
	ws, err := h.Workspaces.Update(id, func(ws *workspace.Workspace) error {
		if req.Name != nil {
			ws.Name = *req.Name
		}
		if req.Folders != nil {
			ws.Folders = req.Folders
		}
		if limit, sent := limits["max_parallel"]; sent {
			ws.MaxParallel = limit
		}
		if limit, sent := limits["max_checks"]; sent {
			ws.MaxChecks = limit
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
			if err := h.CheckSpecsShown(ws.SpecsOf, req.SpecsOf); err != nil {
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
			if err := h.GiveWorkspace(ws, *req.Organization); err != nil {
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
	h.WorkspaceChanged()
	if ws.Organization != before.Organization {
		h.TeamsChanged()
	}
	reply.JSON(w, http.StatusOK, h.ShownWorkspace(ws))
}

// DeleteWorkspace deletes a workspace for good, with its tasks and its chats. The
// requests about it that are still open end.
func (h *Handler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, found := h.FindWorkspace(r.Context(), id)
	if !found {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	if err := h.RemoveWorkspace(r.Context(), ws); err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotDeleted)
		return
	}
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// OpenWorkspace opens a workspace and notes it as the one that was opened last,
// which is where the console starts the next time. It changes nothing for others:
// each window shows the workspace that its address names.
func (h *Handler) OpenWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, found := h.FindWorkspace(r.Context(), r.PathValue("id"))
	if !found {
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
	ws, err := h.Workspaces.ForFolder(req.Path, core.PersonIn(r.Context()), h.BelongingTo(req.Organization))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotOpened)
		return
	}
	h.openWorkspace(w, r, ws)
}

func (h *Handler) openWorkspace(w http.ResponseWriter, r *http.Request, ws workspace.Workspace) {
	b, leave, err := h.OpenBoard(ws.ID)
	if err != nil {
		failWorkspace(w, r, err, ws.Folders, failWorkspaceNotOpened)
		return
	}
	defer leave()
	if err := h.Workspaces.NoteOpened(ws.ID); err != nil {
		// Only the next start of the console goes to another one.
		logger.Handler.WarnContext(r.Context(), "it could not be noted which workspace was opened last", "workspace", ws.ID, "error", err)
	}
	reply.JSON(w, http.StatusOK, b.State(r.Context()))
}

var errFixed = errors.New("the workspace shows a board of its organization")
