// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"strings"

	"latere.ai/x/pkg/httpjson"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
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

// configResponse is what the console needs to know about the server.
//
//ts:export ServerSettings
type configResponse struct {
	Version    string `json:"version"`
	PromptsDir string `json:"prompts_dir"`

	SandboxActivities []store.SandboxActivity              `json:"sandbox_activities"`
	Sandboxes         []harness.ID                         `json:"sandboxes"`
	DefaultSandbox    harness.ID                           `json:"default_sandbox"` // works on a task that names none
	SandboxUsable     map[harness.ID]bool                  `json:"sandbox_usable"`
	SandboxReasons    map[harness.ID]string                `json:"sandbox_reasons"` // why one cannot be used
	ActivitySandboxes map[store.SandboxActivity]harness.ID `json:"activity_sandboxes"`
	DefaultModel      string                               `json:"default_model"`

	Autopush               bool `json:"autopush"`         // whether what automation commits is pushed, in every workspace
	ReviewSupported        bool `json:"review_supported"` // whether reviews run on this computer; not on Windows
	TerminalEnabled        bool `json:"terminal_enabled"`
	AgentSessionWindowDays int  `json:"agent_session_window_days"`

	AuthEnabled         bool             `json:"auth_enabled"`
	AuthRedirectEnabled bool             `json:"auth_redirect_enabled"`
	AuthURL             string           `json:"auth_url,omitempty"`
	GitHub              githubAuthStatus `json:"github"`
}

// serverSettings returns the settings of the server as they are now. Those of an
// env file that cannot be read have their defaults.
func (h *Handler) serverSettings(ctx context.Context) configResponse {
	resp := configResponse{
		Version:                h.version,
		PromptsDir:             h.runner.Prompts().PromptsDir(),
		SandboxActivities:      store.SandboxActivities,
		Sandboxes:              harness.All(),
		DefaultSandbox:         harness.Claude,
		SandboxUsable:          allSandboxesUsable(),
		SandboxReasons:         map[harness.ID]string{},
		ActivitySandboxes:      map[store.SandboxActivity]harness.ID{},
		Autopush:               h.AutopushEnabled(),
		ReviewSupported:        wadversarial.Supported.Load(),
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		AuthEnabled:            h.auth != nil,
		AuthRedirectEnabled:    h.auth != nil && !h.redirectSignInOff,
		AuthURL:                h.authURL,
		GitHub:                 h.githubStatus(ctx),
	}
	cfg, err := envconfig.Parse(h.envFile)
	if h.envFile == "" || err != nil {
		return resp
	}

	resp.Sandboxes = availableSandboxes(cfg)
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
	resp.DefaultSandbox = cfg.HarnessFor(store.SandboxActivityImplementation)
	resp.ActivitySandboxes = cfg.SandboxByActivity()
	resp.DefaultModel = cfg.DefaultModel
	resp.TerminalEnabled = cfg.TerminalEnabled
	resp.AgentSessionWindowDays = cfg.AgentSessionWindowDays
	return resp
}

// SetVersion names the version of the server in the configuration it answers.
func (h *Handler) SetVersion(version string) { h.version = version }

// GetConfig returns the settings of the server.
func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, h.serverSettings(r.Context()))
}

// UpdateConfig changes the settings of the server that the body has, and returns
// all of them.
func (h *Handler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Autopush *bool `json:"autopush"`
	}](w, r)
	if !ok {
		return
	}
	if req.Autopush != nil {
		if err := envconfig.Update(h.envFile, envconfig.Updates{AutoPush: envBool(req.Autopush)}); err != nil {
			fail(w, r, failSettingsNotSaved, err)
			return
		}
	}
	httpjson.Write(w, http.StatusOK, h.serverSettings(r.Context()))
}
