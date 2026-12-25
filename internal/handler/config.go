// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"os"
	"slices"
	"strings"

	"latere.ai/x/pkg/httpjson"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// availableSandboxes returns all sandbox types the UI should display,
// combining the built-in (registered) harnesses with any user-configured
// default or per-activity sandbox overrides.
func availableSandboxes(cfg envconfig.Config) []harness.ID {
	sandboxSet := map[harness.ID]bool{}
	var sandboxes []harness.ID
	add := func(name harness.ID) {
		name = harness.NormalizeID(strings.TrimSpace(string(name)))
		if name == "" || sandboxSet[name] {
			return
		}
		sandboxSet[name] = true
		sandboxes = append(sandboxes, name)
	}
	// Always expose every registered harness in the UI so users can select
	// any provider even before model/env values are configured. Driving this
	// from the registry means a newly registered harness reaches the UI
	// without editing this list.
	for _, id := range harness.All() {
		add(id)
	}

	if cfg.DefaultSandbox != "" {
		add(cfg.DefaultSandbox)
	}
	for _, v := range cfg.SandboxByActivity() {
		add(v)
	}
	return sandboxes
}

// allSandboxesUsable returns a usability map seeded true for every
// registered harness. Per-harness credential checks downgrade entries
// afterwards. Built from the registry so a new harness is included
// automatically.
func allSandboxesUsable() map[harness.ID]bool {
	usable := map[harness.ID]bool{}
	for _, id := range harness.All() {
		usable[id] = true
	}
	return usable
}

// defaultSandbox determines which sandbox type should be pre-selected for new
// tasks. Priority: explicit DefaultSandbox > Claude (if DefaultModel set) >
// Codex (if CodexDefaultModel set) > Claude as fallback.
func defaultSandbox(cfg envconfig.Config) harness.ID {
	if cfg.DefaultSandbox != "" {
		return cfg.DefaultSandbox
	}
	if cfg.DefaultModel != "" {
		return harness.Claude
	}
	if cfg.CodexDefaultModel != "" {
		return harness.Codex
	}
	return harness.Claude
}

// workspaceVisible reports whether the active workspace set (by its group key)
// is present in the principal-visible group list. Used to drop a cross-org
// active workspace from the config so an org switch doesn't carry the previous
// org's board over.
func workspaceVisible(groups []workspace.Workspace, workspaces []string) bool {
	key := workspace.GroupKey(workspaces)
	for _, g := range groups {
		if workspace.GroupKey(g.Folders) == key {
			return true
		}
	}
	return false
}

// workspaceVisibleTo reports whether the active workspace set is visible to the
// request's principal. Local mode (no principal) always passes. Mirrors the
// org/personal isolation buildConfigResponse applies, so every browser-facing
// surface agrees on whether a workspace is active for this caller.
func (h *Handler) workspaceVisibleTo(ctx context.Context, workspaces []string) bool {
	if len(workspaces) == 0 {
		return false
	}
	// Isolation is by principal presence, not deployment mode: an anonymous
	// caller (no session — the local default, and cloud logged-out) sees every
	// workspace; a signed-in caller sees only their personal/org scope. This
	// matches the task filter (store.TasksForPrincipal), so a signed-in local
	// run isolates projects the same way tasks are isolated.
	c, ok := auth.PrincipalFromContext(ctx)
	if !ok || c == nil {
		return true
	}
	groups, _ := workspace.LoadGroups(h.configDir)
	groups = workspace.WorkspacesForPrincipal(groups, &workspace.Principal{Sub: c.Sub, OrgID: c.OrgID})
	return workspaceVisible(groups, workspaces)
}

// visibleWorkspaces returns the active workspaces, or nil when the active
// workspace group is hidden from the request's principal. Browser-facing
// read handlers (files, specs, plan, terminal) use this instead of
// currentWorkspaces() so an org-scoped workspace does not leak into a
// session that config.go reports as having "no workspace".
func (h *Handler) visibleWorkspaces(ctx context.Context) []string {
	workspaces := h.currentWorkspaces()
	if h.workspaceVisibleTo(ctx, workspaces) {
		return workspaces
	}
	return nil
}

// activeGroupInfo describes a workspace group with open stores,
// including per-status task counts for the frontend to display.
//
//ts:export ActiveGroup
type activeGroupInfo struct {
	Key        string `json:"key"`
	InProgress int    `json:"in_progress"`
	Waiting    int    `json:"waiting"`
}

// activeGroupInfos returns per-group task counts for all active workspace
// groups (the viewed group plus any groups with running tasks).
func (h *Handler) activeGroupInfos(ctx context.Context) []activeGroupInfo {
	var infos []activeGroupInfo
	if h.workspace == nil {
		return infos
	}
	for _, snap := range h.workspace.AllActiveSnapshots() {
		info := activeGroupInfo{Key: snap.Key}
		if snap.Store != nil {
			if tasks, err := snap.Store.ListTasks(ctx, false); err == nil {
				for _, t := range tasks {
					switch t.Status {
					case store.TaskStatusInProgress, store.TaskStatusCommitting:
						info.InProgress++
					case store.TaskStatusWaiting:
						info.Waiting++
					}
				}
			}
		}
		infos = append(infos, info)
	}
	return infos
}

// configResponse is what the console needs to know about the server and the
// open workspace.
//
//ts:export ServerSettings
type configResponse struct {
	Version              string `json:"version"`
	WorkspaceBrowserPath string `json:"workspace_browser_path"` // where the folder browser starts
	PromptsDir           string `json:"prompts_dir"`

	Workspaces      []string          `json:"workspaces"` // the folders of the open workspace
	WorkspaceID     string            `json:"workspace_id"`
	WorkspaceGroups []keyedGroup      `json:"workspace_groups"`
	ActiveGroups    []activeGroupInfo `json:"active_groups"`
	MaxParallel     int               `json:"max_parallel"` // of the open workspace; 0 without a workspace or a limit

	SandboxActivities []store.SandboxActivity              `json:"sandbox_activities"`
	Sandboxes         []harness.ID                         `json:"sandboxes"`
	DefaultSandbox    harness.ID                           `json:"default_sandbox"`
	SandboxUsable     map[harness.ID]bool                  `json:"sandbox_usable"`
	SandboxReasons    map[harness.ID]string                `json:"sandbox_reasons"` // why one cannot be used
	ActivitySandboxes map[store.SandboxActivity]harness.ID `json:"activity_sandboxes"`
	DefaultModel      string                               `json:"default_model"`

	automationSwitches
	ReviewSupported bool                 `json:"review_supported"` // whether reviews run on this computer; not on Windows
	WatcherHealth   []watcherHealthEntry `json:"watcher_health"`

	PayloadLimits          store.PayloadLimits `json:"payload_limits"`
	TerminalEnabled        bool                `json:"terminal_enabled"`
	AgentSessionWindowDays int                 `json:"agent_session_window_days"`

	AuthEnabled         bool             `json:"auth_enabled"`
	AuthRedirectEnabled bool             `json:"auth_redirect_enabled"`
	AuthURL             string           `json:"auth_url,omitempty"`
	GitHub              githubAuthStatus `json:"github"`
}

// automationSwitches says what the automation of the open workspace does by
// itself.
//
//ts:export AutomationSwitches
type automationSwitches struct {
	Autoimplement bool `json:"autoimplement"`
	Autotest      bool `json:"autotest"`
	Autosubmit    bool `json:"autosubmit"`
	Autosync      bool `json:"autosync"`
	Autopush      bool `json:"autopush"`
	Review        bool `json:"review"`
}

func (h *Handler) automationSwitches() automationSwitches {
	return automationSwitches{
		Autoimplement: h.AutoimplementEnabled(),
		Autotest:      h.AutotestEnabled(),
		Autosubmit:    h.AutosubmitEnabled(),
		Autosync:      h.AutosyncEnabled(),
		Autopush:      h.AutopushEnabled(),
		Review:        h.ReviewEnabled(),
	}
}

// keyedGroup is a workspace with the key that activeGroupInfo names it by.
//
//ts:export KeyedWorkspace
type keyedGroup struct {
	ID              string   `json:"id,omitempty"`
	Name            string   `json:"name,omitempty"`
	Workspaces      []string `json:"workspaces"`
	Key             string   `json:"key"`
	MaxParallel     *int     `json:"max_parallel,omitzero"`
	MaxTestParallel *int     `json:"max_test_parallel,omitzero"`
}

// buildConfigResponse assembles the full configuration payload returned by
// GET /api/config and reused by UpdateWorkspaces after a workspace switch.
// When cfg is nil (env file not readable), sandbox-related fields use safe defaults.
func (h *Handler) buildConfigResponse(ctx context.Context, cfg *envconfig.Config) configResponse {
	promptsDir := h.runner.Prompts().PromptsDir()
	workspaces := h.currentWorkspaces()

	groups, _ := workspace.LoadGroups(h.configDir)
	// Org / personal filtering by principal presence (local and cloud alike):
	// a signed-in caller sees only groups their principal is allowed to see; an
	// anonymous caller (no session) sees every group. We resolve the principal
	// directly from ctx since buildConfigResponse doesn't take *Request.
	if c, ok := auth.PrincipalFromContext(ctx); ok && c != nil {
		groups = workspace.WorkspacesForPrincipal(groups, &workspace.Principal{Sub: c.Sub, OrgID: c.OrgID})
		// The active workspace is global server state. After an org switch it
		// may still point at the previous org's group; if this principal can't
		// see that group, don't present it as active. They get their org's
		// groups (or the picker), a clean per-org view rather than the prior
		// org's board carried across the switch.
		if len(workspaces) > 0 && !workspaceVisible(groups, workspaces) {
			workspaces = nil
		}
	}

	workspaceBrowserPath := ""
	if len(workspaces) > 0 {
		workspaceBrowserPath = workspaces[0]
	} else if cwd, err := os.Getwd(); err == nil {
		workspaceBrowserPath = cwd
	}
	payloadLimits := store.PayloadLimits{}
	if s, ok := h.currentStore(); ok && s != nil {
		payloadLimits = s.GetPayloadLimits()
	}
	if len(workspaces) > 0 {
		key := workspace.GroupKey(workspaces)
		found := false
		for i, g := range groups {
			if workspace.GroupKey(g.Folders) == key {
				// Promote existing group to front, preserving its Name.
				promoted := g
				promoted.Folders = workspaces
				rest := slices.Delete(groups, i, i+1)
				groups = append([]workspace.Workspace{promoted}, rest...)
				found = true
				break
			}
		}
		if !found {
			groups = append([]workspace.Workspace{{Folders: workspaces}}, groups...)
		}
		groups = workspace.NormalizeGroups(groups)
	}
	keyedGroups := make([]keyedGroup, 0, len(groups))
	for _, g := range groups {
		// workspace_groups is the legacy path-switcher list. Dormant workspaces
		// (recovered orphan history, often with no folders) are not
		// path-switchable and would marshal a nil folder set to
		// "workspaces": null, which the Sidebar popover renders and crashes on.
		// They are surfaced through the /api/workspaces registry instead.
		if g.Dormant {
			continue
		}
		// Report the workspace's stable DataKey. Falling back to the path-seeded
		// key keeps legacy records (no DataKey yet) correct until migration.
		key := g.DataKey
		if key == "" {
			key = prompts.WorkspaceDataKey(g.Folders)
		}
		folders := g.Folders
		if folders == nil {
			folders = []string{} // never marshal null; the frontend joins this
		}
		keyedGroups = append(keyedGroups, keyedGroup{
			ID:              g.ID,
			Name:            g.Name,
			Workspaces:      folders,
			Key:             key,
			MaxParallel:     g.MaxParallel,
			MaxTestParallel: g.MaxTestParallel,
		})
	}

	watcherNames := []string{"auto-promote", "auto-retry", "auto-test", "auto-submit", "auto-sync", "auto-review"}
	watcherHealth := make([]watcherHealthEntry, 0, len(watcherNames))
	for _, name := range watcherNames {
		if wb, ok := h.breakers[name]; ok {
			watcherHealth = append(watcherHealth, wb.healthEntry(name))
		}
	}

	maxParallel := 0
	if len(workspaces) > 0 {
		if limit := h.maxConcurrentTasks(); limit != unlimitedTasks {
			maxParallel = limit
		}
	}

	resp := configResponse{
		Version:                h.version,
		WorkspaceBrowserPath:   workspaceBrowserPath,
		PromptsDir:             promptsDir,
		Workspaces:             workspaces,
		WorkspaceID:            h.activeWorkspaceID(),
		WorkspaceGroups:        keyedGroups,
		ActiveGroups:           h.activeGroupInfos(ctx),
		MaxParallel:            maxParallel,
		SandboxActivities:      store.SandboxActivities,
		Sandboxes:              harness.All(),
		DefaultSandbox:         harness.Claude,
		SandboxUsable:          allSandboxesUsable(),
		SandboxReasons:         map[harness.ID]string{},
		ActivitySandboxes:      map[store.SandboxActivity]harness.ID{},
		automationSwitches:     h.automationSwitches(),
		ReviewSupported:        wadversarial.Supported.Load(),
		WatcherHealth:          watcherHealth,
		PayloadLimits:          payloadLimits,
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		AuthEnabled:            h.auth != nil,
		AuthRedirectEnabled:    h.auth != nil && !h.redirectSignInOff,
		AuthURL:                h.authURL,
		GitHub:                 h.githubStatus(ctx),
	}
	if cfg == nil {
		return resp
	}

	resp.Sandboxes = availableSandboxes(*cfg)
	for _, id := range resp.Sandboxes {
		if !resp.SandboxUsable[id] {
			continue // no harness of this version
		}
		ok, reason := h.sandboxUsable(id)
		resp.SandboxUsable[id] = ok
		if reason != "" {
			resp.SandboxReasons[id] = reason
		}
	}
	resp.DefaultSandbox = defaultSandbox(*cfg)
	resp.ActivitySandboxes = cfg.SandboxByActivity()
	resp.DefaultModel = cfg.DefaultModel
	resp.TerminalEnabled = cfg.TerminalEnabled
	resp.AgentSessionWindowDays = cfg.AgentSessionWindowDays
	return resp
}

// SetVersion names the version of the server in the configuration it answers.
func (h *Handler) SetVersion(version string) { h.version = version }

// GetConfig returns the server configuration (workspaces, instructions path).
func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	var cfg *envconfig.Config
	if h.envFile != "" {
		if parsed, err := envconfig.Parse(h.envFile); err == nil {
			cfg = &parsed
		}
	}
	httpjson.Write(w, http.StatusOK, h.buildConfigResponse(r.Context(), cfg))
}

// UpdateConfig handles PUT /api/config to update server-level settings.
func (h *Handler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Autoimplement    *bool                 `json:"autoimplement"`
		Autotest         *bool                 `json:"autotest"`
		Autosubmit       *bool                 `json:"autosubmit"`
		Autosync         *bool                 `json:"autosync"`
		Autopush         *bool                 `json:"autopush"`
		Review           *bool                 `json:"review"`
		Ideation         *bool                 `json:"ideation"`          // retired; accepted for old clients but ignored
		IdeationInterval *int                  `json:"ideation_interval"` // retired; accepted for old clients but ignored
		WorkspaceGroups  []workspace.Workspace `json:"workspace_groups"`
	}](w, r)
	if !ok {
		return
	}
	if value(req.Review) && !wadversarial.Supported.Load() {
		fail(w, r, failReviewUnsupported, nil)
		return
	}
	// First, because it is the only switch that can fail to be saved.
	if req.Autopush != nil {
		if err := envconfig.Update(h.envFile, envconfig.Updates{AutoPush: envBool(req.Autopush)}); err != nil {
			fail(w, r, failSettingsNotSaved, err)
			return
		}
	}
	if req.WorkspaceGroups != nil {
		if err := workspace.SaveGroups(h.configDir, req.WorkspaceGroups); err != nil {
			http.Error(w, "save workspace groups: "+err.Error(), http.StatusInternalServerError)
			return
		}
		h.reloadGroupLimits()
	}
	h.applyBoolToggle(req.Autoimplement, h.SetAutoimplement, h.AutoimplementEnabled, h.tryAutoPromote)
	h.applyBoolToggle(req.Autotest, h.SetAutotest, h.AutotestEnabled, h.tryAutoTest)
	h.applyBoolToggle(req.Autosubmit, h.SetAutosubmit, h.AutosubmitEnabled, h.tryAutoSubmit)
	h.applyBoolToggle(req.Autosync, h.SetAutosync, h.AutosyncEnabled, h.checkAndSyncWaitingTasks)
	h.applyBoolToggle(req.Review, h.SetReview, h.ReviewEnabled, h.tryAutoReview)
	// Persist any toggle changes to the viewed group so switching away
	// and back does not reset the user's automation choices, and a
	// different group on this server stays manual unless the user turns
	// automation on for it explicitly.
	if req.Autoimplement != nil || req.Autotest != nil ||
		req.Autosubmit != nil || req.Autosync != nil {
		h.persistCurrentGroupToggles()
	}
	httpjson.Write(w, http.StatusOK, h.automationSwitches())
}

// applyBoolToggle applies a tri-state bool field from a config update: when
// reqVal is non-nil it stores the value, and if the feature is then enabled it
// kicks an immediate background pass via onEnable.
//
// The pass runs under a context of its own and not the request's: it outlives
// the request, and what it records is the automation's doing and carries no
// caller.
//
//nolint:contextcheck // the background pass outlives the request that enabled it
func (h *Handler) applyBoolToggle(reqVal *bool, set func(bool), enabled func() bool, onEnable func(context.Context)) {
	if reqVal == nil {
		return
	}
	set(*reqVal)
	if enabled() {
		h.goBackground("automation-enabled", func() { onEnable(context.Background()) })
	}
}
