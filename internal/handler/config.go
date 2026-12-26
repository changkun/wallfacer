// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"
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

	SandboxActivities []store.SandboxActivity `json:"sandbox_activities"`
	Sandboxes         []harness.ID            `json:"sandboxes"`
	DefaultSandbox    harness.ID              `json:"default_sandbox"` // works on a task that names none
	SandboxUsable     map[harness.ID]bool     `json:"sandbox_usable"`
	SandboxReasons    map[harness.ID]string   `json:"sandbox_reasons"` // why one cannot be used
	// Toolless are those that can answer a prompt without any tool, as the write-up of a
	// note asks for. The others keep the tools that read.
	Toolless          []harness.ID                         `json:"toolless"`
	ActivitySandboxes map[store.SandboxActivity]harness.ID `json:"activity_sandboxes"`
	DefaultModel      string                               `json:"default_model"`

	ReviewSupported        bool `json:"review_supported"` // whether reviews run on this computer; not on Windows
	TerminalEnabled        bool `json:"terminal_enabled"`
	AgentSessionWindowDays int  `json:"agent_session_window_days"`
	Speech                 bool `json:"speech"` // whether something is chosen that writes down what is said

	AuthEnabled         bool   `json:"auth_enabled"`
	AuthRedirectEnabled bool   `json:"auth_redirect_enabled"`
	AuthURL             string `json:"auth_url,omitempty"`
}

func toollessHarnesses() []harness.ID {
	return slices.DeleteFunc(harness.All(), func(id harness.ID) bool {
		h, _ := harness.Lookup(id)
		return !h.Can().Toolless
	})
}

// serverSettings returns the settings of the server as they are now. Those of an
// env file that cannot be read have their defaults.
func (h *Handler) serverSettings() configResponse {
	signIn := h.host.SignIn()
	resp := configResponse{
		Version:                h.version,
		PromptsDir:             h.runner.Prompts().PromptsDir(),
		SandboxActivities:      store.SandboxActivities,
		Sandboxes:              harness.All(),
		DefaultSandbox:         harness.Claude,
		SandboxUsable:          allSandboxesUsable(),
		SandboxReasons:         map[harness.ID]string{},
		Toolless:               toollessHarnesses(),
		ActivitySandboxes:      map[store.SandboxActivity]harness.ID{},
		ReviewSupported:        wadversarial.Supported.Load(),
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		Speech:                 h.speechChosen(),
		AuthEnabled:            signIn.Offered,
		AuthRedirectEnabled:    signIn.ByRedirect,
		AuthURL:                signIn.URL,
	}
	cfg, err := envconfig.Parse(h.envFile)
	if h.envFile == "" || err != nil {
		return resp
	}

	resp.Sandboxes = availableSandboxes(cfg)
	computer := h.runner.Computer()
	for _, id := range resp.Sandboxes {
		if !resp.SandboxUsable[id] {
			continue // no harness of this version
		}
		if err := computer.Ready(id); err != nil {
			resp.SandboxUsable[id], resp.SandboxReasons[id] = false, err.Error()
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
func (h *Handler) GetConfig(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, h.serverSettings())
}
