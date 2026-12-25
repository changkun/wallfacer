// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/workspace"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/speccomment"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// SetCommentRelay attaches the instance-side spec-comment relay. Without it the
// comment endpoints report coordination unavailable (the feature is off).
func (h *Handler) SetCommentRelay(r *CommentRelay) {
	h.snapshotMu.Lock()
	h.commentRelay = r
	h.snapshotMu.Unlock()
}

// CoordinationToggle is the runtime opt-in gate, set once at startup. The
// settings endpoints read and flip it; the connector re-reads it every cycle.
// Connected and SignedIn surface live state for the status indicator.
type CoordinationToggle interface {
	OptedIn() bool
	SetOptedIn(bool)
	Connected() bool    // the outbound WebSocket to the coordinator is live
	SignedIn() bool     // a usable token exists for the connection
	AuthRejected() bool // the coordinator is refusing the token (401/403)
}

// SetCoordinationToggle attaches the coordination opt-in gate.
func (h *Handler) SetCoordinationToggle(t CoordinationToggle) {
	h.snapshotMu.Lock()
	h.coordToggle = t
	h.snapshotMu.Unlock()
}

// SetCoordinationLogout attaches the sign-out hook that clears the coordination
// token, so logging out of the board stops the connector (the WebSocket drops on
// the next gate recheck and never re-dials without a token). Without it, logout
// clears only the browser cookie and the connector keeps pulling into the relay.
func (h *Handler) SetCoordinationLogout(fn func()) {
	h.snapshotMu.Lock()
	h.coordLogout = fn
	h.snapshotMu.Unlock()
}

// coordinationLogout returns the configured sign-out hook, or nil.
func (h *Handler) coordinationLogout() func() {
	h.snapshotMu.RLock()
	defer h.snapshotMu.RUnlock()
	return h.coordLogout
}

func (h *Handler) coordinationToggle() CoordinationToggle {
	h.snapshotMu.RLock()
	defer h.snapshotMu.RUnlock()
	return h.coordToggle
}

// GetCoordinationStatus reports whether coordination is opted in. The browser
// uses it to render the settings switch and decide whether to show the comment
// UI.
func (h *Handler) GetCoordinationStatus(w http.ResponseWriter, _ *http.Request) {
	t := h.coordinationToggle()
	if t == nil {
		writeCommentJSON(w, map[string]any{"available": false})
		return
	}
	// state summarizes the connection for the UI: the precedence is what a human
	// would want to see and act on (sign in, then opt in, then it connects).
	var state string
	switch {
	case !t.SignedIn():
		state = "signed-out"
	case !t.OptedIn():
		state = "opted-out"
	case t.Connected():
		state = "connected"
	case t.AuthRejected():
		// Opted in and a token exists, but the coordinator refuses it (expired or
		// wrong audience). Distinct from "connecting" so the UI shows a fixable
		// auth error instead of an endless spinner.
		state = "unauthorized"
	default:
		state = "connecting"
	}
	writeCommentJSON(w, map[string]any{
		"available":     true,
		"opted_in":      t.OptedIn(),
		"signed_in":     t.SignedIn(),
		"connected":     t.Connected(),
		"auth_rejected": t.AuthRejected(),
		"state":         state,
	})
}

// SetCoordinationOptIn flips the coordination opt-in. Body {"enabled": bool}.
func (h *Handler) SetCoordinationOptIn(w http.ResponseWriter, r *http.Request) {
	t := h.coordinationToggle()
	if t == nil {
		http.Error(w, "coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.UnmarshalRead(r.Body, &req, jsonopt.Read); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	t.SetOptedIn(req.Enabled)
	writeCommentJSON(w, map[string]any{"opted_in": req.Enabled})
}

func (h *Handler) relay() *CommentRelay {
	h.snapshotMu.RLock()
	defer h.snapshotMu.RUnlock()
	return h.commentRelay
}

// specCommentThread is a thread plus its display-time reposition result: the
// current line its anchor resolves to in the live spec body, and whether the
// anchor was lost (orphaned). Reposition runs instance-side on each load, the
// portable content-hash path; the coordinator holds no source and never does it.
type specCommentThread struct {
	speccomment.Thread
	Line     int  `json:"line"`     // 1-based current line, 0 when orphaned
	Orphaned bool `json:"orphaned"` // anchor could not be resolved against the body
	Outdated bool `json:"outdated"` // the spec file changed since the comment was made (advisory)
}

// ListSpecComments returns the comment threads for every repo the visible
// workspaces map to, each repositioned against the current spec body. The
// browser filters by spec path for the inline view and uses the orphaned set for
// the triage list. Repo identity is resolved here (instance-side), never sent by
// the browser.
func (h *Handler) ListSpecComments(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		writeCommentJSON(w, map[string]any{"threads": []specCommentThread{}})
		return
	}
	repoToRoot := h.repoRoots(r)
	out := []specCommentThread{}
	for repo, root := range repoToRoot {
		for _, t := range relay.ThreadsForRepo(repo) {
			out = append(out, repositionThread(t, root))
		}
	}
	writeCommentJSON(w, map[string]any{"threads": out})
}

// writeCommentJSON writes v as a JSON 200 response.
func writeCommentJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.MarshalWrite(w, v, jsonopt.Write)
}

// submitSpecCommentReq is the browser's op. A create names the spec, relative to
// the workspace's specs directory, and the lines of its source that were
// selected. Every other op names the thread and needs no spec.
type submitSpecCommentReq struct {
	Op        string `json:"op"`
	Spec      string `json:"spec,omitempty"`
	Body      string `json:"body,omitempty"`
	ThreadID  string `json:"thread_id,omitempty"`
	ParentID  string `json:"parent_id,omitempty"`
	StartLine int    `json:"start_line,omitzero"`
	EndLine   int    `json:"end_line,omitzero"`
}

var (
	failSpecNotFound = newFailure(http.StatusNotFound, "spec_not_found",
		"This spec does not exist or was moved.")
	failSpecCommentNotFound = newFailure(http.StatusNotFound, "spec_comment_not_found",
		"This comment does not exist any more. Reload the comments and try again.")
)

// SubmitSpecComment forwards a browser-initiated op (create/reply/resolve/
// reopen/outdated) up the coordination connection. The coordinator is authoritative: it
// mints ids, stamps the principal, and echoes the result back down, which the
// relay applies and streams to browsers. This handler builds the wire op only.
func (h *Handler) SubmitSpecComment(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		http.Error(w, "coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	var req submitSpecCommentReq
	if err := json.UnmarshalRead(r.Body, &req, jsonopt.Read); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Op == speccomment.OpCreate && req.Spec == "" {
		http.Error(w, "spec required", http.StatusBadRequest)
		return
	}
	ev := speccomment.Event{Op: req.Op}
	switch req.Op {
	case speccomment.OpCreate:
		repo, root, ok := h.resolveSpecRepo(r, req.Spec)
		if !ok {
			fail(w, r, failSpecNotFound, nil)
			return
		}
		if repo == "" {
			// Spec-comment threads are keyed by git remote (the cross-machine join
			// key), so the spec's workspace folder must have one. Say so plainly:
			// this is the honest boundary for a local-only checkout, not a transient
			// failure the user can retry away.
			http.Error(w, "spec comments need a git remote on the spec's workspace folder; none was found", http.StatusBadRequest)
			return
		}
		ev.Repo = repo
		full, found := specFilePath(root, req.Spec)
		if !found {
			http.Error(w, "spec not found", http.StatusNotFound)
			return
		}
		body, err := os.ReadFile(full)
		if err != nil {
			http.Error(w, "spec not found", http.StatusNotFound)
			return
		}
		specBody, err := spec.BodyForAnchoring(body, req.Spec)
		if err != nil {
			http.Error(w, "spec parse failed", http.StatusUnprocessableEntity)
			return
		}
		anchor := spec.ComputeAnchor(specBody, req.StartLine, req.EndLine)
		// Advisory git metadata: the commit the body was at and the file's blob,
		// for "view as of" and the outdated signal. Empty when not in git (the
		// anchor still resolves on content hash).
		anchor.CommitSHA, anchor.BlobSHA = gitObjectSHAs(root, req.Spec)
		ev.Thread = &speccomment.Thread{
			SpecPath: req.Spec,
			Anchor:   anchor,
			Comments: []speccomment.Comment{{Body: req.Body}},
		}
	case speccomment.OpReply:
		ev.Comment = &speccomment.Comment{ThreadID: req.ThreadID, ParentID: req.ParentID, Body: req.Body}
	case speccomment.OpResolve, speccomment.OpReopen, speccomment.OpOutdated:
		ev.Thread = &speccomment.Thread{ID: req.ThreadID}
	default:
		http.Error(w, "unsupported op", http.StatusBadRequest)
		return
	}
	if req.Op != speccomment.OpCreate {
		// The spec of an existing thread may be deleted or moved.
		if ev.Repo = h.repoOfThread(r, relay, req.ThreadID); ev.Repo == "" {
			fail(w, r, failSpecCommentNotFound, nil)
			return
		}
	}

	if err := relay.Submit(ev); err != nil {
		if errors.Is(err, ErrCoordinatorUnavailable) {
			http.Error(w, "coordination unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "submit failed", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// StreamSpecComments is the browser SSE stream for spec-comment events. The
// relay broadcasts every coordinator op here, so a teammate's comment appears
// without a reload.
func (h *Handler) StreamSpecComments(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		http.Error(w, "stream unavailable", http.StatusServiceUnavailable)
		return
	}
	stream, ok := openStream(w, r)
	if !ok {
		return
	}

	id, ch := relay.Subscribe()
	defer relay.Unsubscribe(id)
	stream.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if err := stream.JSON("spec-comment", ev); err != nil {
				return
			}
		}
	}
}

// repoRoots maps each visible workspace's normalized git remote to its root
// folder. A workspace with no remote contributes nothing (local-only, never
// joins collaboration).
func (h *Handler) repoRoots(r *http.Request) map[string]string {
	out := make(map[string]string)
	for _, ws := range h.visibleWorkspaces(r.Context()) {
		repo := coordinator.RepoKey(ws)
		if repo != "" {
			out[repo] = ws
		}
	}
	return out
}

// repoOfThread returns the remote of the visible workspace that the thread
// belongs to, or "" when no visible one has it.
func (h *Handler) repoOfThread(r *http.Request, relay *CommentRelay, id string) string {
	for repo := range h.repoRoots(r) {
		if slices.ContainsFunc(relay.ThreadsForRepo(repo), func(t speccomment.Thread) bool { return t.ID == id }) {
			return repo
		}
	}
	return ""
}

// resolveSpecRepo finds the repo and workspace root for a spec path by locating
// the visible workspace that contains the spec file (either path convention).
//
// When several visible folders contain the same spec (a multi-folder workspace,
// or a folder nested under a parent that is also a workspace), prefer the one
// that has a git remote: spec-comment threads are keyed by remote, so the
// remote-bearing folder is the collaboration identity. Matching the first folder
// blindly can pick a remote-less checkout and reject every op with "no git
// remote". Falls back to the first match (empty repo) only when none has one.
func (h *Handler) resolveSpecRepo(r *http.Request, specPath string) (repo, root string, ok bool) {
	for _, ws := range h.visibleWorkspaces(r.Context()) {
		if _, found := specFilePath(ws, specPath); !found {
			continue
		}
		remote := coordinator.RepoKey(ws)
		if remote != "" {
			return remote, ws, true
		}
		if !ok { // remember the first (remote-less) match as a fallback
			root, ok = ws, true
		}
	}
	return repo, root, ok
}

// repositionThread recomputes a thread's anchor against the current spec body
// (the content-hash path). A thread whose anchor is lost is marked orphaned; the
// browser drops it from the inline view and surfaces it in the triage list.
func repositionThread(t speccomment.Thread, root string) specCommentThread {
	if t.Status == speccomment.StatusOutdated {
		return specCommentThread{Thread: t}
	}
	full, found := specFilePath(root, t.SpecPath)
	if !found {
		return specCommentThread{Thread: t, Orphaned: true}
	}
	body, err := os.ReadFile(full)
	if err != nil {
		return specCommentThread{Thread: t, Orphaned: true}
	}
	specBody, err := spec.BodyForAnchoring(body, t.SpecPath)
	if err != nil {
		return specCommentThread{Thread: t, Orphaned: true}
	}
	newAnchor, line, ok := spec.Reposition(specBody, t.Anchor)
	if !ok {
		return specCommentThread{Thread: t, Orphaned: true}
	}
	t.Anchor = newAnchor
	// Outdated is advisory: the file content changed since the comment was made,
	// even if the anchored line still resolves. It is the repo-out-of-sync hint.
	outdated := false
	if t.Anchor.BlobSHA != "" {
		if blob := gitBlobSHA(root, full); blob != "" && blob != t.Anchor.BlobSHA {
			outdated = true
		}
	}
	return specCommentThread{Thread: t, Line: line, Outdated: outdated}
}

// specFilePath resolves a spec path to an absolute file under root, tolerant of
// either convention: the frontend's focusedSpecPath is workspace-relative WITH
// the leading "specs/" (e.g. "specs/cloud/x.md"), while the spec-tree node path
// omits it ("cloud/x.md"). Try the path as-is first, then under specs/. Returns
// ok=false when neither exists.
func specFilePath(root, specPath string) (string, bool) {
	if p, ok := containedJoin(root, specPath); ok && workspace.FileExists(p) {
		return p, true
	}
	if p, ok := containedJoin(root, "specs", specPath); ok && workspace.FileExists(p) {
		return p, true
	}
	return "", false
}

// containedJoin joins root with parts and returns the cleaned path only when it
// stays within root. A browser-supplied spec path is attacker-controlled, so a
// "../" escape must not resolve to a file outside the workspace tree (matching
// findSpecFile's guard); SubmitSpecComment reads the resolved file directly.
func containedJoin(root string, parts ...string) (string, bool) {
	p, err := relpath.Join(root, filepath.Join(parts...))
	return p, err == nil
}

// gitBlobSHA returns the working-tree blob hash of an already-resolved spec file
// path under root, for advisory anchor metadata. Empty when the path is not in a
// git repo or the command fails. Unlike gitObjectSHAs it skips `git rev-parse
// HEAD` and the path re-resolution, so the per-thread reposition loop (which
// already holds full and only consumes the blob) avoids a wasted subprocess and
// stat per thread on every list/reconcile.
func gitBlobSHA(root, full string) string {
	if out, err := cmdexec.Git(root, "hash-object", full).Output(); err == nil {
		return strings.TrimSpace(out)
	}
	return ""
}

// gitObjectSHAs returns the current HEAD commit and the working-tree blob hash
// of the spec file under root, for advisory anchor metadata. Either is empty
// when the path is not in a git repo or the command fails; the content-hash
// anchor never depends on them.
func gitObjectSHAs(root, specPath string) (commit, blob string) {
	full, ok := specFilePath(root, specPath)
	if !ok {
		return "", ""
	}
	if out, err := cmdexec.Git(root, "rev-parse", "HEAD").Output(); err == nil {
		commit = strings.TrimSpace(out)
	}
	if out, err := cmdexec.Git(root, "hash-object", full).Output(); err == nil {
		blob = strings.TrimSpace(out)
	}
	return commit, blob
}
