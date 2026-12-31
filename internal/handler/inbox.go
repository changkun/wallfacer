// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// An Inbox is what goes no further without the person, over all their workspaces.
//
//ts:export
type Inbox struct {
	Items  []InboxItem `json:"items"`  // the newest first
	Unread []string    `json:"unread"` // the workspaces of which something could not be read
}

// An InboxItem is one thing that waits for the person. Below the page that it opens it has what
// the button for its usual step needs, which depends on its kind.
//
//ts:export
type InboxItem struct {
	ID        string    `json:"id"` // no other item of its workspace has it, and it is the same as long as this waits
	Kind      InboxKind `json:"kind"`
	Workspace string    `json:"workspace"`
	// Project is null where it belongs to none, as a branch or a release does.
	Project *InboxProject `json:"project"`
	Title   string        `json:"title"`
	Why     string        `json:"why"`
	At      time.Time     `json:"at"`   // since when
	Path    string        `json:"path"` // the page of the console on which it is

	// Repository is where it is, and null for what is about a task, a note or the team alone.
	Repository *InboxRepository `json:"repository"`
	// Task is the one that waits, with which the console says why as it does on the board.
	Task       *store.Task             `json:"task,omitzero"`
	Change     *shipping.Coming        `json:"change,omitzero"`
	Failure    *shipping.FailureNote   `json:"failure,omitzero"`
	Release    *shipping.FailedRelease `json:"release,omitzero"`
	Deployment *shipping.Deployed      `json:"deployment,omitzero"`
	Hook       *store.HookRun          `json:"hook,omitzero"`
	Error      *shipping.ErrorNote     `json:"error,omitzero"`
	// Event is what an issue or an error is as long as it is no task. An error has none before an
	// agent has read it, or when none is to do that.
	Event *InboxEvent `json:"event,omitzero"`
}

// InboxKind is what an item is about.
//
//ts:export
type InboxKind string

// The kinds of items.
const (
	InboxTask       InboxKind = "task"       // it is ready, asks, failed, or was stopped
	InboxMessage    InboxKind = "message"    // somebody wrote about a task
	InboxHooks      InboxKind = "hooks"      // those of a repository are not allowed yet
	InboxChange     InboxKind = "change"     // a pull request to merge, to update or to review, or whose agent is to be told something
	InboxBranch     InboxKind = "branch"     // its checks fail
	InboxDeployment InboxKind = "deployment" // it needs an approval
	InboxRelease    InboxKind = "release"    // it was not made
	InboxHook       InboxKind = "hook"       // it failed after a release
	InboxError      InboxKind = "error"      // of the released app
	InboxIssue      InboxKind = "issue"      // it has a label for which a task is to be made
	InboxPaused     InboxKind = "paused"     // nothing can be merged into a folder
	InboxNote       InboxKind = "note"       // it has proposals to decide on
	InboxTeam       InboxKind = "team"       // somebody asks the person to take a task, or has done something with one of theirs
)

// InboxProject is enough of a project to show it. The ID of the first one is empty.
//
//ts:export
type InboxProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// InboxRepository is enough of a repository to show it and to act on it.
//
//ts:export
type InboxRepository struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
	Branch string `json:"branch"` // is empty where nothing depends on it
}

var failInboxNotRead = newFailure(http.StatusInternalServerError, "inbox_not_read",
	"The Inbox could not be loaded. See the server log.")

// GetInbox answers with what waits for the person.
func (h *Handler) GetInbox(w http.ResponseWriter, r *http.Request) {
	inbox, err := h.Inbox(r.Context(), time.Now())
	if err != nil {
		fail(w, r, failInboxNotRead, err)
		return
	}
	reply.JSON(w, http.StatusOK, inbox)
}

// Inbox collects what waits for the person whom ctx names. A workspace that cannot be read,
// such as one on a disk that is not connected, does not keep the others from it.
func (h *Handler) Inbox(ctx context.Context, now time.Time) (Inbox, error) {
	inbox := Inbox{Items: []InboxItem{}}
	var err error
	inbox.Unread, err = h.eachWorkspace(ctx, func(id string) error {
		needs, err := h.waitingIn(ctx, id)
		for _, n := range needs {
			// What still ends by itself does not need them yet. The clock of a host can be ahead.
			if (n.after == 0 || now.Sub(n.At) >= n.after) && (n.until.IsZero() || now.Before(n.until)) {
				inbox.Items = append(inbox.Items, n.InboxItem)
			}
		}
		return err
	})
	slices.SortFunc(inbox.Items, func(a, b InboxItem) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
	})
	return inbox, err
}

// eachWorkspace calls fn with each workspace that the person whom ctx names can work in, and
// returns those in which it failed. One of which only the history is left is none of them.
func (h *Handler) eachWorkspace(ctx context.Context, fn func(id string) error) (failed []string, err error) {
	failed = []string{}
	list, err := h.workspace.ListWorkspaces(callerFrom(ctx))
	if err != nil {
		return failed, fmt.Errorf("list the workspaces: %w", err)
	}
	for _, ws := range list {
		if ws.Dormant {
			continue
		}
		err := fn(ws.ID)
		if h.atRest.isNews(ws.ID, err) && ctx.Err() == nil {
			logger.Handler.WarnContext(ctx, "not all is known of what waits in a workspace", "workspace", ws.ID, "error", err)
		}
		if err != nil {
			failed = append(failed, ws.ID)
		}
	}
	return failed, nil
}
