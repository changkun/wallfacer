// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
)

// An agent describes a new one from what it is to be good at. Nothing is stored.
func TestDraftAgent(t *testing.T) {
	t.Parallel()
	const described = `{"name":" Critic ","description":"Looks for gaps.","instructions":"Read the change.","files":"read"}`
	for name, tc := range map[string]struct {
		body, answer string
		err          error
		code         int
		want         string
		asked        int
	}{
		"described": {`{"purpose":"find gaps"}`, described, nil, http.StatusOK,
			`{"title":"Critic","description":"Looks for gaps.","prompt_tmpl":"Read the change.","capabilities":["workspace.read"]}`, 1},
		"without files":     {`{"purpose":"think"}`, `{"name":"T","description":"","instructions":"Think.","files":"none"}`, nil, http.StatusOK, `"capabilities":[]`, 1},
		"nothing asked for": {`{"purpose":" "}`, described, nil, http.StatusUnprocessableEntity, "agent_purpose_missing", 0},
		"no instructions":   {`{"purpose":"think"}`, `{"name":"T","description":"","instructions":"","files":"none"}`, nil, http.StatusBadGateway, `"problem":"no_form"`, 2},
		"other files":       {`{"purpose":"think"}`, `{"name":"T","description":"","instructions":"Think.","files":"all"}`, nil, http.StatusBadGateway, `"problem":"no_form"`, 2},
		"at the limit":      {`{"purpose":"think"}`, "", runner.ErrLimit, http.StatusBadGateway, `"problem":"limit"`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAPI(t)
			asked := a.answers(tc.answer, tc.err)
			wantReply(t, a.do(http.MethodPost, "/agents/draft", tc.body), tc.code, tc.want)
			if len(asked()) != tc.asked {
				t.Fatalf("asked %d times, want %d", len(asked()), tc.asked)
			}
			for i, prompt := range asked() {
				if !strings.Contains(prompt, `"Implementation"`) || strings.Contains(prompt, "could not be used") != (i > 0) {
					t.Errorf("question %d is %q", i+1, prompt)
				}
			}
		})
	}
}
