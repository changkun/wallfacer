// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
)

type settings struct {
	APIKey           string `json:"api_key"`
	OAuthToken       string `json:"oauth_token"`
	OpenAIAPIKey     string `json:"openai_api_key"`
	DefaultSandbox   string `json:"default_sandbox"`
	MaxAgents        int    `json:"max_agents"`
	AgentNice        int    `json:"agent_nice"`
	ReviewForks      int    `json:"review_forks"`
	ReviewRounds     int    `json:"review_rounds"`
	ReviewCostCap    int    `json:"review_cost_cap"`
	AutoPushEnabled  bool   `json:"auto_push_enabled"`
	AutoPushThresh   int    `json:"auto_push_threshold"`
	OversightMinutes int    `json:"oversight_interval"`
}

func (a *api) settings(t *testing.T) settings {
	t.Helper()
	rec := a.do(http.MethodGet, "/api/env", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[settings](t, rec)
}

// A number that a setting cannot hold is refused with its range, and nothing of
// the request is stored.
func TestSettings_NumbersOutOfRangeAreRefused(t *testing.T) {
	t.Parallel()
	for field, tc := range map[string]struct {
		good, bad []string
		limits    string
	}{
		"max_parallel_tasks":      {[]string{"1", "20"}, []string{"0", "-1", "2.7"}, `"min":1`},
		"max_test_parallel_tasks": {[]string{"1", "3"}, []string{"0", "1.5"}, `"min":1`},
		"max_agents":              {[]string{"0", "7"}, []string{"-3"}, `"min":0`},
		"agent_nice":              {[]string{"-1", "5", "19"}, []string{"-9", "40"}, `"max":19`},
		"review_forks":            {[]string{"1", "2"}, []string{"0"}, `"min":1`},
		"review_rounds":           {[]string{"1", "5"}, []string{"-1"}, `"min":1`},
		"review_cost_cap":         {[]string{"1", "5000"}, []string{"0", "1e12"}, `"min":1`},
		"oversight_interval":      {[]string{"0", "60", "120"}, []string{"-5", "500"}, `"max":120`},
		"archived_tasks_per_page": {[]string{"1", "200"}, []string{"0", "999"}, `"max":200`},
		"auto_push_threshold":     {[]string{"1", "5"}, []string{"0"}, `"min":1`},
	} {
		t.Run(field, func(t *testing.T) {
			a := newAPI(t)
			stored := func() string {
				t.Helper()
				rec := a.do(http.MethodGet, "/api/env", "")
				wantReply(t, rec, http.StatusOK, "")
				return string(decode[map[string]jsontext.Value](t, rec)[field])
			}
			for _, v := range tc.good {
				wantReply(t, a.do(http.MethodPut, "/api/env", `{"`+field+`":`+v+`}`), http.StatusNoContent, "")
				if got := stored(); got != v {
					t.Errorf("stored %s, want %s", got, v)
				}
			}
			before := stored()
			for _, v := range tc.bad {
				rec := a.do(http.MethodPut, "/api/env", `{"default_model":"other","`+field+`":`+v+`}`)
				wantReply(t, rec, http.StatusUnprocessableEntity, `"code":"settings_number_out_of_range"`)
				for _, want := range []string{`"field":"` + field + `"`, tc.limits} {
					if !strings.Contains(rec.Body.String(), want) {
						t.Errorf("the refusal of %s lacks %s: %s", v, want, rec.Body)
					}
				}
				if got := stored(); got != before {
					t.Errorf("%s changed the setting from %s to %s", v, before, got)
				}
			}
			b, err := os.ReadFile(a.env)
			must(t, err)
			if strings.Contains(string(b), "other") {
				t.Error("the rest of a refused request was stored")
			}
		})
	}
}

// A harness or an activity that does not exist is refused.
func TestSettings_UnknownHarnessIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, body := range []string{
		`{"default_sandbox":"cluade"}`,
		`{"sandbox_by_activity":{"testing":"cluade"}}`,
		`{"sandbox_by_activity":{"tseting":"codex"}}`,
	} {
		wantReply(t, a.do(http.MethodPut, "/api/env", body), http.StatusUnprocessableEntity, `"code":"settings_harness_unknown"`)
	}
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"default_sandbox":"codex","sandbox_by_activity":{"testing":"","title":"Claude"}}`), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"activity_sandboxes":{"title":"claude"}`)
}

func TestSettings_SwitchesAreStored(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, on := range []string{"true", "false"} {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"auto_push_enabled":`+on+`,"terminal_enabled":`+on+`}`), http.StatusNoContent, "")
		if got := a.settings(t).AutoPushEnabled; got != (on == "true") {
			t.Errorf("auto push = %v after %s", got, on)
		}
		wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"terminal_enabled":`+on)
	}
}

// A saved key is answered in part only, and an empty one leaves it alone.
func TestSettings_KeysAreMaskedAndNotClearedByAccident(t *testing.T) {
	t.Parallel()
	const key = "sk-ant-0123456789abcdefghij"
	a := newAPI(t)
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"api_key":"`+key+`","default_sandbox":"codex"}`), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"api_key":"","oauth_token":""}`), http.StatusNoContent, "")

	rec := a.do(http.MethodGet, "/api/env", "")
	if strings.Contains(rec.Body.String(), key) {
		t.Error("the answer holds the whole key")
	}
	got := decode[settings](t, rec)
	if got.APIKey == "" || got.DefaultSandbox != "codex" {
		t.Errorf("settings = %+v, want the key and the harness kept", got)
	}
	b, err := os.ReadFile(a.env)
	must(t, err)
	if !strings.Contains(string(b), key) {
		t.Error("the settings file lost the key")
	}
}

func TestSettings_UnusableAddressIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, address := range []string{"http://example.com", "https://", "https://localhost", "https://10.0.0.1", "https://exa mple.com"} {
		for field, path := range map[string]string{"base_url": "/api/env", "openai_base_url": "/api/env/test"} {
			method := http.MethodPut
			if path == "/api/env/test" {
				method = http.MethodPost
			}
			wantReply(t, a.do(method, path, toJSON(t, map[string]string{field: address})), http.StatusUnprocessableEntity, `"field":"`+field+`"`)
		}
	}
	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 0 {
		t.Errorf("a refused check created %d tasks (%v)", len(tasks), err)
	}
}

func TestSettings_FileThatCannotBeReadOrWritten(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	must(t, os.Remove(a.env))
	must(t, os.Mkdir(a.env, 0o700))
	wantReply(t, a.do(http.MethodGet, "/api/env", ""), http.StatusInternalServerError, `"code":"settings_not_read"`)
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_agents":2}`), http.StatusInternalServerError, `"code":"settings_not_saved"`)
}

// Auto-push is one setting: what one screen writes the other one shows.
func TestConfig_AutoPushIsOneSwitch(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	check := func(on bool) {
		t.Helper()
		if got := a.settings(t).AutoPushEnabled; got != on {
			t.Errorf("the settings say auto push %v, want %v", got, on)
		}
		if got := decode[struct{ Autopush bool }](t, a.do(http.MethodGet, "/api/config", "")).Autopush; got != on {
			t.Errorf("the board says auto push %v, want %v", got, on)
		}
	}
	for _, on := range []bool{true, false} {
		body := toJSON(t, map[string]bool{"autopush": on})
		wantReply(t, a.do(http.MethodPut, "/api/config", body), http.StatusOK, body[1:len(body)-1])
		check(on)
		wantReply(t, a.do(http.MethodPut, "/api/env", toJSON(t, map[string]bool{"auto_push_enabled": !on})), http.StatusNoContent, "")
		check(!on)
	}
}

// A switch that cannot be saved is not turned, and neither are those sent along.
func TestConfig_AutoPushThatCannotBeSaved(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	must(t, os.Remove(a.env))
	must(t, os.Mkdir(a.env, 0o700))
	wantReply(t, a.do(http.MethodPut, "/api/config", `{"autopush":true,"autotest":true}`), http.StatusInternalServerError, `"code":"settings_not_saved"`)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"autotest":false`)
}

func TestConfig_HarnessChoicesAreShown(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	must(t, os.WriteFile(a.env, []byte("WALLFACER_DEFAULT_SANDBOX=codex\nWALLFACER_SANDBOX_TITLE=cursor\n"), 0o600))
	rec := a.do(http.MethodGet, "/api/config", "")
	wantReply(t, rec, http.StatusOK, `"default_sandbox":"codex"`)
	got := decode[struct {
		Sandboxes  []string          `json:"sandboxes"`
		Activities map[string]string `json:"activity_sandboxes"`
	}](t, rec)
	if got.Activities["title"] != "cursor" {
		t.Errorf("activity harnesses = %v", got.Activities)
	}
	seen := map[string]bool{}
	for _, s := range got.Sandboxes {
		if seen[s] {
			t.Errorf("%s is listed twice", s)
		}
		seen[s] = true
	}
}

// Testing a harness asks its agent with the settings that were sent, and leaves
// no task behind.
func TestHarnessTest_AsksTheAgent(t *testing.T) {
	t.Parallel()
	const key = "sk-ant-from-the-form-0123456789"
	a := newAPI(t)
	for _, tc := range []struct {
		name  string
		check runner.HarnessCheck
		err   error
		want  []string
	}{
		{"works", runner.HarnessCheck{Answer: "PASS", Verdict: "pass"}, nil, []string{`"status":"done"`, `"last_test_result":"pass"`}},
		{"says no", runner.HarnessCheck{Answer: "FAIL: no network", Verdict: "fail"}, nil, []string{`"status":"failed"`, `"last_test_result":"fail"`, "no network"}},
		{"says something else", runner.HarnessCheck{Answer: "Hello"}, nil, []string{`"status":"failed"`, "Hello"}},
		{"not signed in", runner.HarnessCheck{}, errors.New("Invalid API key"), []string{`"status":"failed"`, "Invalid API key", `"reauth_available":true`}},
		{"not installed", runner.HarnessCheck{}, fmt.Errorf("launch agent: %w", &executor.MissingBinaryError{Command: "claude", Setting: "WALLFACER_HOST_CLAUDE_BINARY"}),
			[]string{`"status":"failed"`, "The command claude was not found. Install it, or set WALLFACER_HOST_CLAUDE_BINARY"}},
		{"too slow", runner.HarnessCheck{}, context.DeadlineExceeded, []string{`"status":"failed"`, "no answer within 2 min"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.r.CheckHarnessFn = func(_ context.Context, id harness.ID, envFile, prompt string) (runner.HarnessCheck, error) {
				b, err := os.ReadFile(envFile)
				must(t, err)
				if id != harness.Claude || !strings.Contains(string(b), key) || !strings.Contains(prompt, "PASS") {
					t.Errorf("asked %s %q with the settings %s", id, prompt, b)
				}
				return tc.check, tc.err
			}
			rec := a.do(http.MethodPost, "/api/env/test", `{"sandbox":"claude","timeout":2,"api_key":"`+key+`"}`)
			for _, want := range tc.want {
				wantReply(t, rec, http.StatusOK, want)
			}
		})
	}
	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 0 {
		t.Errorf("the tests left %d tasks (%v)", len(tasks), err)
	}
	wantReply(t, a.do(http.MethodPost, "/api/env/test", `{"timeout":0}`), http.StatusUnprocessableEntity, `"field":"timeout"`)
}

// The configuration names the parallel limit that holds for the open workspace:
// its own, or else the one of the server.
func TestConfig_MaxParallel(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.activeWorkspace(t)
	check := func(when string, want int) {
		t.Helper()
		rec := a.do(http.MethodGet, "/api/config", "")
		wantReply(t, rec, http.StatusOK, `"max_parallel":`)
		got := decode[struct {
			MaxParallel int `json:"max_parallel"`
		}](t, rec).MaxParallel
		if got != want {
			t.Errorf("%s: max_parallel = %d, want %d", when, got, want)
		}
	}
	set := func(path, body string) {
		t.Helper()
		rec := a.do(http.MethodPut, path, body)
		if rec.Code >= http.StatusBadRequest {
			t.Fatalf("PUT %s %s: %d %s", path, body, rec.Code, rec.Body)
		}
	}
	set("/api/env", `{"max_parallel_tasks":7}`)
	check("the limit of the server", 7)
	set("/api/workspaces/"+id, `{"max_parallel":2}`)
	check("the limit of the workspace", 2)
	set("/api/workspaces/"+id, `{"max_parallel":0}`)
	check("a workspace without a limit", 0)
	set("/api/workspaces/"+id, `{"max_parallel":null}`)
	check("the limit of the workspace is taken back", 7)
	wantReply(t, a.do(http.MethodDelete, "/api/workspaces/"+id, ""), http.StatusOK, "")
	check("no open workspace", 0)
}
