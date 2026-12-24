// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"strings"
	"testing"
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

// Numbers outside their range are stored as the nearest allowed one.
func TestSettings_NumbersAreKeptInRange(t *testing.T) {
	cases := []struct {
		name, body string
		read       func(settings) int
		want       int
	}{
		{"agents below zero", `{"max_agents":-3}`, func(s settings) int { return s.MaxAgents }, 0},
		{"agents", `{"max_agents":7}`, func(s settings) int { return s.MaxAgents }, 7},
		{"priority below its minimum", `{"agent_nice":-9}`, func(s settings) int { return s.AgentNice }, -1},
		{"priority above its maximum", `{"agent_nice":40}`, func(s settings) int { return s.AgentNice }, 19},
		{"reviewers", `{"review_forks":0}`, func(s settings) int { return s.ReviewForks }, 1},
		{"review rounds", `{"review_rounds":-1}`, func(s settings) int { return s.ReviewRounds }, 1},
		{"review budget", `{"review_cost_cap":0}`, func(s settings) int { return s.ReviewCostCap }, 1},
		{"review budget in range", `{"review_cost_cap":5000}`, func(s settings) int { return s.ReviewCostCap }, 5000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			wantReply(t, a.do(http.MethodPut, "/api/env", tc.body), http.StatusNoContent, "")
			if got := tc.read(a.settings(t)); got != tc.want {
				t.Errorf("stored %d, want %d", got, tc.want)
			}
		})
	}
}

func TestSettings_SwitchesAreStored(t *testing.T) {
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
	a := newAPI(t)
	for _, address := range []string{"http://example.com", "https://", "https://localhost", "https://10.0.0.1", "https://exa mple.com"} {
		for field, path := range map[string]string{"base_url": "/api/env", "openai_base_url": "/api/env/test"} {
			method := http.MethodPut
			if path == "/api/env/test" {
				method = http.MethodPost
			}
			wantReply(t, a.do(method, path, toJSON(t, map[string]string{field: address})), http.StatusUnprocessableEntity, "invalid "+field)
		}
	}
	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 0 {
		t.Errorf("a refused check created %d tasks (%v)", len(tasks), err)
	}
}

func TestSettings_FileThatCannotBeReadOrWritten(t *testing.T) {
	a := newAPI(t)
	must(t, os.Remove(a.env))
	must(t, os.Mkdir(a.env, 0o700))
	wantReply(t, a.do(http.MethodGet, "/api/env", ""), http.StatusInternalServerError, "failed to read env file")
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_agents":2}`), http.StatusInternalServerError, "failed to update env file")
}

// The auto-push switch of the board is also the one the runner reads.
func TestConfig_AutoPushIsWrittenToTheSettings(t *testing.T) {
	a := newAPI(t)
	for _, on := range []bool{true, false} {
		body := toJSON(t, map[string]bool{"autopush": on})
		wantReply(t, a.do(http.MethodPut, "/api/config", body), http.StatusOK, body[1:len(body)-1])
		wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, body[1:len(body)-1])
		if got := a.settings(t).AutoPushEnabled; got != on {
			t.Errorf("settings say auto push %v, want %v", got, on)
		}
	}
}

func TestConfig_HarnessChoicesAreShown(t *testing.T) {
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
