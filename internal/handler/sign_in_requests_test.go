// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/handler"
)

func TestSignInRequests_WhatIsMissingIsNamed(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"POST", "/api/auth/device/start", "", http.StatusServiceUnavailable, "sign_in_code_unavailable"},
		{"GET", "/api/auth/device/poll", "", http.StatusServiceUnavailable, "sign_in_code_unavailable"},
		{"POST", "/api/auth/device/cancel", "", http.StatusServiceUnavailable, "sign_in_code_unavailable"},
		{"POST", "/api/github/connect", "", http.StatusServiceUnavailable, "github_not_set_up"},
		{"DELETE", "/api/github", "", http.StatusServiceUnavailable, "github_not_set_up"},
		{"PUT", "/api/github/app", `{}`, http.StatusServiceUnavailable, "github_not_set_up"},
		{"POST", "/api/github/pulls", `{"repo":"o"}`, http.StatusBadRequest, "github_repository_invalid"},
		{"POST", "/api/github/pulls", `{"repo":"o/r","base":"main","head":"x"}`, http.StatusBadRequest, "github_pull_incomplete"},
		{"POST", "/api/github/pulls", `{"repo":"o/r","branch":"x"}`, http.StatusBadRequest, "invalid_body"},
		{"POST", "/api/github/comments", `{"repo":"/r","number":1,"body":"x"}`, http.StatusBadRequest, "github_repository_invalid"},
		{"POST", "/api/github/comments", `{"repo":"o/r","body":"x"}`, http.StatusBadRequest, "github_comment_number_missing"},
		{"POST", "/api/github/comments", `{"repo":"o/r","number":1,"body":" "}`, http.StatusBadRequest, "github_comment_empty"},
		{"POST", "/api/github/comments", `{"repo":"o/r","number":1,"body":"x"}`, http.StatusServiceUnavailable, "github_not_set_up"},
	} {
		wantReply(t, a.do(tc.method, tc.path, tc.body), tc.status, `"code":"`+tc.code+`"`)
	}
}

func TestSignInRequests_CodeWithoutTheSignInService(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	a := newAPI(t)
	a.h.SetDeviceAuth(&handler.DeviceAuth{OIDC: oidc.New(oidc.Config{
		AuthURL: gone.URL, ClientID: "wallfacer-local", RedirectURL: gone.URL + "/cb",
		CookieKey: "0011223344556677889900aabbccddeeff", InsecureCookies: true,
	})})
	wantReply(t, a.do(http.MethodPost, "/api/auth/device/start", ""), http.StatusBadGateway, `"code":"sign_in_code_not_given"`)
	wantReply(t, a.do(http.MethodPost, "/api/auth/device/start", `{"org":"x"}`), http.StatusBadRequest, `"code":"invalid_body"`)
}
