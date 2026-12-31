// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// accountModels is an account whose models can be chosen, and what stands in the way when
// they cannot be used yet.
//
//ts:export AccountModels
type accountModels struct {
	Account account.ID    `json:"account"`
	Label   string        `json:"label"`
	Ready   bool          `json:"ready"`
	Missing string        `json:"missing,omitempty"` // a sentence, for one that is not ready
	Install *programToGet `json:"install,omitzero"`  // when that is a program
	// Checked is the last test with what the settings have now and with the sign-in of now. It
	// is absent when there was none since the server has started.
	Checked *accountTestResponse `json:"checked,omitzero"`
	Model   string               `json:"model,omitempty"` // its default one, when the settings name it
	Models  []harness.Model      `json:"models"`          // none for an address of the person's own, which has others
	// Harnesses are those that tasks and files of agents can name for it.
	Harnesses []harness.ID `json:"harnesses"`
	// Programs run its models in a chat and for a task. The first one that is ready does.
	Programs []accountProgram `json:"programs"`
	// Reads says that its agents keep the tools that read when they are given none, as for the
	// write-up of a note.
	Reads bool `json:"reads,omitzero"`
}

// accountProgram is a program that runs the models of an account.
//
//ts:export AccountProgram
type accountProgram struct {
	ID    harness.ID `json:"id"` // names it in a choice, see [harness.AccountOf]
	Name  string     `json:"name"`
	Ready bool       `json:"ready"`          // with this account
	Reads bool       `json:"reads,omitzero"` // as that of the account, for whoever has chosen this program
}

// programsOf returns those of an account in the order in which one is taken.
func programsOf(computer harness.Computer, a account.ID) []accountProgram {
	var all []accountProgram
	for _, c := range computer.Candidates(a, harness.Need{Works: true}) {
		h, _ := harness.Lookup(c.Harness)
		all = append(all, accountProgram{ID: c.Harness, Name: h.Program().Name, Ready: c.Missing == nil, Reads: !h.Can().Toolless})
	}
	return all
}

// programToGet is a program that is not on this computer. One that is not where a setting says
// has nothing that installs it.
//
//ts:export ProgramToGet
type programToGet struct {
	Name    string `json:"name"`
	Command string `json:"command,omitempty"` // installs it
	Page    string `json:"page,omitempty"`    // says how it is installed, for one without a command
}

// accountsOf returns every account in the order in which a person sees them.
func accountsOf(computer harness.Computer) []accountModels {
	var all []accountModels
	for _, p := range harness.Providers() {
		account := harness.Choice{Model: string(p.Account)}
		a := accountModels{
			Account: p.Account, Label: p.Label, Ready: true, Harnesses: p.Harnesses(),
			Model: computer.Models[p.Account], Models: computer.ModelsOf(p), Programs: programsOf(computer, p.Account),
		}
		if computer.Elsewhere[p.Account] {
			a.Models = nil
		}
		if _, err := computer.For(account, harness.Need{Works: true}); err != nil {
			a.Ready, a.Missing = false, err.Error()
			if missing, ok := errors.AsType[*harness.NotInstalledError](err); ok {
				a.Install = &programToGet{Name: missing.Program.Name}
				if missing.At == "" {
					a.Install.Command, a.Install.Page = missing.Program.Install, missing.Program.Page
				}
			}
		}
		if on, err := computer.For(account, harness.Need{Toolless: true}); err == nil {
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
func (h *Handler) canRun(chosen harness.Choice, byActivity map[store.SandboxActivity]harness.ID) error {
	computer := h.runner.Computer()
	var missing error
	if !chosen.IsZero() {
		_, missing = computer.For(chosen, harness.Need{Works: true})
	}
	for _, id := range byActivity {
		missing = cmp.Or(missing, computer.Ready(id))
	}
	return missing
}

// accountTestRequest is the account to be tested and what is entered for it and not saved.
type accountTestRequest struct {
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

// accountTestResponse says whether an agent answered.
//
//ts:export AccountTestResponse
type accountTestResponse struct {
	Works  bool      `json:"works"`
	Answer string    `json:"answer,omitempty"` // of the agent, or why there is none
	At     time.Time `json:"at"`
}

var (
	failAccountUnknown = newFailure(http.StatusUnprocessableEntity, "settings_account_unknown",
		"This account was not found. Choose one from the list.")
	failAccountNotTested = newFailure(http.StatusInternalServerError, "settings_not_tested",
		"The test could not be started. See the server log.")
)

const accountQuestion = "This is a check whether you can be reached. Reply with PASS."

// TestAccount asks an agent of an account a short question, with what was entered or else
// with what is saved, and answers whether it works. No task is made for it.
func (h *Handler) TestAccount(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[accountTestRequest](w, r)
	if !ok {
		return
	}
	if !req.Account.IsKnown() {
		fail(w, r, failAccountUnknown, nil)
		return
	}
	if !settingsURL(w, r, "base_url", req.BaseURL) || !settingsURL(w, r, "openai_base_url", req.OpenAIBaseURL) || !settingsURL(w, r, "latere_base_url", req.LatereBaseURL) {
		return
	}
	minutes := 3
	if req.Minutes != nil {
		minutes = *req.Minutes
	}
	if minutes < 1 {
		failWith(w, r, failSettingsNumber, nil, map[string]any{"field": "minutes", "min": 1})
		return
	}
	entered, err := h.settingsWith(req)
	if err != nil {
		fail(w, r, failAccountNotTested, err)
		return
	}
	defer envconfig.RemoveTestFile(entered)
	settings, err := envconfig.Parse(entered)
	if err != nil {
		fail(w, r, failAccountNotTested, err)
		return
	}
	tested := h.accessTo(req.Account, settings)

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(minutes)*time.Minute)
	defer cancel()
	check, err := h.runner.CheckAccount(ctx, req.Account, entered, accountQuestion)
	resp := accountTestResponse{Works: err == nil && check.Verdict == hooks.Passed, Answer: check.Answer, At: time.Now()}
	var missing *harness.NotInstalledError
	switch {
	case errors.As(err, &missing) && missing.Program.Command == "":
		resp.Answer = missing.Advice()
	case errors.As(err, &missing):
		resp.Answer = fmt.Sprintf("The command %s was not found. Install it, or set %s to its path, then try again.", missing.Program.Command, missing.Program.Setting)
	case err != nil && (errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil):
		resp.Answer = fmt.Sprintf("The agent did not respond within %d min. Check its sign-in and the network, then try again.", minutes)
	case err != nil:
		resp.Answer = err.Error()
	}
	// A person who has left did not wait for the answer, and a program that is not there says
	// nothing about the account.
	if r.Context().Err() == nil && missing == nil {
		h.keepCheck(req.Account, tested, resp)
	}
	reply.JSON(w, http.StatusOK, resp)
}

// settingsWith returns a copy of the settings with what a test was sent. The caller removes it.
// An empty key is none that was entered.
func (h *Handler) settingsWith(req *accountTestRequest) (_ string, err error) {
	file, err := os.CreateTemp("", "wallfacer-env-test-")
	if err != nil {
		return "", err
	}
	_ = file.Close() // it is empty
	defer func() {
		if err != nil {
			envconfig.RemoveTestFile(file.Name())
		}
	}()
	if h.envFile != "" {
		if err := envconfig.CloneForTest(h.envFile, file.Name()); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return file.Name(), envconfig.Update(file.Name(), envconfig.Updates{
		OAuthToken: unlessEmpty(req.OAuthToken), APIKey: unlessEmpty(req.APIKey), BaseURL: req.BaseURL,
		OpenAIAPIKey: unlessEmpty(req.OpenAIAPIKey), OpenAIBaseURL: req.OpenAIBaseURL, XAIAPIKey: unlessEmpty(req.XAIAPIKey),
		LatereAPIKey: unlessEmpty(req.LatereAPIKey), LatereBaseURL: req.LatereBaseURL,
	})
}

// unlessEmpty keeps a key from being cleared by a field that was left empty.
func unlessEmpty(key *string) *string {
	if optional.Value(key) == "" {
		return nil
	}
	return key
}
