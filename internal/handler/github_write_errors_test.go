// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
)

// scriptedTokens is a token store and broker whose results a test sets.
type scriptedTokens struct {
	saved              *github.Token
	loadErr, clearErr  error
	fresh              *github.Token
	brokerErr          error
	brokerCalls, saves int
}

func (s *scriptedTokens) Save(_ context.Context, _ github.Principal, t *github.Token) error {
	s.saves++
	s.saved = t
	return nil
}

func (s *scriptedTokens) Load(context.Context, github.Principal) (*github.Token, error) {
	return s.saved, s.loadErr
}
func (s *scriptedTokens) Clear(context.Context, github.Principal) error { return s.clearErr }

func (s *scriptedTokens) Token(context.Context, github.Principal) (*github.Token, error) {
	s.brokerCalls++
	return s.fresh, s.brokerErr
}

func TestGitHubWrite_Refusals(t *testing.T) {
	gh := httptest.NewServer(reply(http.StatusNotFound, `{}`))
	defer gh.Close()
	connected := githubHandlerWithMock(t, gh)
	unreadable := &Handler{}
	unreadable.SetGitHub(&github.Provider{Store: &scriptedTokens{loadErr: errors.New("corrupt")}})

	const pull = `{"repo":"o/r","base":"main","head":"f","title":"T"}`
	const comment = `{"repo":"o/r","number":1,"body":"x"}`
	cases := []struct {
		name string
		fn   http.HandlerFunc
		body string
		code int
		text string
	}{
		{"pull: malformed", connected.GitHubCreatePull, `{`, http.StatusBadRequest, "invalid JSON"},
		{"pull: repo without owner", connected.GitHubCreatePull, `{"repo":"r"}`, http.StatusBadRequest, "repo (owner/name) is required"},
		{"pull: repo without name", connected.GitHubCreatePull, `{"repo":"o/"}`, http.StatusBadRequest, "repo (owner/name) is required"},
		{"pull: GitHub refuses", connected.GitHubCreatePull, pull, http.StatusNotFound, "github not found"},
		{"pull: token unreadable", unreadable.GitHubCreatePull, pull, http.StatusBadGateway, "github token unavailable"},
		{"comment: malformed", connected.GitHubCreateComment, `{`, http.StatusBadRequest, "invalid JSON"},
		{"comment: no repo", connected.GitHubCreateComment, `{"number":1,"body":"x"}`, http.StatusBadRequest, "repo (owner/name) is required"},
		{"comment: GitHub refuses", connected.GitHubCreateComment, comment, http.StatusNotFound, "github not found"},
		{"comment: token unreadable", unreadable.GitHubCreateComment, comment, http.StatusBadGateway, "github token unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReply(t, serve(tc.fn, http.MethodPost, "/", tc.body, ""), tc.code, tc.text)
		})
	}
}

// With a broker wired, asking for the status fetches a connection made on the
// account page and stores it, and the answer links to that page.
func TestGitHubWrite_StatusPicksUpConnectionFromBroker(t *testing.T) {
	tokens := &scriptedTokens{fresh: &github.Token{AccessToken: "ghu_new", Login: "octocat", Expiry: time.Now().Add(time.Hour)}}
	h := &Handler{authURL: "https://auth.example/"}
	h.SetGitHub(&github.Provider{Store: tokens})
	h.SetGitHubBroker(tokens)

	rec := serve(h.GitHubAuthStatus, http.MethodGet, "/", "", "")
	wantReply(t, rec, http.StatusOK, "")
	st := decodeStatus(t, rec.Body.Bytes())
	if !st.Connected || st.Login != "octocat" || !st.CanConnect {
		t.Errorf("status = %+v, want connected as octocat", st)
	}
	if st.ManageURL != "https://auth.example/me" {
		t.Errorf("manage_url = %q", st.ManageURL)
	}
	if tokens.brokerCalls != 1 || tokens.saves != 1 {
		t.Errorf("broker calls = %d, saves = %d, want 1 and 1", tokens.brokerCalls, tokens.saves)
	}
}

// Without a token store the surface exists but can never be connected, and
// there is nothing to disconnect.
func TestGitHubWrite_WithoutTokenStore(t *testing.T) {
	h := &Handler{}
	h.SetGitHub(&github.Provider{})
	st := h.githubStatus(context.Background())
	if !st.Available || st.Connected {
		t.Errorf("status = %+v, want available and not connected", st)
	}
	wantReply(t, serve(h.GitHubAuthDisconnect, http.MethodPost, "/", "", ""), http.StatusServiceUnavailable, "github not configured")
}

func TestGitHubWrite_DisconnectReportsStoreFailure(t *testing.T) {
	h := &Handler{}
	h.SetGitHub(&github.Provider{Store: &scriptedTokens{clearErr: errDiskFull}})
	wantReply(t, serve(h.GitHubAuthDisconnect, http.MethodPost, "/", "", ""), http.StatusInternalServerError, "github disconnect failed")
}
