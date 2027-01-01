// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"errors"
	"time"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/store"
)

// AccountModels is an account whose models can be chosen, and what stands in the way when
// they cannot be used yet.
//
//ts:export AccountModels
type AccountModels struct {
	Account account.ID    `json:"account"`
	Label   string        `json:"label"`
	Ready   bool          `json:"ready"`
	Missing string        `json:"missing,omitempty"` // a sentence, for one that is not ready
	Install *ProgramToGet `json:"install,omitzero"`  // when that is a program
	// Checked is the last test with what the settings have now and with the sign-in of now. It
	// is absent when there was none since the server has started.
	Checked *AccountTestResult `json:"checked,omitzero"`
	Model   string             `json:"model,omitempty"` // its default one, when the settings name it
	Models  []harness.Model    `json:"models"`          // none for an address of the person's own, which has others
	// Harnesses are those that tasks and files of agents can name for it.
	Harnesses []harness.ID `json:"harnesses"`
	// Programs run its models in a chat and for a task. The first one that is ready does.
	Programs []AccountProgram `json:"programs"`
	// Reads says that its agents keep the tools that read when they are given none, as for the
	// write-up of a note.
	Reads bool `json:"reads,omitzero"`
	// Agent is that of the account when it does not work on this computer. It is absent while nobody
	// is signed in.
	Agent *HostedAgent `json:"agent,omitzero"`
}

// HostedAgent is the agent at latere.ai: it is ready, or something is missing for it.
//
//ts:export HostedAgent
type HostedAgent struct {
	Ready   bool   `json:"ready"`
	Missing string `json:"missing,omitempty"` // a sentence
	Command string `json:"command,omitempty"` // that a person runs for it
	Page    string `json:"page,omitempty"`    // says how they install what is missing
	// Connection says who connects this computer, for a server that can.
	Connection harness.ConnectedBy `json:"connection,omitempty"`
}

// AccountProgram is a program that runs the models of an account.
//
//ts:export AccountProgram
type AccountProgram struct {
	ID    harness.ID `json:"id"` // names it in a choice, see [harness.AccountOf]
	Name  string     `json:"name"`
	Ready bool       `json:"ready"`          // with this account
	Reads bool       `json:"reads,omitzero"` // as that of the account, for whoever has chosen this program
}

// programsOf returns those of an account in the order in which one is taken.
func programsOf(computer harness.Computer, a account.ID) []AccountProgram {
	var all []AccountProgram
	for _, c := range computer.Candidates(a, harness.Need{Works: true}) {
		h, _ := harness.Lookup(c.Harness)
		all = append(all, AccountProgram{ID: c.Harness, Name: h.Program().Name, Ready: c.Missing == nil, Reads: !h.Can().Toolless})
	}
	return all
}

// ProgramToGet is a program that is not on this computer. One that is not where a setting says
// has nothing that installs it.
//
//ts:export ProgramToGet
type ProgramToGet struct {
	Name    string `json:"name"`
	Command string `json:"command,omitempty"` // installs it
	Page    string `json:"page,omitempty"`    // says how it is installed, for one without a command
}

// accountsOf returns every account in the order in which a person sees them.
func accountsOf(computer harness.Computer) []AccountModels {
	var all []AccountModels
	for _, p := range harness.Providers() {
		chosen := harness.Choice{Model: string(p.Account)}
		a := AccountModels{
			Account: p.Account, Label: p.Label, Ready: true, Harnesses: p.Harnesses(),
			Model: computer.Models[p.Account], Models: computer.ModelsOf(p), Programs: programsOf(computer, p.Account),
		}
		if computer.Elsewhere[p.Account] {
			a.Models = nil
		}
		if _, err := computer.For(chosen, harness.Need{Works: true}); err != nil {
			a.Ready, a.Missing = false, err.Error()
			if missing, ok := errors.AsType[*harness.NotInstalledError](err); ok {
				a.Install = &ProgramToGet{Name: missing.Program.Name}
				if missing.At == "" {
					a.Install.Command, a.Install.Page = missing.Program.Install, missing.Program.Page
				}
			}
		}
		if hosted := computer.Hosted; p.Account == account.Latere && hosted != (harness.Hosted{}) {
			a.Agent = &HostedAgent{Ready: hosted.Ready, Missing: hosted.Missing, Command: hosted.Command, Page: hosted.Page, Connection: hosted.Connection}
		}
		if on, err := computer.For(chosen, harness.Need{Toolless: true}); err == nil {
			h, _ := harness.Lookup(on.Harness)
			a.Reads = !h.Can().Toolless
		}
		all = append(all, a)
	}
	return all
}

// canRun returns nil when agents can run on what somebody chose for a task and for its
// activities, and otherwise what is missing. No choice can always run: the settings then
// decide when the task starts.
func (b *Board) canRun(chosen harness.Choice, byActivity map[store.SandboxActivity]harness.ID) error {
	computer := b.Runner.Computer(b.id)
	var missing error
	if !chosen.IsZero() {
		_, missing = computer.For(chosen, harness.Need{Works: true})
	}
	for _, id := range byActivity {
		missing = cmp.Or(missing, computer.Ready(id))
	}
	return missing
}

// AccountToTest is the account to be tested and what is entered for it and not saved.
type AccountToTest struct {
	Account       account.ID `json:"account"`
	Minutes       *int       `json:"minutes"` // until it is given up
	OAuthToken    *string    `json:"oauth_token"`
	APIKey        *string    `json:"api_key"`
	BaseURL       *string    `json:"base_url"`
	OpenAIAPIKey  *string    `json:"openai_api_key"`
	OpenAIBaseURL *string    `json:"openai_base_url"`
	XAIAPIKey     *string    `json:"xai_api_key"`
	LatereAPIKey  *string    `json:"latere_api_key"`
	LatereBaseURL *string    `json:"latere_base_url"`
}

// AccountTestResult says whether an agent answered.
//
//ts:export AccountTestResponse
type AccountTestResult struct {
	Works  bool      `json:"works"`
	Answer string    `json:"answer,omitempty"` // of the agent, or why there is none
	At     time.Time `json:"at"`
}

// SettingsWith returns the settings with what a test was sent, which is not saved. An empty key is
// none that was entered.
func (a *App) SettingsWith(req *AccountToTest) (envconfig.Settings, error) {
	return envconfig.With(a.envFile, envconfig.Updates{
		OAuthToken: UnlessEmpty(req.OAuthToken), APIKey: UnlessEmpty(req.APIKey), BaseURL: req.BaseURL,
		OpenAIAPIKey: UnlessEmpty(req.OpenAIAPIKey), OpenAIBaseURL: req.OpenAIBaseURL, XAIAPIKey: UnlessEmpty(req.XAIAPIKey),
		LatereAPIKey: UnlessEmpty(req.LatereAPIKey), LatereBaseURL: req.LatereBaseURL,
	})
}

// UnlessEmpty keeps a key from being cleared by a field that was left empty.
func UnlessEmpty(key *string) *string {
	if optional.Value(key) == "" {
		return nil
	}
	return key
}
