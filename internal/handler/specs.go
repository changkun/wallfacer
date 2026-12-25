// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// collectSpecTree merges the spec trees across all workspaces into a
// single TreeResponse and attaches the roadmap index (specs/README.md
// from the first workspace that has one). Shared by GetSpecTree and
// the SSE SpecTreeStream so both surfaces emit the same shape.
func (h *Handler) collectSpecTree(ctx context.Context) spec.TreeResponse {
	workspaces := h.visibleWorkspaces(ctx)

	var allNodes []spec.NodeResponse
	allProgress := make(map[string]spec.Progress)

	for _, ws := range workspaces {
		specsDir := filepath.Join(ws, "specs")
		tree, err := spec.BuildTree(specsDir)
		if err != nil {
			continue // workspace has no specs/ — skip silently
		}
		resp := spec.SerializeTree(tree)
		allNodes = append(allNodes, resp.Nodes...)
		maps.Copy(allProgress, resp.Progress)
	}

	index, err := spec.ResolveIndex(workspaces)
	if err != nil {
		slog.Warn("resolve roadmap index failed", "err", err)
	}

	return spec.TreeResponse{
		Nodes:    allNodes,
		Progress: allProgress,
		Index:    index,
	}
}

// specGroup is one workspace folder's spec tree, self-contained so a folder's
// Nodes / Progress / Index can never collide with another folder's (two folders
// may both have a `local/` track or a `README.md` root). The frontend renders
// each group separately, keyed by Workspace.
type specGroup struct {
	Workspace string                   `json:"workspace"` // source folder absolute path
	Label     string                   `json:"label"`     // display label (folder basename)
	Nodes     []spec.NodeResponse      `json:"nodes"`
	Progress  map[string]spec.Progress `json:"progress"`
	Index     *spec.Index              `json:"index,omitzero"`
}

// groupedTreeResponse is the spec-navigation payload: one group per workspace
// folder that has a specs/ directory.
type groupedTreeResponse struct {
	Groups []specGroup `json:"groups"`
}

// collectGroupedSpecTree builds one self-contained spec tree per workspace
// folder so the navigation can show each folder's specs separately. A folder is
// included when it has either spec nodes or a roadmap README. Shared by
// GetSpecTree and SpecTreeStream.
func (h *Handler) collectGroupedSpecTree(ctx context.Context) groupedTreeResponse {
	workspaces := h.visibleWorkspaces(ctx)
	groups := make([]specGroup, 0, len(workspaces))
	for _, ws := range workspaces {
		tree, err := spec.BuildTree(filepath.Join(ws, "specs"))
		if err != nil {
			continue // no specs/ in this folder — skip silently
		}
		resp := spec.SerializeTree(tree)
		index, err := spec.ResolveIndex([]string{ws})
		if err != nil {
			slog.Warn("resolve roadmap index failed", "workspace", ws, "err", err)
		}
		if len(resp.Nodes) == 0 && index == nil {
			continue
		}
		groups = append(groups, specGroup{
			Workspace: ws,
			Label:     filepath.Base(ws),
			Nodes:     resp.Nodes,
			Progress:  resp.Progress,
			Index:     index,
		})
	}
	return groupedTreeResponse{Groups: groups}
}

// specTreeResponse is backward-compatible: it carries the flat merged tree
// (Nodes/Progress/Index — what every existing consumer reads) AND the per-folder
// Groups. A frontend that ignores Groups behaves exactly as before; one that
// reads Groups can show each folder's specs separately.
type specTreeResponse struct {
	spec.TreeResponse
	Groups []specGroup `json:"groups"`
}

// specTree assembles the combined flat + grouped payload.
func (h *Handler) specTree(ctx context.Context) specTreeResponse {
	return specTreeResponse{
		TreeResponse: h.collectSpecTree(ctx),
		Groups:       h.collectGroupedSpecTree(ctx).Groups,
	}
}

// GetSpecTree returns the spec tree both merged (flat Nodes/Progress/Index) and
// grouped per workspace folder (Groups), so the navigation can show specs from
// different folders separately while older consumers keep working.
func (h *Handler) GetSpecTree(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, h.specTree(r.Context()))
}

// SpecTreeStream sends SSE notifications when the spec tree changes.
// The server polls the spec directories every 3 seconds and sends the
// full tree data only when it differs from the previous snapshot.
// Changes to the roadmap (specs/README.md) also fire a snapshot via
// this path since the poller serializes the full TreeResponse and
// compares the JSON — any field-level change drives a new event.
func (h *Handler) SpecTreeStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}

	collectTree := func(ctx context.Context) specTreeResponse { return h.specTree(ctx) }

	send := func(tree specTreeResponse) ([]byte, bool) {
		data, err := json.Marshal(tree, jsonopt.Write)
		if err != nil {
			return nil, false
		}
		if err := stream.Event("snapshot", data); err != nil {
			return nil, false
		}
		return data, true
	}

	curData, ok := send(collectTree(r.Context()))
	if !ok {
		return
	}

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if err := stream.Heartbeat(); err != nil {
				return
			}
		case <-ticker.C:
			nextData, err := json.Marshal(collectTree(r.Context()), jsonopt.Write)
			if err != nil {
				continue
			}
			if string(nextData) != string(curData) {
				if err := stream.Event("snapshot", nextData); err != nil {
					return
				}
				curData = nextData
			}
		}
	}
}

// findWorkspaceRoot returns the workspace directory containing absPath, or
// empty string if no configured workspace is an ancestor.
func findWorkspaceRoot(workspaces []string, absPath string) string {
	for _, ws := range workspaces {
		abs, err := filepath.Abs(ws)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(abs, absPath)
		if err != nil {
			continue
		}
		if rel == "" || strings.HasPrefix(rel, "..") {
			continue
		}
		return abs
	}
	return ""
}

// ArchiveSpec transitions a spec's status to archived, cascading to all
// descendants so the subtree moves as a unit. All status changes land in a
// single commit; unarchive reverses the cascade by reverting that commit.
func (h *Handler) ArchiveSpec(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	// Collect parent + descendants that are eligible for archival. Descendants
	// already archived are skipped (idempotent); any blocker (invalid transition
	// or live dispatched_task_id) on the primary or an eligible descendant
	// rejects the whole cascade.
	targets, err := collectArchiveTargets(absPath, req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for _, t := range targets {
		if err := spec.StatusMachine.Validate(t.spec.Status, spec.StatusArchived); err != nil {
			if errors.Is(err, statemachine.ErrInvalidTransition) {
				http.Error(w,
					fmt.Sprintf("%s: %v", t.relPath, err),
					http.StatusUnprocessableEntity)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if status, active := h.activeDispatchedTask(r.Context(), t.spec.DispatchedTaskID); active {
			http.Error(w,
				fmt.Sprintf("%s: task is still active (%s); cancel or finish it before archiving",
					t.relPath, status),
				http.StatusConflict)
			return
		}
	}

	// Relocate the spec (and its companion subtree) into specs/.archive/, then
	// flip status on the moved files. ws is empty only if the spec sits outside
	// every workspace (shouldn't happen — findSpecFile found it); in that case
	// fall back to an in-place status flip.
	ws := findWorkspaceRoot(workspaces, absPath)
	moved := ws != ""
	commitPaths := []string{req.Path}
	if moved {
		var err error
		commitPaths, err = spec.Relocate(ws, req.Path, spec.ArchivePath(req.Path))
		if err != nil {
			http.Error(w, fmt.Sprintf("relocate %s: %v", req.Path, err), http.StatusInternalServerError)
			return
		}
	}

	// Apply the status change to every target at its (possibly relocated) path.
	// A mid-loop failure surfaces the error with no rollback, matching dispatch.
	now := time.Now()
	for _, t := range targets {
		abs := t.absPath
		if moved {
			abs = filepath.Join(ws, filepath.FromSlash(spec.ArchivePath(t.relPath)))
		}
		if err := spec.UpdateFrontmatter(abs, map[string]any{
			"status":  string(spec.StatusArchived),
			"updated": now,
		}); err != nil {
			http.Error(w, fmt.Sprintf("update %s: %v", t.relPath, err), http.StatusInternalServerError)
			return
		}
	}

	// One commit captures the moves + status writes so unarchive reverts both.
	commitSpecs(r.Context(), ws, archiveCommitSubject(req.Path, len(targets)-1), commitPaths...)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusArchived),
	})
}

// UnarchiveSpec reverses a prior archive by reverting the archive commit, which
// restores every spec in the subtree to its pre-archive status losslessly. Falls
// back to a single-spec `archived → drafted` transition when no matching archive
// commit can be found (spec was archived by hand, outside the UI).
func (h *Handler) UnarchiveSpec(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if s.Status != spec.StatusArchived {
		http.Error(w, "spec is not archived", http.StatusUnprocessableEntity)
		return
	}

	ws := findWorkspaceRoot(workspaces, absPath)
	if sha := findArchiveCommit(r.Context(), ws, req.Path); sha != "" {
		_, err := gitcommit.Revert(r.Context(), ws, sha, fmt.Sprintf("%s: unarchive\n\nThis reverts commit %s.", req.Path, sha))
		switch {
		case err == nil:
			answerUnarchived(w, workspaces, req.Path)
			return
		case errors.Is(err, gitcommit.ErrEditsStashed):
			http.Error(w, "the spec is unarchived; your uncommitted edits to it are in the git stash", http.StatusConflict)
			return
		}
		slog.Warn("revert archive commit failed, falling back to single-spec unarchive",
			"path", req.Path, "sha", sha, "err", err)
	}

	// Fallback: single-spec archived → drafted, moving the file back to its
	// live location when it was relocated under .archive/ (e.g. a spec moved by
	// the migration command, which has no per-spec archive commit to revert).
	liveRel, liveAbs := req.Path, absPath
	commitPaths := []string{liveRel}
	if ws != "" {
		archiveRel := spec.ArchivePath(req.Path)
		if _, err := os.Stat(filepath.Join(ws, filepath.FromSlash(archiveRel))); err == nil {
			commitPaths, err = spec.Relocate(ws, archiveRel, liveRel)
			if err != nil {
				http.Error(w, fmt.Sprintf("relocate %s: %v", req.Path, err), http.StatusInternalServerError)
				return
			}
			liveAbs = filepath.Join(ws, filepath.FromSlash(liveRel))
		}
	}
	if err := spec.UpdateFrontmatter(liveAbs, map[string]any{
		"status":  string(spec.StatusDrafted),
		"updated": time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	commitSpecs(r.Context(), ws, liveRel+": unarchive", commitPaths...)
	answerUnarchived(w, workspaces, req.Path)
}

// answerUnarchived answers with the status the spec has now. A reverted archive
// brings back the one it had before.
func answerUnarchived(w http.ResponseWriter, workspaces []string, path string) {
	s, err := spec.ParseFile(findSpecFile(workspaces, path))
	if err != nil {
		http.Error(w, "read the spec: "+err.Error(), http.StatusInternalServerError)
		return
	}
	httpjson.Write(w, http.StatusOK, specTransitionResponse{Path: path, Status: string(s.Status)})
}

// ValidateSpecTransition transitions a spec to validated — the explicit
// "this design is settled" signal. It is the only lifecycle edge that
// otherwise has no server-driven trigger. There is no review gate: validation
// is an intent signal, not a process. The state machine rejects every source
// status but drafted and stale (complete/archived/vague → 422).
func (h *Handler) ValidateSpecTransition(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if err := spec.StatusMachine.Validate(s.Status, spec.StatusValidated); err != nil {
		http.Error(w, fmt.Sprintf("cannot validate spec at status %q (must be drafted)", s.Status),
			http.StatusUnprocessableEntity)
		return
	}

	if err := spec.UpdateFrontmatter(absPath, map[string]any{
		"status":  string(spec.StatusValidated),
		"updated": time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), fmt.Sprintf("%s: mark %s", req.Path, spec.StatusValidated), req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusValidated),
	})
}

// ForceCompleteSpec is the "Mark Complete Without Drift Check" override for a
// spec stuck at testing after the drift tester failed. It transitions
// testing → complete, clears the testing markers, and records the override in
// the Outcome section so history shows the skipped check.
func (h *Handler) ForceCompleteSpec(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if s.Status != spec.StatusTesting {
		http.Error(w, fmt.Sprintf("spec status is %q; only a spec in testing can be force-completed", s.Status),
			http.StatusUnprocessableEntity)
		return
	}

	if err := spec.UpdateFrontmatter(absPath, map[string]any{
		"status":                string(spec.StatusComplete),
		"implementation_commit": nil,
		"testing_pending":       nil,
		"updated":               time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	if err := spec.SetOutcome(absPath, "**Drift: skipped** (override)\n\nMarked complete without a drift check."); err != nil {
		slog.Warn("force-complete: write outcome", "path", req.Path, "err", err)
	}
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), fmt.Sprintf("%s: mark complete (drift check skipped)", req.Path), req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusComplete),
	})
}

// MarkStaleTransition accepts a stale candidate, transitioning the spec to
// stale (e.g. complete → stale) so the explorer surfaces it for re-refinement.
// The state machine rejects illegal sources (vague, archived) with 422.
func (h *Handler) MarkStaleTransition(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if err := spec.StatusMachine.Validate(s.Status, spec.StatusStale); err != nil {
		http.Error(w, fmt.Sprintf("cannot mark spec at status %q stale", s.Status),
			http.StatusUnprocessableEntity)
		return
	}

	if err := spec.UpdateFrontmatter(absPath, map[string]any{
		"status":  string(spec.StatusStale),
		"updated": time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), fmt.Sprintf("%s: mark %s", req.Path, spec.StatusStale), req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusStale),
	})
}

// UnstaleSpec transitions a spec from stale back to drafted — the "re-activate
// for rework" action. The state machine allows stale → drafted; all other
// source statuses are rejected with 422.
func (h *Handler) UnstaleSpec(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if err := spec.StatusMachine.Validate(s.Status, spec.StatusDrafted); err != nil {
		http.Error(w, fmt.Sprintf("cannot unstale spec at status %q (must be stale)", s.Status),
			http.StatusUnprocessableEntity)
		return
	}

	if err := spec.UpdateFrontmatter(absPath, map[string]any{
		"status":  string(spec.StatusDrafted),
		"updated": time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), fmt.Sprintf("%s: mark %s", req.Path, spec.StatusDrafted), req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusDrafted),
	})
}

// DismissStaleCandidate bumps a spec's updated timestamp without changing its
// status — the "I looked, it's fine" action for a stale candidate. The next
// scan ignores commits older than the new timestamp.
func (h *Handler) DismissStaleCandidate(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	s, err := spec.ParseFile(absPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse error: %v", err), http.StatusBadRequest)
		return
	}
	if err := spec.UpdateFrontmatter(absPath, map[string]any{
		"updated": time.Now(),
	}); err != nil {
		http.Error(w, fmt.Sprintf("update frontmatter: %v", err), http.StatusInternalServerError)
		return
	}
	subject := fmt.Sprintf("%s: dismiss stale candidate", req.Path)
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), subject, req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(s.Status),
	})
}

// MigrateSpec converts a free-form, frontmatter-less spec file into a
// lifecycle-managed spec by injecting a frontmatter block (status drafted,
// title from the first H1). The prose body is preserved byte-for-byte. The
// change is committed like other spec mutations. Rejects files that already
// carry frontmatter (nothing to migrate).
func (h *Handler) MigrateSpec(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := httpjson.DecodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	if req.Path == "" {
		http.Error(w, "path must not be empty", http.StatusBadRequest)
		return
	}

	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		http.Error(w, "no workspaces configured", http.StatusInternalServerError)
		return
	}

	absPath := findSpecFile(workspaces, req.Path)
	if absPath == "" {
		http.Error(w, "spec file not found in any workspace", http.StatusNotFound)
		return
	}

	if err := spec.InjectFrontmatter(absPath, spec.ScaffoldOptions{}); err != nil {
		if errors.Is(err, spec.ErrAlreadyHasFrontmatter) {
			http.Error(w, "spec already has frontmatter", http.StatusUnprocessableEntity)
			return
		}
		http.Error(w, fmt.Sprintf("migrate %s: %v", req.Path, err), http.StatusInternalServerError)
		return
	}

	subject := fmt.Sprintf("%s: adopt spec frontmatter", req.Path)
	commitSpecs(r.Context(), findWorkspaceRoot(workspaces, absPath), subject, req.Path)

	httpjson.Write(w, http.StatusOK, specTransitionResponse{
		Path:   req.Path,
		Status: string(spec.StatusDrafted),
	})
}

// activeDispatchedTask reports whether a spec's dispatched task is in an active
// (non-terminal) state that should block archiving, returning that status for
// the rejection message. A nil link, an unparseable id, a missing task, or a
// terminal task (done/failed/cancelled) does not block: the link is then just
// provenance and archiving is safe.
func (h *Handler) activeDispatchedTask(ctx context.Context, id *string) (store.TaskStatus, bool) {
	if id == nil {
		return "", false
	}
	taskID, err := uuid.Parse(*id)
	if err != nil {
		return "", false
	}
	s, ok := h.currentStore()
	if !ok {
		return "", false
	}
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		return "", false // stale linkage: task no longer exists
	}
	switch task.Status {
	case store.TaskStatusDone, store.TaskStatusFailed, store.TaskStatusCancelled:
		return task.Status, false
	default:
		return task.Status, true
	}
}

// archiveTarget bundles a spec's filesystem path, tree-relative path, and
// parsed frontmatter for validation during cascade collection.
type archiveTarget struct {
	absPath string
	relPath string
	spec    *spec.Spec
}

// collectArchiveTargets returns the primary spec plus every descendant spec
// under its companion directory. Already-archived descendants are skipped.
func collectArchiveTargets(primaryAbs, primaryRel string) ([]archiveTarget, error) {
	primary, err := spec.ParseFile(primaryAbs)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", primaryRel, err)
	}
	targets := []archiveTarget{{primaryAbs, primaryRel, primary}}

	// The companion directory for foo.md is foo/ (stripped of .md).
	companion := strings.TrimSuffix(primaryAbs, ".md")
	info, err := os.Stat(companion)
	if err != nil || !info.IsDir() {
		//nolint:nilerr // no companion directory: the primary spec is the only target
		return targets, nil
	}

	err = filepath.WalkDir(companion, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}
		s, err := spec.ParseFile(path)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		if s.Status == spec.StatusArchived {
			return nil
		}
		// Reconstruct the tree-relative path for git staging.
		descendantRel := primaryRel[:len(primaryRel)-3] + path[len(companion):]
		descendantRel = filepath.ToSlash(descendantRel)
		targets = append(targets, archiveTarget{path, descendantRel, s})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return targets, nil
}

// archiveCommitSubject is the unique subject used for archive commits so
// unarchive can locate them via `git log --grep`. Descendant count is
// informational only — the grep pattern matches the fixed prefix.
func archiveCommitSubject(relPath string, descendants int) string {
	if descendants <= 0 {
		return fmt.Sprintf("%s: archive", relPath)
	}
	return fmt.Sprintf("%s: archive (1 + %d descendants)", relPath, descendants)
}

// archiveCommitSubjectPrefix is the pinned prefix used to locate the archive
// commit for a given spec path during unarchive.
func archiveCommitSubjectPrefix(relPath string) string {
	return relPath + ": archive"
}

// commitSpecs commits the given files of the workspace ws, so that a change to
// a spec is recorded in git. A failure is logged, because the specs already say
// what was asked for.
func commitSpecs(ctx context.Context, ws, subject string, relPaths ...string) {
	if _, err := gitcommit.Files(ctx, ws, subject, relPaths); err != nil {
		slog.Warn("commit spec change", "workspace", ws, "subject", subject, "err", err)
	}
}

// commitSpecFiles commits the specs at the given absolute paths, in one commit
// for each workspace they are in. verb says what was done to them.
func commitSpecFiles(ctx context.Context, workspaces []string, verb string, absPaths []string) {
	byWorkspace := map[string][]string{}
	for _, abs := range absPaths {
		ws := findWorkspaceRoot(workspaces, abs)
		rel, err := filepath.Rel(ws, abs)
		if ws == "" || err != nil {
			slog.Warn("commit spec change: the file is in no workspace", "path", abs, "err", err)
			continue
		}
		byWorkspace[ws] = append(byWorkspace[ws], filepath.ToSlash(rel))
	}
	for ws, rels := range byWorkspace {
		subject := rels[0] + ": " + verb
		if len(rels) > 1 {
			subject = fmt.Sprintf("specs: %s %d specs", verb, len(rels))
		}
		commitSpecs(ctx, ws, subject, rels...)
	}
}

// findArchiveCommit looks up the most recent commit whose subject begins with
// `<relPath>: archive`. Returns empty string if none is found.
func findArchiveCommit(ctx context.Context, ws, relPath string) string {
	if ws == "" {
		return ""
	}
	// `--grep` uses a regex; anchor the start and escape the spec path so a
	// path with regex metachars (unlikely but possible) doesn't confuse it.
	prefix := archiveCommitSubjectPrefix(relPath)
	pattern := "^" + regexp.QuoteMeta(prefix)
	out, err := cmdexec.Git(ws,
		"log", "--format=%H", "-1", "--grep", pattern, "--", relPath).
		WithContext(ctx).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

type specTransitionRequest struct {
	Action string `json:"action,omitempty"` // discriminator from SpecTransition; ignored here
	Path   string `json:"path"`
}

type specTransitionResponse struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}
