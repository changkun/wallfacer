// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
)

// workspaceBrowseEntry describes a single directory entry returned by
// BrowseWorkspaces, including whether it is a git repository.
//
//ts:export FolderEntry
type workspaceBrowseEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsGitRepo bool   `json:"is_git_repo"`
}

// folderListing has the folders inside the one at Path.
//
//ts:export FolderListing
type folderListing struct {
	Path    string                 `json:"path"`
	Entries []workspaceBrowseEntry `json:"entries"`
}

// BrowseWorkspaces lists directories at a given path for workspace selection.
func (h *Handler) BrowseWorkspaces(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	includeHidden := r.URL.Query().Get("include_hidden") == "true"
	if path == "" {
		home, _ := os.UserHomeDir()
		path = home
	}
	if !filepath.IsAbs(path) {
		fail(w, r, failFolderPath, nil)
		return
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		fail(w, r, failFolderNotFound, nil)
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		fail(w, r, failFolderNotReadable, err)
		return
	}
	resp := make([]workspaceBrowseEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !includeHidden && strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		child := filepath.Join(path, entry.Name())
		resp = append(resp, workspaceBrowseEntry{
			Name:      entry.Name(),
			Path:      child,
			IsGitRepo: gitutil.IsGitRepo(child),
		})
	}
	slices.SortFunc(resp, func(a, b workspaceBrowseEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	httpjson.Write(w, http.StatusOK, folderListing{Path: path, Entries: resp})
}

var (
	failWorkspaceFolder = newFailure(http.StatusForbidden, "workspace_folder_out_of_reach",
		"Folders can be created and renamed only in your home folder and inside the folders of a workspace. Choose one there.")
	failFolderPath = newFailure(http.StatusBadRequest, "folder_path_invalid",
		"Enter the full path of the folder, from the root of the drive.")
	failFolderNotFound = newFailure(http.StatusBadRequest, "folder_not_found",
		"There is no such folder on this computer. Choose another one.")
	failFolderNotReadable = newFailure(http.StatusForbidden, "folder_not_readable",
		"This folder cannot be read. Choose another one, or allow Wallfacer to read it.")
	failFolderName = newFailure(http.StatusBadRequest, "folder_name_invalid",
		"A folder needs a name without a slash. Enter another one.")
	failFolderExists = newFailure(http.StatusConflict, "folder_exists",
		"The name is already taken in this folder. Enter another one.")
	failFolderNotChanged = newFailure(http.StatusInternalServerError, "folder_not_changed",
		"The folder could not be created or renamed. Check that you may write there.")
)

// folderPath is where a folder is.
//
//ts:export FolderPath
type folderPath struct {
	Path string `json:"path"`
}

// isFolderName reports whether name can be given to a folder. It must not lead
// to another place.
func isFolderName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\")
}

// folderInReach reports whether the folder picker may change what is in path:
// the home folder, where the picker opens, and the folders of the workspaces the
// caller can see, with everything below them.
func (h *Handler) folderInReach(r *http.Request, path string) bool {
	roots := slices.Clone(h.visibleWorkspaces(r.Context()))
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, home)
	}
	if h.workspace != nil {
		known, err := h.workspace.ListWorkspaces(h.visibilityPrincipal(r))
		if err != nil {
			logger.Handler.WarnContext(r.Context(), "folder picker: list workspaces", "error", err)
		}
		for _, ws := range known {
			roots = append(roots, ws.Folders...)
		}
	}
	return slices.ContainsFunc(roots, func(root string) bool {
		_, err := isWithinWorkspace(path, root)
		return err == nil
	})
}

// MkdirWorkspace creates a new directory under an absolute host path.
func (h *Handler) MkdirWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}](w, r)
	if !ok {
		return
	}
	if !filepath.IsAbs(req.Path) {
		fail(w, r, failFolderPath, nil)
		return
	}
	if !h.folderInReach(r, req.Path) {
		fail(w, r, failWorkspaceFolder, nil)
		return
	}
	info, err := os.Stat(req.Path)
	if err != nil || !info.IsDir() {
		fail(w, r, failFolderNotFound, nil)
		return
	}
	if !isFolderName(req.Name) {
		fail(w, r, failFolderName, nil)
		return
	}
	target := filepath.Join(req.Path, req.Name)
	if _, err := os.Stat(target); err == nil {
		fail(w, r, failFolderExists, nil)
		return
	}
	if err := os.Mkdir(target, 0755); err != nil {
		fail(w, r, failFolderNotChanged, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, folderPath{Path: target})
}

// RenameWorkspace renames a directory at an absolute host path.
func (h *Handler) RenameWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}](w, r)
	if !ok {
		return
	}
	if !filepath.IsAbs(req.Path) {
		fail(w, r, failFolderPath, nil)
		return
	}
	// Renaming changes the folder that holds the one renamed.
	if !h.folderInReach(r, filepath.Dir(filepath.Clean(req.Path))) {
		fail(w, r, failWorkspaceFolder, nil)
		return
	}
	if _, err := os.Stat(req.Path); err != nil {
		fail(w, r, failFolderNotFound, nil)
		return
	}
	if !isFolderName(req.Name) {
		fail(w, r, failFolderName, nil)
		return
	}
	target := filepath.Join(filepath.Dir(req.Path), req.Name)
	if _, err := os.Stat(target); err == nil {
		fail(w, r, failFolderExists, nil)
		return
	}
	if err := os.Rename(req.Path, target); err != nil {
		fail(w, r, failFolderNotChanged, err)
		return
	}
	httpjson.Write(w, http.StatusOK, folderPath{Path: target})
}
