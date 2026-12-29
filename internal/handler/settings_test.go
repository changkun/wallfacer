// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/jsontext"
	"net/http"
	"os"
	"strings"
	"testing"
)

type settings struct {
	APIKey        string `json:"api_key"`
	OAuthToken    string `json:"oauth_token"`
	OpenAIAPIKey  string `json:"openai_api_key"`
	Model         string `json:"model"`
	MaxAgents     int    `json:"max_agents"`
	AgentNice     int    `json:"agent_nice"`
	ReviewForks   int    `json:"review_forks"`
	ReviewRounds  int    `json:"review_rounds"`
	ReviewCostCap int    `json:"review_cost_cap"`
}

// The settings have the number of tests that run at once only where it is not the usual one,
// and 0 brings that back.
func TestSettings_AnotherNumberOfTests(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, step := range []struct{ sent, stored string }{{"", ""}, {"4", "4"}, {"0", ""}, {"2", ""}} {
		if step.sent != "" {
			wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_test_parallel_tasks":`+step.sent+`}`), http.StatusNoContent, "")
		}
		got := decode[map[string]jsontext.Value](t, a.do(http.MethodGet, "/api/env", ""))["max_test_parallel_tasks"]
		if string(got) != step.stored {
			t.Errorf("after %q the settings have %q, want %q", step.sent, got, step.stored)
		}
	}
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
		"max_test_parallel_tasks": {[]string{"1", "3"}, []string{"-1", "1.5"}, `"min":0`},
		"max_agents":              {[]string{"0", "7"}, []string{"-3"}, `"min":0`},
		"agent_nice":              {[]string{"-1", "5", "19"}, []string{"-9", "40"}, `"max":19`},
		"review_forks":            {[]string{"1", "2"}, []string{"0"}, `"min":1`},
		"review_rounds":           {[]string{"1", "5"}, []string{"-1"}, `"min":1`},
		"review_cost_cap":         {[]string{"1", "5000"}, []string{"0", "1e12"}, `"min":1`},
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
				rec := a.do(http.MethodPut, "/api/env", `{"model":"other","`+field+`":`+v+`}`)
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

func TestSettings_SwitchesAreStored(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, on := range []string{"true", "false"} {
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"terminal_enabled":`+on+`}`), http.StatusNoContent, "")
		wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"terminal_enabled":`+on)
	}
}

// A saved key is answered in part only, and an empty one leaves it alone.
func TestSettings_KeysAreMaskedAndNotClearedByAccident(t *testing.T) {
	t.Parallel()
	const key = "sk-ant-0123456789abcdefghij"
	a := newAPI(t)
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"api_key":"`+key+`","model":"gpt-5"}`), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"api_key":"","oauth_token":""}`), http.StatusNoContent, "")

	rec := a.do(http.MethodGet, "/api/env", "")
	if strings.Contains(rec.Body.String(), key) {
		t.Error("the answer holds the whole key")
	}
	got := decode[settings](t, rec)
	if got.APIKey == "" || got.Model != "gpt-5" {
		t.Errorf("settings = %+v, want the key and the model kept", got)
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
		wantReply(t, a.do(http.MethodPut, "/api/env", toJSON(t, map[string]string{"base_url": address})),
			http.StatusUnprocessableEntity, `"field":"base_url"`)
		wantReply(t, a.do(http.MethodPost, "/api/env/test", toJSON(t, map[string]string{"account": "openai", "openai_base_url": address})),
			http.StatusUnprocessableEntity, `"field":"openai_base_url"`)
	}
	if tasks := a.s.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("a refused check created %d tasks", len(tasks))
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

// A workspace names the parallel limit that holds for it: its own, or else the
// one of the server.
func TestWorkspace_ParallelLimit(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.ws
	check := func(when string, want int) {
		t.Helper()
		rec := a.do(http.MethodGet, "", "")
		wantReply(t, rec, http.StatusOK, `"parallel_limit":`)
		got := decode[struct {
			ParallelLimit int `json:"parallel_limit"`
		}](t, rec).ParallelLimit
		if got != want {
			t.Errorf("%s: parallel_limit = %d, want %d", when, got, want)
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
}
