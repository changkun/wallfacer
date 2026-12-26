// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// accountModels is an account whose models can be chosen, and what stands in the way when
// they cannot be used yet. The console shows accounts and models. It names a program only to
// say how it is installed.
//
//ts:export AccountModels
type accountModels struct {
	Account harness.Account `json:"account"`
	Label   string          `json:"label"`
	Ready   bool            `json:"ready"`
	Missing string          `json:"missing,omitempty"` // a sentence, for one that is not ready
	Install *programToGet   `json:"install,omitzero"`  // when that is a program
	Model   string          `json:"model,omitempty"`   // its default one, when the settings name it
	Models  []harness.Model `json:"models"`            // none for an address of the person's own, which has others
	// Harnesses are those whose names tasks of earlier versions and files of agents have for it.
	Harnesses []harness.ID `json:"harnesses"`
	// Reads says that its agents keep the tools that read when they are given none, as for the
	// write-up of a note.
	Reads bool `json:"reads,omitzero"`
}

// programToGet is a program that is not on this computer.
//
//ts:export ProgramToGet
type programToGet struct {
	Name    string `json:"name"`
	Command string `json:"command,omitempty"` // installs it
	Page    string `json:"page,omitempty"`    // says how it is installed, without a command
}

// accountsOf returns every account in the order in which one is taken when nobody has chosen.
func accountsOf(settings envconfig.Config, computer harness.Computer) []accountModels {
	var all []accountModels
	for _, p := range harness.Providers() {
		account := harness.Choice{Model: string(p.Account)}
		a := accountModels{
			Account: p.Account, Label: p.Label, Ready: true, Harnesses: p.Harnesses(),
			Model: computer.Models[p.Account], Models: p.Models,
		}
		if address := addressOf(p.Account, settings); address != "" && !isOfItsMaker(p.Account, address) {
			a.Models = nil
		}
		if _, err := computer.For(account, harness.Need{Works: true}); err != nil {
			a.Ready, a.Missing = false, err.Error()
			if missing, ok := errors.AsType[*harness.NotInstalledError](err); ok && missing.At == "" {
				a.Install = &programToGet{Name: missing.Program.Name, Command: missing.Program.Install, Page: missing.Program.Page}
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

// addressOf returns the address that the settings have for an account, if any.
func addressOf(a harness.Account, settings envconfig.Config) string {
	return map[harness.Account]string{harness.AccountClaude: settings.BaseURL, harness.AccountOpenAI: settings.OpenAIBaseURL}[a]
}

func isOfItsMaker(a harness.Account, address string) bool {
	maker := map[harness.Account]string{harness.AccountClaude: "anthropic.com", harness.AccountOpenAI: "openai.com"}[a]
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Hostname() == maker || strings.HasSuffix(parsed.Hostname(), "."+maker))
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
	Account       harness.Account `json:"account"`
	Minutes       *int            `json:"minutes"` // until it is given up
	OAuthToken    *string         `json:"oauth_token"`
	APIKey        *string         `json:"api_key"`
	BaseURL       *string         `json:"base_url"`
	OpenAIAPIKey  *string         `json:"openai_api_key"`
	OpenAIBaseURL *string         `json:"openai_base_url"`
	CursorAPIKey  *string         `json:"cursor_api_key"`
}

// accountTestResponse says whether an agent answered.
//
//ts:export AccountTestResponse
type accountTestResponse struct {
	Works       bool   `json:"works"`
	Answer      string `json:"answer,omitempty"`       // of the agent, or why there is none
	SignInAgain bool   `json:"sign_in_again,omitzero"` // when that is what the agent asks for
}

var (
	failAccountUnknown = newFailure(http.StatusUnprocessableEntity, "settings_account_unknown",
		"There is no such account. Choose one of those listed.")
	failAccountNotTested = newFailure(http.StatusInternalServerError, "settings_not_tested",
		"The test could not be prepared. The server log has the reason.")
)

const accountQuestion = "This is a check whether you can be reached. Reply with PASS."

// TestAccount asks an agent of an account a short question, with what was entered or else
// with what is saved, and answers whether it works. No task is made for it.
func (h *Handler) TestAccount(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[accountTestRequest](w, r)
	if !ok {
		return
	}
	if !isAccount(req.Account) {
		fail(w, r, failAccountUnknown, nil)
		return
	}
	if !settingsURL(w, r, "base_url", req.BaseURL) || !settingsURL(w, r, "openai_base_url", req.OpenAIBaseURL) {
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

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(minutes)*time.Minute)
	defer cancel()
	check, err := h.runner.CheckAccount(ctx, req.Account, entered, accountQuestion)
	resp := accountTestResponse{Works: err == nil && check.Verdict == "pass", Answer: check.Answer}
	var missing *harness.NotInstalledError
	switch {
	case errors.As(err, &missing):
		resp.Answer = fmt.Sprintf("The command %s was not found. Install it, or set %s to its path, then try again.", missing.Program.Command, missing.Program.Setting)
	case err != nil && (errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil):
		resp.Answer = fmt.Sprintf("The agent gave no answer within %d min. Check its sign-in and the network, then try again.", minutes)
	case err != nil:
		resp.Answer = err.Error()
	}
	resp.SignInAgain = !resp.Works && isAuthError(resp.Answer) && signsInHere(req.Account, h.envFile)
	httpjson.Write(w, http.StatusOK, resp)
}

func isAccount(a harness.Account) bool {
	_, model, known := harness.AccountOf(string(a))
	return known && model == ""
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
		OpenAIAPIKey: unlessEmpty(req.OpenAIAPIKey), OpenAIBaseURL: req.OpenAIBaseURL, CursorAPIKey: unlessEmpty(req.CursorAPIKey),
	})
}

// unlessEmpty keeps a key from being cleared by a field that was left empty.
func unlessEmpty(key *string) *string {
	if value(key) == "" {
		return nil
	}
	return key
}

// isAuthError reports whether what an agent said is about its sign-in.
func isAuthError(answer string) bool {
	answer = strings.ToLower(answer)
	for _, pattern := range []string{
		"unauthorized", "401", "403",
		"invalid token", "invalid_token", "invalid api key", "invalid_api_key",
		"expired token", "expired_token",
		"authentication", "permission denied",
	} {
		if strings.Contains(answer, pattern) {
			return true
		}
	}
	return false
}

// signsInHere reports whether the settings can sign in to an account. An address of the
// person's own has no such sign-in.
func signsInHere(a harness.Account, envFile string) bool {
	settings, err := envconfig.Parse(envFile)
	return err == nil && (a == harness.AccountClaude || a == harness.AccountOpenAI) && addressOf(a, settings) == ""
}
