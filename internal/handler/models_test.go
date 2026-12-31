// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/builtin/modeltest"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
)

type shownAccount struct {
	Ready     bool
	Missing   string
	Install   struct{ Name, Command, Page string }
	Model     string
	Models    []harness.Model
	Harnesses []string
	Programs  []shownProgram
	Reads     bool
	Checked   *check
	Agent     *struct {
		Ready            bool
		Missing, Command string
	}
}

type shownProgram struct {
	ID, Name     string
	Ready, Reads bool
}

// accounts returns what the server says about each account, and the default model.
func (a *api) accounts(t *testing.T) (map[string]shownAccount, string) {
	t.Helper()
	got := decode[struct {
		Model  string
		Models []struct {
			Account string
			shownAccount
		}
	}](t, a.do(http.MethodGet, "/api/config", ""))
	all := map[string]shownAccount{}
	for _, one := range got.Models {
		all[one.Account] = one.shownAccount
	}
	return all, got.Model
}

// The console learns which accounts can be used and what is missing for the others, in words
// that name a program only where one has to be installed.
func TestModels_WhatCanBeChosen(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.On = harness.Computer{
		Binaries: runnertest.Programs(harness.Claude, harness.Codex, harness.Topos),
		Models:   map[account.ID]string{account.Claude: "opus"},
	}
	got, standard := a.accounts(t)
	if len(got) != 5 || standard != "claude" {
		t.Fatalf("%d accounts with the default %q, want five with claude", len(got), standard)
	}
	if c := got["claude"]; !c.Ready || c.Missing != "" || c.Model != "opus" || len(c.Models) == 0 || c.Reads {
		t.Errorf("claude = %+v", c)
	}
	if o := got["openai"]; o.Ready || o.Missing != "OpenAI is not connected. Sign in or add an API key in Settings › Models." || o.Install.Name != "" {
		t.Errorf("openai = %+v, want that it is not connected", o)
	}
	if l := got["latere"]; l.Ready || l.Missing != "Latere is not connected. Sign in or add an API key in Settings › Models." || len(l.Models) != 0 {
		t.Errorf("latere = %+v, want that it needs a sign-in or a key", l)
	}
	if o := got["others"]; o.Ready || !strings.Contains(o.Missing, "OpenCode is not on this computer") || o.Install.Page != "https://opencode.ai/docs/" {
		t.Errorf("others = %+v, want what is to be installed", o)
	}
	a.r.On.Binaries[harness.Grok] = "/nowhere/grok"
	if got, _ := a.accounts(t); got["grok"].Missing != "Grok Build is not at /nowhere/grok, which WALLFACER_HOST_GROK_BINARY names." || got["grok"].Install.Name != "Grok Build" || got["grok"].Install.Page != "" {
		t.Errorf("grok = %+v, want that a setting is wrong, and nothing that installs it", got["grok"])
	}
	a.r.On.Keys = map[account.ID]bool{account.OpenAI: true}
	if got, _ := a.accounts(t); !got["openai"].Ready || got["openai"].Reads {
		t.Errorf("openai = %+v, want it ready, with one agent that can do without tools", got["openai"])
	}
	a.r.On.Binaries[harness.Topos] = "/nowhere/wallfacer"
	if got, _ := a.accounts(t); !got["openai"].Ready || !got["openai"].Reads {
		t.Errorf("openai = %+v, want it ready, with agents that can always read", got["openai"])
	}
}

// The console names the programs that run the models of an account, the one that does first.
func TestModels_WhichProgramsRunThem(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.On = harness.Computer{
		Binaries: runnertest.Programs(harness.Codex, harness.OpenCode, harness.Pi, harness.Topos),
		Keys:     map[account.ID]bool{account.Claude: true},
	}
	a.r.On.Binaries[harness.Claude], a.r.On.Binaries[harness.Grok] = "/nowhere/claude", "/nowhere/grok"
	got, _ := a.accounts(t)
	for of, want := range map[string][]shownProgram{
		"claude": {{"claude", "Claude Code", false, false}, {"pi", "Pi", true, false}},
		"openai": {{"codex", "Codex", false, true}, {"pi", "Pi", false, false}}, // both without a key
		"latere": {{"topos", "Topos", false, false}},
		"grok":   {{"grok", "Grok Build", false, true}},
		"others": {{"opencode", "OpenCode", true, true}, {"pi", "Pi", true, false}},
	} {
		if !slices.Equal(got[of].Programs, want) {
			t.Errorf("%s is run by %+v, want %+v", of, got[of].Programs, want)
		}
	}
}

// Another address has models of its own, of which this server knows nothing.
func TestModels_OfAnAddressOfOnesOwn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, elsewhere := range []bool{false, true} {
		a.r.On.Elsewhere = map[account.ID]bool{account.Claude: elsewhere}
		if got, _ := a.accounts(t); len(got["claude"].Models) > 0 == elsewhere || len(got["openai"].Models) == 0 {
			t.Errorf("at an address of one's own %v: claude has %d models and openai %d", elsewhere, len(got["claude"].Models), len(got["openai"].Models))
		}
	}
}

// The address of Latere says itself which models there are for a key.
func TestModels_OfLatere(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.On = harness.Computer{Binaries: runnertest.Programs(harness.Topos), Keys: map[account.ID]bool{account.Latere: true}}
	latere := modeltest.Serve(t)
	latere.Many = true
	must(t, os.WriteFile(a.env, []byte("LATERE_API_KEY=key\nLATERE_BASE_URL="+latere.URL+"\n"), 0o600))
	got, standard := a.accounts(t)
	models := got["latere"].Models
	if standard != "latere" || !got["latere"].Ready || len(models) == 0 || models[0].ID != "latere/anthropic/claude-opus-5.6" || models[0].Label != "Opus 5.6" || models[0].Older {
		t.Fatalf("the default is %q and latere = %+v, want its models with the newest Opus first", standard, got["latere"])
	}
	if last := models[len(models)-1]; !last.Older {
		t.Errorf("the last one is %+v, want it among the older ones", last)
	}
}

// The agent at latere.ai needs a sign-in and no key. It has levels in the place of models, and is
// chosen for work while nothing is missing for it.
func TestModels_OfTheAgentAtLatere(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.r.On = harness.Computer{Binaries: runnertest.Programs(harness.Topos)}
	if got, _ := a.accounts(t); got["latere"].Agent != nil {
		t.Errorf("nobody is signed in, and the agent is %+v", got["latere"].Agent)
	}
	a.r.On.Hosted = harness.Hosted{Missing: "This computer is not connected to latere.ai.", Command: "latere devices connect"}
	got, _ := a.accounts(t)
	if l := got["latere"]; l.Ready || len(l.Models) != 0 || l.Agent == nil || l.Agent.Ready || l.Agent.Missing != a.r.On.Hosted.Missing || l.Agent.Command != a.r.On.Hosted.Command {
		t.Errorf("on a computer that is not connected latere = %+v with the agent %+v", l, l.Agent)
	}
	a.r.On.Hosted = harness.Hosted{Ready: true}
	got, standard := a.accounts(t)
	if l := got["latere"]; standard != "latere" || !l.Ready || l.Missing != "" || l.Agent == nil || !l.Agent.Ready || len(l.Models) != 3 || l.Models[1] != (harness.Model{ID: "latere/thorough", Label: "Thorough"}) {
		t.Errorf("the default is %q and latere = %+v with the agent %+v", standard, l, l.Agent)
	}
}

// The settings hold a model for each kind of work.
func TestModels_AreChosenInTheSettings(t *testing.T) {
	t.Parallel()
	type chosen struct {
		Model string `json:"model"`
		Test  string `json:"review_model"`
		Small string `json:"small_model"`
	}
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("WALLFACER_MODEL=openai\nWALLFACER_SMALL_MODEL=claude\n"), 0o600))
	settings := func() chosen { return decode[chosen](t, a.do(http.MethodGet, "/api/env", "")) }
	if got, want := settings(), (chosen{"openai", "", "claude"}); got != want {
		t.Errorf("settings of the file = %+v, want %+v", got, want)
	}
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"model":" opus ","review_model":"gpt-5"}`), http.StatusNoContent, "")
	if got, want := settings(), (chosen{"opus", "gpt-5", "claude"}); got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"small_model":""}`), http.StatusNoContent, "")
	if got, want := settings(), (chosen{"opus", "gpt-5", ""}); got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
}

// Testing an account asks its agent with what was sent, and leaves no task behind.
func TestAccount_AsksTheAgent(t *testing.T) {
	t.Parallel()
	const key = "sk-ant-from-the-form-0123456789"
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("OPENAI_API_KEY=saved\n"), 0o600))
	for _, tc := range []struct {
		name  string
		check runner.AccountCheck
		err   error
		want  []string
	}{
		{"works", runner.AccountCheck{Answer: "PASS", Verdict: hooks.Passed}, nil, []string{`"works":true`}},
		{"says no", runner.AccountCheck{Answer: "FAIL: no network", Verdict: hooks.Failed}, nil, []string{`"works":false`, "no network"}},
		{"says something else", runner.AccountCheck{Answer: "Hello"}, nil, []string{`"works":false`, "Hello"}},
		{"not signed in", runner.AccountCheck{}, errors.New("Invalid API key"), []string{`"works":false`, "Invalid API key"}},
		{"not installed", runner.AccountCheck{}, fmt.Errorf("launch agent: %w", &harness.NotInstalledError{Program: harness.Program{Command: "claude", Setting: "WALLFACER_HOST_CLAUDE_BINARY"}}),
			[]string{`"works":false`, "The command claude was not found. Install it, or set WALLFACER_HOST_CLAUDE_BINARY"}},
		{"too slow", runner.AccountCheck{}, context.DeadlineExceeded, []string{`"works":false`, "did not respond within 2 min"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.r.CheckAccountFn = func(_ context.Context, id account.ID, with envconfig.Settings, prompt string) (runner.AccountCheck, error) {
				if c := with.Config(); id != account.Claude || c.APIKey != key || c.OpenAIAPIKey != "saved" || !strings.Contains(prompt, "PASS") {
					t.Errorf("asked %s %q with the settings %+v", id, prompt, c)
				}
				return tc.check, tc.err
			}
			rec := a.do(http.MethodPost, "/api/env/test", `{"account":"claude","minutes":2,"api_key":"`+key+`"}`)
			for _, want := range tc.want {
				wantReply(t, rec, http.StatusOK, want)
			}
		})
	}
	if tasks := a.s.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("the tests left %d tasks", len(tasks))
	}
	for body, want := range map[string]string{
		`{"account":"claude","minutes":0}`: `"field":"minutes"`,
		`{"account":"llama"}`:              `"settings_account_unknown"`,
		`{"account":"gpt-5"}`:              `"settings_account_unknown"`,
		`{"account":"pi:"}`:                `"settings_account_unknown"`,
		`{"api_key":"x"}`:                  `"settings_account_unknown"`,
	} {
		wantReply(t, a.do(http.MethodPost, "/api/env/test", body), http.StatusUnprocessableEntity, want)
	}
}
