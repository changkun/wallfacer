// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"slices"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/workspace"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	failWorkspaceLimit = newFailure(http.StatusUnprocessableEntity, "workspace_limit_out_of_range",
		"A limit has to be a whole number, 0 or more. Leave it empty to use the limit of the settings.")
	failWorkspaceNotFound = newFailure(http.StatusNotFound, "workspace_not_found",
		"This workspace does not exist or was deleted.")
	failWorkspaceNoFolder = newFailure(http.StatusBadRequest, "workspace_without_folder",
		"A workspace needs at least one folder. Choose one.")
	failWorkspaceFolderGone = newFailure(http.StatusBadRequest, "workspace_folder_invalid",
		"A folder of the workspace is not on this computer, or its path is not complete. Choose another folder.")
	failFolderPath = newFailure(http.StatusBadRequest, "folder_path_invalid",
		"Enter the full path of the folder. It starts with /, with ~ or with the letter of a drive.")
	failFolderNotFound = newFailure(http.StatusBadRequest, "folder_not_found",
		"There is no folder at this path. Check how it is written.")
	failFolderIsFile = newFailure(http.StatusBadRequest, "folder_is_file",
		"This path leads to a file. Enter the path of the folder that holds it.")
	failFolderNotReadable = newFailure(http.StatusForbidden, "folder_not_readable",
		"This folder cannot be read. Choose another one, or allow Wallfacer to read it.")
	failWorkspaceNotRead = newFailure(http.StatusInternalServerError, "workspace_not_read",
		"The workspaces could not be read. The server log has the reason.")
	failWorkspaceNotSaved = newFailure(http.StatusInternalServerError, "workspace_not_saved",
		"The change to the workspace could not be saved. The server log has the reason.")
	failWorkspaceNotOpened = newFailure(http.StatusInternalServerError, "workspace_not_opened",
		"The workspace could not be opened. The server log has the reason.")
	failWorkspaceNotDeleted = newFailure(http.StatusInternalServerError, "workspace_not_deleted",
		"The workspace could not be deleted. The server log has the reason.")
)

// failWorkspace answers a request whose change to a workspace was refused. had
// are the folders that the workspace already has, so that the answer tells one
// that has disappeared from one that the request names. other is the failure
// when the request was not at fault.
func failWorkspace(w http.ResponseWriter, r *http.Request, err error, had []string, other failure) {
	if folder, ok := errors.AsType[*workspace.FolderError](err); ok {
		f := failWorkspaceFolderGone
		if !slices.Contains(had, folder.Path) {
			f = folderFailure(folder)
		}
		failWith(w, r, f, err, map[string]any{"folder": folder.Path})
		return
	}
	switch {
	case errors.Is(err, workspace.ErrNotFound):
		fail(w, r, failWorkspaceNotFound, nil)
	case errors.Is(err, workspace.ErrNoFolder):
		fail(w, r, failWorkspaceNoFolder, nil)
	default:
		fail(w, r, other, err)
	}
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

// workspaceDTO is the JSON shape of a workspace returned by the CRUD endpoints.
//
//ts:export WorkspaceRecord
type workspaceDTO struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Folders         []string `json:"folders"`
	Dormant         bool     `json:"dormant"`
	Active          bool     `json:"active"`
	MaxParallel     *int     `json:"max_parallel,omitzero"`
	MaxTestParallel *int     `json:"max_test_parallel,omitzero"`
	OpenedAt        string   `json:"opened_at,omitzero"` // when it was opened last, in RFC3339
}

func (h *Handler) workspaceDTO(ws workspace.Workspace) workspaceDTO {
	// A dormant workspace may have no folders yet; serialize an empty array
	// rather than null so the frontend can safely .map/.join over it.
	folders := ws.Folders
	if folders == nil {
		folders = []string{}
	}
	return workspaceDTO{
		ID:              ws.ID,
		Name:            ws.Name,
		Folders:         folders,
		Dormant:         ws.Dormant,
		Active:          ws.ID != "" && ws.ID == h.activeWorkspaceID(),
		MaxParallel:     ws.MaxParallel,
		MaxTestParallel: ws.MaxTestParallel,
		OpenedAt:        ws.OpenedAt,
	}
}

// activeWorkspaceID returns the id of the currently active workspace, or "".
func (h *Handler) activeWorkspaceID() string {
	if h.workspace == nil {
		return ""
	}
	return h.workspace.Snapshot().WorkspaceID
}

// visibilityPrincipal returns the principal used to scope which workspaces a
// caller may see. Scoping is by principal presence, not deployment mode: an
// anonymous caller (no session) returns nil and sees everything; a signed-in
// caller (local or cloud) is scoped to their personal/org view, matching the
// task filter.
func (h *Handler) visibilityPrincipal(r *http.Request) *workspace.Principal {
	if p := principalFromRequest(r); p != nil {
		return &workspace.Principal{Sub: p.Sub, OrgID: p.OrgID}
	}
	return nil
}

// ownerPrincipal returns the principal to stamp as a new workspace's owner, or
// nil when the request is unauthenticated.
func (h *Handler) ownerPrincipal(r *http.Request) *workspace.Principal {
	if p := principalFromRequest(r); p != nil {
		return &workspace.Principal{Sub: p.Sub, OrgID: p.OrgID}
	}
	return nil
}

// visibleWorkspace returns the workspace with the given id when the request's
// principal may see it. A missing or out-of-scope workspace is reported as not
// visible so callers return 404 without leaking existence.
func (h *Handler) visibleWorkspace(r *http.Request, id string) (workspace.Workspace, bool) {
	ws, found, err := h.workspace.WorkspaceByID(id)
	if err != nil || !found {
		return workspace.Workspace{}, false
	}
	return ws, len(workspace.WorkspacesForPrincipal([]workspace.Workspace{ws}, h.visibilityPrincipal(r))) == 1
}

// workspaceList has the workspaces that the caller may see, the one opened last
// first.
//
//ts:export WorkspaceList
type workspaceList struct {
	Workspaces   []workspaceDTO `json:"workspaces"`
	ActiveID     string         `json:"active_id"`     // empty without an open one
	FolderWindow bool           `json:"folder_window"` // whether POST /api/workspaces/pick-folder can open a window
}

// ListWorkspaces returns the workspaces visible to the request's principal,
// each flagged with whether it is the active one.
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := h.workspace.ListWorkspaces(h.visibilityPrincipal(r))
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	out := make([]workspaceDTO, 0, len(list))
	for _, ws := range list {
		out = append(out, h.workspaceDTO(ws))
	}
	httpjson.Write(w, http.StatusOK, workspaceList{
		Workspaces: out, ActiveID: h.activeWorkspaceID(), FolderWindow: h.folderWindow(r) != nil,
	})
}

// CreateWorkspace creates a new workspace owned by the request's principal. It
// does not activate it; the caller activates via POST /api/workspaces/{id}/activate.
func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Name    string   `json:"name"`
		Folders []string `json:"folders"`
	}](w, r)
	if !ok {
		return
	}
	ws, err := h.workspace.Create(req.Name, req.Folders, h.ownerPrincipal(r))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
		return
	}
	httpjson.Write(w, http.StatusCreated, h.workspaceDTO(ws))
}

// UpdateWorkspace renames a workspace and/or replaces its folder set. Replacing
// folders is the membership edit: the workspace's identity and history are
// preserved. When it is the active workspace, the live view updates in place.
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
	}](w, r)
	if !ok {
		return
	}
	limits := map[string]*int{}
	for field, raw := range map[string]jsontext.Value{
		"max_parallel": req.MaxParallel, "max_test_parallel": req.MaxTestParallel,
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
	var (
		ws  workspace.Workspace
		err error
	)
	updated := false
	if req.Folders != nil {
		if ws, err = h.workspace.UpdateFolders(id, req.Folders); err != nil {
			failWorkspace(w, r, err, before.Folders, failWorkspaceNotSaved)
			return
		}
		updated = true
	}
	if req.Name != nil {
		if ws, err = h.workspace.Rename(id, *req.Name); err != nil {
			failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
			return
		}
		updated = true
	}
	if len(limits) > 0 {
		// Merge against the current record so an absent field is left unchanged
		// while a present (incl. null) field is applied.
		cur, found, cerr := h.workspace.WorkspaceByID(id)
		if cerr != nil || !found {
			fail(w, r, failWorkspaceNotFound, nil)
			return
		}
		mp, mtp := cur.MaxParallel, cur.MaxTestParallel
		if limit, sent := limits["max_parallel"]; sent {
			mp = limit
		}
		if limit, sent := limits["max_test_parallel"]; sent {
			mtp = limit
		}
		if ws, err = h.workspace.SetLimits(id, mp, mtp); err != nil {
			failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
			return
		}
		updated = true
	}
	if updated {
		h.reloadGroupLimits() // they are kept by folders
	} else {
		var found bool
		if ws, found, err = h.workspace.WorkspaceByID(id); err != nil || !found {
			fail(w, r, failWorkspaceNotFound, nil)
			return
		}
	}
	httpjson.Write(w, http.StatusOK, h.workspaceDTO(ws))
}

// DeleteWorkspace permanently deletes a workspace and wipes all its session
// data. Deleting the active workspace auto-switches the board to the next
// usable workspace (or the empty state). Returns the resulting config so the
// caller can refresh the sidebar and active board in one round-trip.
func (h *Handler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, visible := h.visibleWorkspace(r, id); !visible {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	snap, err := h.workspace.Delete(id)
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotDeleted)
		return
	}
	h.reloadGroupLimits()
	if snap.Store != nil {
		h.runner.CollectWorktrees()
	}
	httpjson.Write(w, http.StatusOK, h.buildConfigResponse(r.Context(), nil))
}

// ActivateWorkspace switches the active workspace by id and returns the updated
// config payload (mirroring the legacy path-based switch).
func (h *Handler) ActivateWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, visible := h.visibleWorkspace(r, r.PathValue("id"))
	if !visible {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	h.openWorkspace(w, r, ws)
}

// OpenFolderAsWorkspace opens the workspace that has the folder at a path and no other,
// and makes one when there is none. The answer is that of ActivateWorkspace.
func (h *Handler) OpenFolderAsWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Path string `json:"path"` // may start with "~"
	}](w, r)
	if !ok {
		return
	}
	ws, err := h.workspace.ForFolder(req.Path, h.ownerPrincipal(r))
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotOpened)
		return
	}
	h.openWorkspace(w, r, ws)
}

func (h *Handler) openWorkspace(w http.ResponseWriter, r *http.Request, ws workspace.Workspace) {
	snap, err := h.workspace.SwitchByID(ws.ID)
	if err != nil {
		failWorkspace(w, r, err, ws.Folders, failWorkspaceNotOpened)
		return
	}
	if snap.Store != nil {
		h.runner.CollectWorktrees()
	}
	var cfg *envconfig.Config
	if h.envFile != "" {
		if parsed, err := envconfig.Parse(h.envFile); err == nil {
			cfg = &parsed
		}
	}
	httpjson.Write(w, http.StatusOK, h.buildConfigResponse(r.Context(), cfg))
}
