// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"reflect"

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
	reply.JSON(w, http.StatusOK, b.state(r.Context()))
}

// sendWorkspace sends the state of the workspace unless the client knows it.
func (s *boardStream) sendWorkspace(ctx context.Context) error {
	now := s.state(ctx)
	if s.shown != nil && reflect.DeepEqual(*s.shown, now) {
		return nil
	}
	s.shown = &now
	return s.out.JSON("workspace", now)
}

// state returns the workspace as its person sees it.
func (b *Board) state(ctx context.Context) workspaceState {
	state := workspaceState{
		Workspace:      b.workspaceDTO(b.record()),
		Automation:     b.automationSwitches(),
		AutomationRows: b.automationRows(ctx),
		GitHub:         b.pagesOnGitHub(),
		Local:          []string{},
		WatcherHealth:  make([]watcherHealthEntry, 0, len(b.breakers)),
		UnreadTasks:    b.store.UnreadTasks(),
		Pages:          b.pages().Dir(),
	}
	for _, folder := range b.Folders() {
		if !gitorigin.IsSet(ctx, folder) {
			state.Local = append(state.Local, folder)
		}
	}
	if b.linear != nil {
		status, err := b.linear.Status()
		if err != nil {
			logger.Handler.WarnContext(ctx, "it is not known whether Linear is connected", "error", err)
		}
		state.Linear = status.Connected
	}
	if limit := b.maxConcurrentTasks(); limit != unlimitedTasks {
		state.ParallelLimit = limit
	}
	for _, name := range []string{"auto-promote", "auto-retry", "auto-submit", "host", "release"} {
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
	Autosubmit    bool `json:"autosubmit"`
	// Repair sends the agent what the host says about its work: checks that fail, conflicts,
	// and reviews of people who may write to the repository.
	Repair bool `json:"repair"`
	// Release is when releases are made of what has passed its checks.
	Release shipchoice.Rhythm `json:"release"`
}

// automationSwitches returns the switches as they are now.
func (b *Board) automationSwitches() automationSwitches {
	return automationSwitches{
		Autoimplement: b.autoimplement.Load(),
		Autosubmit:    b.autosubmit.Load(),
		Repair:        b.repairs.Load(),
		Release:       b.releasesAlone().When(),
	}
}

// automationChange has the switches that are to be set. One that is left out stays as it is.
type automationChange struct {
	Autoimplement *bool              `json:"autoimplement"`
	Autosubmit    *bool              `json:"autosubmit"`
	Repair        *bool              `json:"repair"`
	Release       *shipchoice.Rhythm `json:"release"`
}

// UpdateAutomation sets the switches of the workspace that the body has, and
// returns all of them.
func (b *Board) UpdateAutomation(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[automationChange](w, r)
	if !ok {
		return
	}
	if refused := b.setAutomation(r.Context(), req); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, b.automationSwitches())
}

// setAutomation sets switches of the workspace. What was switched on starts at once.
func (b *Board) setAutomation(ctx context.Context, to *automationChange) *refusal {
	if to.Release != nil && !to.Release.IsKnown() {
		return &refusal{failure: failReleaseWhen}
	}
	// All switches are set before the first pass starts, which goes by all of them.
	var passes []func(context.Context)
	for _, sw := range []struct {
		wanted *bool
		set    func(bool)
		pass   func(context.Context)
	}{
		{to.Autoimplement, b.SetAutoimplement, b.tryAutoPromote},
		{to.Autosubmit, b.SetAutosubmit, b.tryAutoSubmit},
		{to.Repair, b.repairs.Store, b.lookAtHost},
	} {
		if sw.wanted == nil {
			continue
		}
		sw.set(*sw.wanted)
		if *sw.wanted {
			passes = append(passes, sw.pass)
		}
	}
	if to.Release != nil {
		b.setReleases(*to.Release)
		passes = append(passes, b.makeReleases)
	}
	b.startPasses(passes...)
	set := workspace.Switches{
		Autoimplement: to.Autoimplement, Autosubmit: to.Autosubmit, Repair: to.Repair,
	}
	if to.Release != nil {
		set.Releases = b.alone.Load()
	}
	b.keepSwitches(ctx, set)
	return nil
}

// keepSwitches tells the pages of switches that are set, and stores them for the next start.
func (b *Board) keepSwitches(ctx context.Context, set workspace.Switches) {
	b.settingsChanged()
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
