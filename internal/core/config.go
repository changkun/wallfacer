// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/newer"
)

// ServerSettings is what the console needs to know about the server.
//
//ts:export ServerSettings
type ServerSettings struct {
	Version    string         `json:"version"`
	Newer      *newer.Release `json:"newer,omitzero"` // absent when there is none, or the person does not want to know
	PromptsDir string         `json:"prompts_dir"`

	Models []AccountModels `json:"models"`
	Model  string          `json:"model"` // of an agent for which nobody has chosen one, or its account

	TerminalEnabled        bool `json:"terminal_enabled"`
	AgentSessionWindowDays int  `json:"agent_session_window_days"`
	Speech                 bool `json:"speech"` // whether something is chosen that writes down what is said

	AuthEnabled         bool   `json:"auth_enabled"`
	AuthRedirectEnabled bool   `json:"auth_redirect_enabled"`
	AuthURL             string `json:"auth_url,omitempty"`
}

// ServerSettings returns the settings of the server as they are now, without its version. Those
// of an env file that cannot be read have their defaults.
func (a *App) ServerSettings() ServerSettings {
	signIn := a.host.SignIn()
	resp := ServerSettings{
		Newer:                  a.host.Newer(),
		PromptsDir:             a.Runner.Prompts().PromptsDir(),
		TerminalEnabled:        true,
		AgentSessionWindowDays: 30,
		Speech:                 a.speechChosen(),
		AuthEnabled:            signIn.Offered,
		AuthRedirectEnabled:    signIn.ByRedirect,
		AuthURL:                signIn.URL,
	}
	computer := a.Runner.Computer("")
	resp.Model = computer.Standard()
	cfg, err := envconfig.Parse(a.envFile)
	computer.Offers = a.offered(cfg)
	resp.Models = accountsOf(computer)
	for i, one := range resp.Models {
		resp.Models[i].Checked = a.checks.find(one.Account, a.AccessTo(one.Account, cfg))
	}
	if a.envFile == "" || err != nil {
		return resp
	}

	resp.TerminalEnabled = cfg.TerminalEnabled
	resp.AgentSessionWindowDays = cfg.AgentSessionWindowDays
	return resp
}
