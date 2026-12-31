// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestGitHubConnection_WithACode(t *testing.T) {
	t.Parallel()
	a, gh := newAPI(t), githubtest.New(t)
	wantReply(t, a.do(http.MethodGet, "/api/github", ""), http.StatusOK, `"available":false`)

	a.app.SetGitHub(github.NewConnection(func() github.App { return gh.App }, &githubtest.Kept{}))
	rec := a.do(http.MethodPost, "/api/github/connect", "")
	wantReply(t, rec, http.StatusOK, `"login":""`)
	if code := decode[github.Status](t, rec).Code; code == nil || code.Code == "" || code.URL == "" {
		t.Fatalf("answer = %s, want a code", rec.Body)
	}
	gh.Allow("octo")
	testwait.For(t, func() bool {
		return decode[github.Status](t, a.do(http.MethodGet, "/api/github", "")).Login == "octo"
	})
	if body := a.do(http.MethodGet, "/api/github", "").Body.String(); strings.Contains(body, "ghu_") || strings.Contains(body, "ghr_") {
		t.Errorf("the answer shows a token: %s", body)
	}
	wantReply(t, a.do(http.MethodDelete, "/api/github", ""), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodGet, "/api/github", ""), http.StatusOK, `"login":""`)
}

func TestGitHubConnection_SaysWhyThereIsNone(t *testing.T) {
	t.Parallel()
	a, gh, kept := newAPI(t), githubtest.New(t), &githubtest.Kept{}
	app := github.App{}
	a.app.SetGitHub(github.NewConnection(func() github.App { return app }, kept))
	wantReply(t, a.do(http.MethodPost, "/api/github/connect", ""), http.StatusConflict, `"github_no_app"`)

	app = gh.App
	gh.Refuse("/login/device/code", reply(http.StatusNotFound, `{"error":"Not Found"}`))
	wantReply(t, a.do(http.MethodPost, "/api/github/connect", ""), http.StatusConflict, `"github_app_refused"`)
	gh.Refuse("/login/device/code", reply(http.StatusBadGateway, ""))
	wantReply(t, a.do(http.MethodPost, "/api/github/connect", ""), http.StatusBadGateway, `"github_unavailable"`)

	kept.Fail(errors.New("read-only"))
	wantReply(t, a.do(http.MethodDelete, "/api/github", ""), http.StatusInternalServerError, `"github_not_disconnected"`)

	broken := &githubtest.Kept{}
	must(t, broken.Save("{"))
	a.app.SetGitHub(github.NewConnection(func() github.App { return app }, broken))
	wantReply(t, a.do(http.MethodGet, "/api/github", ""), http.StatusInternalServerError, `"github_connection_not_read"`)
}

func TestGitHubApp_IsSetForThisComputer(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	read := func() github.App {
		cfg, err := envconfig.Parse(a.env)
		must(t, err)
		return github.App{URL: cfg.GitHubURL, ClientID: cfg.GitHubClientID, Name: cfg.GitHubApp}
	}
	a.app.SetGitHub(github.NewConnection(read, &githubtest.Kept{}))
	for _, tt := range []struct {
		body string
		want github.App
	}{
		{`{"client_id":" Iv1.a ","name":"tally","url":""}`, github.App{ClientID: "Iv1.a", Name: "tally"}},
		{`{"client_id":"Iv1.a","name":"","url":"https://github.com/"}`, github.App{ClientID: "Iv1.a"}},
		{`{"client_id":"Iv1.a","name":"","url":"https://git.example.com:8443/"}`, github.App{ClientID: "Iv1.a", URL: "https://git.example.com:8443"}},
		{`{"client_id":"","name":"","url":""}`, github.App{}},
	} {
		rec := a.do(http.MethodPut, "/api/github/app", tt.body)
		wantReply(t, rec, http.StatusOK, "")
		if got := decode[github.Status](t, rec); got.App != tt.want || got.Available != (tt.want.ClientID != "") || read() != tt.want {
			t.Errorf("%s: answer %+v, settings %+v; want %+v", tt.body, got, read(), tt.want)
		}
	}
	for _, address := range []string{"http://git.example.com", "git.example.com", "https://git.example.com/api", "https://me@git.example.com", "https://"} {
		wantReply(t, a.do(http.MethodPut, "/api/github/app", `{"client_id":"Iv1.a","name":"","url":"`+address+`"}`), http.StatusBadRequest, `"github_app_address"`)
	}
	if got := read(); got != (github.App{}) {
		t.Errorf("a refused address changed the settings to %+v", got)
	}
}
