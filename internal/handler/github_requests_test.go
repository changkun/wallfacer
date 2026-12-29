// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"
)

func TestGitHubRequests_WhatIsMissingIsNamed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"POST", "/api/github/connect", "", http.StatusServiceUnavailable, "github_not_set_up"},
		{"DELETE", "/api/github", "", http.StatusServiceUnavailable, "github_not_set_up"},
		{"PUT", "/api/github/app", `{}`, http.StatusServiceUnavailable, "github_not_set_up"},
	} {
		wantReply(t, a.do(tc.method, tc.path, tc.body), tc.status, `"code":"`+tc.code+`"`)
	}
}
