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
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/workspace"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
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
	HasServer() bool // a comment server is configured; without one nothing connects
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

// coordinationState is what a person has to know about the connection.
//
//ts:export CoordinationState
type coordinationState string

const (
	coordinationNoServer   coordinationState = "no-server" // WALLFACER_COORDINATION_URL is not set
	coordinationSignedOut  coordinationState = "signed-out"
	coordinationOptedOut   coordinationState = "opted-out"
	coordinationConnected  coordinationState = "connected"
	coordinationRefused    coordinationState = "unauthorized" // the user has to sign in again
	coordinationConnecting coordinationState = "connecting"
)

// coordinationStatus has nothing but State when no comment server is
// configured, and nothing at all when this server never shares comments.
//
//ts:export CoordinationStatus
type coordinationStatus struct {
	Available    bool              `json:"available"`
	OptedIn      bool              `json:"opted_in"`
	SignedIn     bool              `json:"signed_in"`
	Connected    bool              `json:"connected"`
	AuthRejected bool              `json:"auth_rejected"`
	State        coordinationState `json:"state,omitzero"`
}

// GetCoordinationStatus reports whether comments on specs are shared, and what
// is missing when they are not.
func (h *Handler) GetCoordinationStatus(w http.ResponseWriter, _ *http.Request) {
	t := h.coordinationToggle()
	if t == nil {
		writeCommentJSON(w, coordinationStatus{})
		return
	}
	// Whether somebody is signed in is not asked: that costs a request to the
	// identity service for a token with nowhere to go.
	if !t.HasServer() {
		writeCommentJSON(w, coordinationStatus{State: coordinationNoServer})
		return
	}
	status := coordinationStatus{
		Available:    true,
		OptedIn:      t.OptedIn(),
		SignedIn:     t.SignedIn(),
		Connected:    t.Connected(),
		AuthRejected: t.AuthRejected(),
	}
	// The first thing the user has to do comes first.
	switch {
	case !status.SignedIn:
		status.State = coordinationSignedOut
	case !status.OptedIn:
		status.State = coordinationOptedOut
	case status.Connected:
		status.State = coordinationConnected
	case status.AuthRejected:
		status.State = coordinationRefused
	default:
		status.State = coordinationConnecting
	}
	writeCommentJSON(w, status)
}

type coordinationOptInRequest struct {
	Enabled bool `json:"enabled"`
}

//ts:export CoordinationOptIn
type coordinationOptInResponse struct {
	OptedIn bool `json:"opted_in"`
}

// SetCoordinationOptIn flips the coordination opt-in. Body {"enabled": bool}.
func (h *Handler) SetCoordinationOptIn(w http.ResponseWriter, r *http.Request) {
	t := h.coordinationToggle()
	if t == nil {
		fail(w, r, failCommentsUnavailable, nil)
		return
	}
	req, ok := decodeBody[coordinationOptInRequest](w, r)
	if !ok {
		return
	}
	t.SetOptedIn(req.Enabled)
	writeCommentJSON(w, coordinationOptInResponse{OptedIn: req.Enabled})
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
//
//ts:export SpecCommentThread
type specCommentThread struct {
	speccomment.Thread
	Line     int  `json:"line"`     // 1-based current line, 0 when orphaned
	Orphaned bool `json:"orphaned"` // anchor could not be resolved against the body
	Outdated bool `json:"outdated"` // the spec file changed since the comment was made (advisory)
}

//ts:export SpecCommentList
type specCommentList struct {
	Threads []specCommentThread `json:"threads"`
}

// ListSpecComments returns the comment threads for every repo the visible
// workspaces map to, each repositioned against the current spec body. The
// browser filters by spec path for the inline view and uses the orphaned set for
// the triage list. Repo identity is resolved here (instance-side), never sent by
// the browser.
func (h *Handler) ListSpecComments(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		writeCommentJSON(w, specCommentList{Threads: []specCommentThread{}})
		return
	}
	repoToRoot := h.repoRoots(r)
	out := []specCommentThread{}
	for repo, root := range repoToRoot {
		for _, t := range relay.ThreadsForRepo(repo) {
			out = append(out, repositionThread(t, root))
		}
	}
	writeCommentJSON(w, specCommentList{Threads: out})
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
	failCommentsUnavailable = newFailure(http.StatusServiceUnavailable, "spec_comments_unavailable",
		"Comments on specs are not connected. Turn them on in Plan, below a spec, and sign in.")
	failCommentServerMissing = newFailure(http.StatusServiceUnavailable, "spec_comments_no_server",
		"Comments on specs need a comment server, and none is set up. The guide says how to add one, on the page about Plan.")
	failSpecCommentAction = newFailure(http.StatusBadRequest, "spec_comment_action_unknown",
		"The request does not say what to do with the comment. Reload the page and try again.")
	failSpecWithoutRemote = newFailure(http.StatusBadRequest, "spec_without_remote",
		"Comments are shared through the git remote of the folder, and this folder has none. Add a remote to it first.")
	failSpecCommentNotSent = newFailure(http.StatusBadGateway, "spec_comment_not_sent",
		"The comment could not be sent. Wait a moment, then try again.")
	failSpecCommentNotFound = newFailure(http.StatusNotFound, "spec_comment_not_found",
		"This comment does not exist any more. Reload the comments and try again.")
)

// notConnected is the failure of a comment that cannot be sent for want of a
// connection.
func (h *Handler) notConnected() failure {
	if t := h.coordinationToggle(); t != nil && !t.HasServer() {
		return failCommentServerMissing
	}
	return failCommentsUnavailable
}

// SubmitSpecComment sends an op of the browser to the coordinator, which decides:
// it gives out the ids, adds who wrote the comment and sends the result back to
// every instance. The answer 202 says that the op is on its way.
func (h *Handler) SubmitSpecComment(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		fail(w, r, failCommentsUnavailable, nil)
		return
	}
	req, ok := decodeBody[submitSpecCommentReq](w, r)
	if !ok {
		return
	}
	event, refused := h.commentEvent(r, relay, *req)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	if err := relay.Submit(event); errors.Is(err, ErrCoordinatorUnavailable) {
		fail(w, r, h.notConnected(), err)
		return
	} else if err != nil {
		fail(w, r, failSpecCommentNotSent, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// commentEvent builds what is sent for an op.
func (h *Handler) commentEvent(r *http.Request, relay *CommentRelay, req submitSpecCommentReq) (speccomment.Event, *refusal) {
	event := speccomment.Event{Op: req.Op}
	switch req.Op {
	case speccomment.OpCreate:
		return h.newThreadEvent(r, req)
	case speccomment.OpReply:
		event.Comment = &speccomment.Comment{ThreadID: req.ThreadID, ParentID: req.ParentID, Body: req.Body}
	case speccomment.OpResolve, speccomment.OpReopen, speccomment.OpOutdated:
		event.Thread = &speccomment.Thread{ID: req.ThreadID}
	default:
		return event, &refusal{failure: failSpecCommentAction}
	}
	// The spec of an existing thread may be deleted or moved.
	if event.Repo = h.repoOfThread(r, relay, req.ThreadID); event.Repo == "" {
		return event, &refusal{failure: failSpecCommentNotFound}
	}
	return event, nil
}

// newThreadEvent builds the op for a comment on lines of a spec.
func (h *Handler) newThreadEvent(r *http.Request, req submitSpecCommentReq) (speccomment.Event, *refusal) {
	if req.Spec == "" {
		return speccomment.Event{}, &refusal{failure: failSpecPathMissing}
	}
	repo, root, ok := h.resolveSpecRepo(r, req.Spec)
	if !ok {
		return speccomment.Event{}, &refusal{failure: failSpecNotFound}
	}
	if repo == "" {
		return speccomment.Event{}, &refusal{failure: failSpecWithoutRemote}
	}
	path, _ := specFilePath(root, req.Spec)
	source, err := os.ReadFile(path)
	if err != nil {
		return speccomment.Event{}, &refusal{failure: failSpecNotFound, cause: err}
	}
	body, err := spec.BodyForAnchoring(source, req.Spec)
	if err != nil {
		return speccomment.Event{}, &refusal{failure: failSpecUnreadable, cause: err, details: map[string]any{"spec_path": req.Spec}}
	}
	anchor := spec.ComputeAnchor(body, req.StartLine, req.EndLine)
	anchor.CommitSHA, anchor.BlobSHA = gitHead(root), gitBlobSHA(root, path)
	return speccomment.Event{Op: req.Op, Repo: repo, Thread: &speccomment.Thread{
		SpecPath: req.Spec,
		Anchor:   anchor,
		Comments: []speccomment.Comment{{Body: req.Body}},
	}}, nil
}

// StreamSpecComments is the browser SSE stream for spec-comment events. The
// relay broadcasts every coordinator op here, so a teammate's comment appears
// without a reload.
func (h *Handler) StreamSpecComments(w http.ResponseWriter, r *http.Request) {
	relay := h.relay()
	if relay == nil {
		fail(w, r, failCommentsUnavailable, nil)
		return
	}
	stream, ok := openStream(w, r)
	if !ok {
		return
	}

	id, ch := relay.Subscribe()
	defer relay.Unsubscribe(id)
	stream.Flush()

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
// spec.Find); SubmitSpecComment reads the resolved file directly.
func containedJoin(root string, parts ...string) (string, bool) {
	p, err := relpath.Join(root, filepath.Join(parts...))
	return p, err == nil
}

// gitHead returns the commit that the folder is at. Like gitBlobSHA it returns
// nothing outside a repository; an anchor is found by its text and has the
// hashes only to show whether the spec has changed.
func gitHead(root string) string { return gitLine(root, "rev-parse", "HEAD") }

// gitBlobSHA returns the hash of a file's present content.
func gitBlobSHA(root, path string) string { return gitLine(root, "hash-object", path) }

func gitLine(root string, args ...string) string {
	out, err := cmdexec.Git(root, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}
