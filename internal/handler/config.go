// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/reply"
)

// configResponse is what the console needs to know about the server.
//
//ts:export ServerSettings
type configResponse struct {
	Version    string         `json:"version"`
	Newer      *newer.Release `json:"newer,omitzero"` // absent when there is none, or the person does not want to know
	PromptsDir string         `json:"prompts_dir"`

	Models []accountModels `json:"models"`
	Model  string          `json:"model"` // of an agent for which nobody has chosen one, or its account
	// SmallModel is that for titles, summaries and commit messages when nobody has chosen one.
	// It is absent when Model does them.
	SmallModel string `json:"small_model,omitempty"`

	ReviewSupported        bool `json:"review_supported"` // whether reviews run on this computer; not on Windows
	TerminalEnabled        bool `json:"terminal_enabled"`
	AgentSessionWindowDays int  `json:"agent_session_window_days"`
	Speech                 bool `json:"speech"` // whether something is chosen that writes down what is said

	AuthEnabled         bool   `json:"auth_enabled"`
	AuthRedirectEnabled bool   `json:"auth_redirect_enabled"`
	AuthURL             string `json:"auth_url,omitempty"`
}

// serverSettings returns the settings of the server as they are now. Those of an
// env file that cannot be read have their defaults.
func (h *Handler) serverSettings() configResponse {
	signIn := h.host.SignIn()
	resp := configResponse{
		Version:                h.version,
		Newer:                  h.host.Newer(),
		PromptsDir:             h.runner.Prompts().PromptsDir(),
		ReviewSupported:        wadversarial.Supported.Load(),
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		Speech:                 h.speechChosen(),
		AuthEnabled:            signIn.Offered,
		AuthRedirectEnabled:    signIn.ByRedirect,
		AuthURL:                signIn.URL,
	}
	computer := h.runner.Computer()
	resp.Model, resp.SmallModel = computer.Standard(), computer.Small()
	cfg, err := envconfig.Parse(h.envFile)
	resp.Models = accountsOf(computer)
	for i, a := range resp.Models {
		resp.Models[i].Checked = h.checks.find(a.Account, h.accessTo(a.Account, cfg))
	}
	if h.envFile == "" || err != nil {
		return resp
	}

	resp.TerminalEnabled = cfg.TerminalEnabled
	resp.AgentSessionWindowDays = cfg.AgentSessionWindowDays
	return resp
}

// SetVersion names the version of the server in the configuration it answers.
func (h *Handler) SetVersion(version string) { h.version = version }

// GetConfig returns the settings of the server.
func (h *Handler) GetConfig(w http.ResponseWriter, _ *http.Request) {
	reply.JSON(w, http.StatusOK, h.serverSettings())
}
