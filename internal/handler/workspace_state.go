// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"reflect"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/workspace"
)

// workspaceState is what the console needs to know about the workspace that it
// shows, apart from its tasks.
//
//ts:export WorkspaceState
type workspaceState struct {
	Workspace     workspaceDTO       `json:"workspace"`
	ParallelLimit int                `json:"parallel_limit"` // how many of its tasks run at once, 0 for any number
	Automation    automationSwitches `json:"automation"`
	// AutomationRows has the switches of these that can do something here, by their names.
	AutomationRows []string `json:"automation_rows"`
	// GitHub has the pages of its repositories there.
	GitHub []string `json:"github"`
	// Local are the folders without a remote: their work is merged on this computer, whatever is
	// chosen for the workspace.
	Local []string `json:"local"`
	// Linear is whether the person has connected it, also when Linear no longer accepts that.
	Linear        bool                 `json:"linear"`
	WatcherHealth []watcherHealthEntry `json:"watcher_health"`
	// UnreadTasks are the folders of the tasks that are on the disk and cannot be read. No
	// list has them.
	UnreadTasks []string `json:"unread_tasks"`
	// Pages is the folder in which Wallfacer keeps the pages of the workspace. The files in it
	// are read and changed like those of its own folders.
	Pages string `json:"pages"`
}

// GetWorkspace returns the workspace with its settings and the state of its
// automation.
func (b *Board) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.state(r))
}

// sendWorkspace sends the state of the workspace unless the client knows it.
func (s *boardStream) sendWorkspace(r *http.Request) error {
	now := s.state(r)
	if s.shown != nil && reflect.DeepEqual(*s.shown, now) {
		return nil
	}
	s.shown = &now
	return s.out.JSON("workspace", now)
}

// state returns the workspace as the person who asks sees it.
func (b *Board) state(r *http.Request) workspaceState {
	state := workspaceState{
		Workspace:      b.workspaceDTO(r, b.record()),
		Automation:     b.automationSwitches(),
		AutomationRows: b.automationRows(r.Context()),
		GitHub:         b.pagesOnGitHub(),
		Local:          []string{},
		WatcherHealth:  make([]watcherHealthEntry, 0, len(b.breakers)),
		UnreadTasks:    b.store.UnreadTasks(),
		Pages:          b.pages().Dir(),
	}
	for _, folder := range b.Folders() {
		if !gitorigin.IsSet(r.Context(), folder) {
			state.Local = append(state.Local, folder)
		}
	}
	if b.linear != nil {
		status, err := b.linear.Status()
		if err != nil {
			logger.Handler.WarnContext(r.Context(), "it is not known whether Linear is connected", "error", err)
		}
		state.Linear = status.Connected
	}
	if limit := b.maxConcurrentTasks(); limit != unlimitedTasks {
		state.ParallelLimit = limit
	}
	for _, name := range []string{"auto-promote", "auto-retry", "auto-test", "auto-submit", "auto-review", "host", "issues", "errors", "release"} {
		state.WatcherHealth = append(state.WatcherHealth, b.breakers[name].healthEntry(name))
	}
	return state
}

// automationSwitches says what the automation of a workspace does by itself, as a person
// has chosen it. A rule of the organization can be against it, see [boardRules].
//
//ts:export AutomationSwitches
type automationSwitches struct {
	Autoimplement bool `json:"autoimplement"`
	Autotest      bool `json:"autotest"`
	Autosubmit    bool `json:"autosubmit"`
	Review        bool `json:"review"`
	// Repair sends the agent what the host says about its work: checks that fail, conflicts,
	// and reviews of people who may write to the repository.
	Repair bool `json:"repair"`
	// Errors makes a task of each new error in production.
	Errors bool `json:"errors"`
	// Issues makes a task of each issue that has the label.
	Issues     bool   `json:"issues"`
	IssueLabel string `json:"issue_label"` // kept while the switch is off
	// Release is when releases are made of what has passed its checks.
	Release shipchoice.Rhythm `json:"release"`
}

func (b *Board) automationSwitches() automationSwitches {
	return automationSwitches{
		Autoimplement: b.autoimplement.Load(),
		Autotest:      b.autotest.Load(),
		Autosubmit:    b.autosubmit.Load(),
		Review:        b.reviewChosen(),
		Repair:        b.repairs.Load(),
		Errors:        b.errorsSince.Load() != nil,
		Issues:        b.takesIssues.Load(),
		IssueLabel:    value(b.issueLabel.Load()),
		Release:       b.releasesAlone().When(),
	}
}

// UpdateAutomation sets the switches of the workspace that the body has, and
// returns all of them. What was switched on starts at once.
func (b *Board) UpdateAutomation(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Autoimplement *bool   `json:"autoimplement"`
		Autotest      *bool   `json:"autotest"`
		Autosubmit    *bool   `json:"autosubmit"`
		Review        *bool   `json:"review"`
		Repair        *bool   `json:"repair"`
		Errors        *bool   `json:"errors"`
		Issues        *bool   `json:"issues"`
		IssueLabel    *string `json:"issue_label"`

		Release *shipchoice.Rhythm `json:"release"`
	}](w, r)
	if !ok {
		return
	}
	if value(req.Review) && !wadversarial.Supported.Load() {
		fail(w, r, failReviewUnsupported, nil)
		return
	}
	if req.Release != nil && !req.Release.IsKnown() {
		fail(w, r, failReleaseWhen, nil)
		return
	}
	takes, label, refused := b.checkIssues(r.Context(), req.Issues, req.IssueLabel)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	if label != nil {
		b.issueLabel.Store(label)
	}
	// All switches are set before the first pass starts: a pass that submits must
	// know that the same request asks for reviews.
	var passes []func(context.Context)
	for _, sw := range []struct {
		wanted *bool
		set    func(bool)
		pass   func(context.Context)
	}{
		{req.Autoimplement, b.SetAutoimplement, b.tryAutoPromote},
		{req.Autotest, b.SetAutotest, b.tryAutoTest},
		{req.Autosubmit, b.SetAutosubmit, b.tryAutoSubmit},
		{req.Review, b.SetReview, b.tryAutoReview},
		{req.Repair, b.repairs.Store, b.lookAtHost},
		{req.Errors, b.setErrors, b.lookAtProduction},
		{takes, b.takesIssues.Store, b.tasksFromIssues},
	} {
		if sw.wanted == nil {
			continue
		}
		sw.set(*sw.wanted)
		if *sw.wanted {
			passes = append(passes, sw.pass)
		}
	}
	if req.Release != nil {
		b.setReleases(*req.Release)
		passes = append(passes, b.makeReleases)
	}
	b.startPasses(passes...)
	set := workspace.Switches{
		Autoimplement: req.Autoimplement, Autotest: req.Autotest,
		Autosubmit: req.Autosubmit, Review: req.Review,
		Repair: req.Repair, Issues: takes, IssueLabel: label,
	}
	if req.Errors != nil {
		set.ErrorsSince = new(value(b.errorsSince.Load()))
	}
	if req.Release != nil {
		set.Releases = b.alone.Load()
	}
	b.keepSwitches(r.Context(), set)
	reply.JSON(w, http.StatusOK, b.automationSwitches())
}

// keepSwitches tells the pages of switches that are set, and stores them for the next start.
func (b *Board) keepSwitches(ctx context.Context, set workspace.Switches) {
	b.boards.settings.Publish(struct{}{})
	if err := b.workspace.SetSwitches(b.id, set); err != nil {
		// The switches are in force either way; only a restart loses them.
		logger.Handler.WarnContext(ctx, "the automation switches could not be saved", "workspace", b.id, "error", err)
	}
}

// startPasses runs each pass of the automation once in the background, until the
// board closes. It does not have the context of the request: it outlives the request, and
// what it records is the automation's doing and carries no caller.
//
//nolint:contextcheck // the passes outlive the request that asked for them
func (b *Board) startPasses(passes ...func(context.Context)) {
	for _, pass := range passes {
		b.goBackground("automation-pass", func() { pass(b.open) })
	}
}
