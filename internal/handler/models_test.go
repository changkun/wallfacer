// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/harness"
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
	Reads     bool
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
		Binaries: runnertest.Programs(harness.Claude, harness.Codex),
		Models:   map[account.ID]string{account.Claude: "opus"},
	}
	got, standard := a.accounts(t)
	if len(got) != 4 || standard != "claude" {
		t.Fatalf("%d accounts with the default %q, want four with claude", len(got), standard)
	}
	if c := got["claude"]; !c.Ready || c.Missing != "" || c.Model != "opus" || len(c.Models) == 0 || c.Reads {
		t.Errorf("claude = %+v", c)
	}
	if o := got["openai"]; o.Ready || o.Missing != "OpenAI is not connected. Sign in or add an API key in Settings > Models." || o.Install.Name != "" {
		t.Errorf("openai = %+v, want that it is not connected", o)
	}
	if o := got["others"]; o.Ready || !strings.Contains(o.Missing, "OpenCode is not on this computer") || o.Install.Page != "https://opencode.ai/docs/" {
		t.Errorf("others = %+v, want what is to be installed", o)
	}
	a.r.On.Binaries[harness.Cursor] = "/nowhere/agent"
	if got, _ := a.accounts(t); got["cursor"].Missing != "Cursor cannot be used yet: Cursor CLI is not at /nowhere/agent, which WALLFACER_HOST_CURSOR_BINARY names." || got["cursor"].Install.Page != "" {
		t.Errorf("cursor = %+v, want that a setting is wrong, and nothing to install", got["cursor"])
	}
	a.r.On.Keys = map[account.ID]bool{account.OpenAI: true}
	if got, _ := a.accounts(t); !got["openai"].Ready || !got["openai"].Reads {
		t.Errorf("openai = %+v, want it ready, with agents that can always read", got["openai"])
	}
}

// Another address has models of its own, of which this server knows nothing.
func TestModels_OfAnAddressOfOnesOwn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for address, known := range map[string]bool{"https://api.anthropic.com": true, "https://eu.anthropic.com/v1": true, "https://models.example.com": false, "https://notanthropic.com": false} {
		must(t, os.WriteFile(a.env, []byte("ANTHROPIC_BASE_URL="+address+"\n"), 0o600))
		if got, _ := a.accounts(t); len(got["claude"].Models) > 0 != known || len(got["openai"].Models) == 0 {
			t.Errorf("%s: claude has %d models, want some: %v", address, len(got["claude"].Models), known)
		}
	}
}

// The settings hold a model for each kind of work. Settings of an earlier version name
// harnesses, and are shown as the accounts of those until a model is chosen in their place.
func TestModels_AreChosenInTheSettings(t *testing.T) {
	t.Parallel()
	type chosen struct {
		Model string `json:"model"`
		Test  string `json:"test_model"`
		Small string `json:"small_model"`
	}
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("WALLFACER_DEFAULT_SANDBOX=codex\nWALLFACER_SANDBOX_TITLE=claude\n"), 0o600))
	settings := func() chosen { return decode[chosen](t, a.do(http.MethodGet, "/api/env", "")) }
	if got, want := settings(), (chosen{"openai", "", "claude"}); got != want {
		t.Errorf("settings of an earlier version = %+v, want %+v", got, want)
	}
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"model":" opus ","test_model":"gpt-5"}`), http.StatusNoContent, "")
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
	for _, tc := range []struct {
		name  string
		check runner.AccountCheck
		err   error
		want  []string
	}{
		{"works", runner.AccountCheck{Answer: "PASS", Verdict: "pass"}, nil, []string{`"works":true`}},
		{"says no", runner.AccountCheck{Answer: "FAIL: no network", Verdict: "fail"}, nil, []string{`"works":false`, "no network"}},
		{"says something else", runner.AccountCheck{Answer: "Hello"}, nil, []string{`"works":false`, "Hello"}},
		{"not signed in", runner.AccountCheck{}, errors.New("Invalid API key"), []string{`"works":false`, "Invalid API key", `"sign_in_again":true`}},
		{"not installed", runner.AccountCheck{}, fmt.Errorf("launch agent: %w", &harness.NotInstalledError{Program: harness.Program{Command: "claude", Setting: "WALLFACER_HOST_CLAUDE_BINARY"}}),
			[]string{`"works":false`, "The command claude was not found. Install it, or set WALLFACER_HOST_CLAUDE_BINARY"}},
		{"too slow", runner.AccountCheck{}, context.DeadlineExceeded, []string{`"works":false`, "no answer within 2 min"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.r.CheckAccountFn = func(_ context.Context, id account.ID, envFile, prompt string) (runner.AccountCheck, error) {
				b, err := os.ReadFile(envFile)
				must(t, err)
				if id != account.Claude || !strings.Contains(string(b), key) || !strings.Contains(prompt, "PASS") {
					t.Errorf("asked %s %q with the settings %s", id, prompt, b)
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
		`{"api_key":"x"}`:                  `"settings_account_unknown"`,
	} {
		wantReply(t, a.do(http.MethodPost, "/api/env/test", body), http.StatusUnprocessableEntity, want)
	}
}
