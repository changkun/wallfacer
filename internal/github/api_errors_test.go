// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// answer starts a server that gives every request the same status and body.
func answer(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, HTTP: srv.Client()}
}

// transportFunc answers requests without a network.
type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestGitHub_ClientResolvesTheRequestURL holds which address a path becomes:
// the public API without a base URL, one slash after a base URL that ends in
// one, and an absolute URL (a next-page link) as it is.
func TestGitHub_ClientResolvesTheRequestURL(t *testing.T) {
	tests := []struct{ name, base, path, want string }{
		{"public API", "", "/user", "https://api.github.com/user"},
		{"trailing slash", "https://ghe.example.test/api/v3/", "/user", "https://ghe.example.test/api/v3/user"},
		{"absolute https", "https://ghe.example.test", "https://api.github.com/x?page=2", "https://api.github.com/x?page=2"},
		{"absolute http", "https://ghe.example.test", "http://other.example.test/x", "http://other.example.test/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			c := &Client{BaseURL: tt.base, HTTP: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				got = r.URL.String()
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
			})}}
			if _, err := c.Do(context.Background(), liveToken(), http.MethodGet, tt.path, nil); err != nil {
				t.Fatalf("Do: %v", err)
			}
			if got != tt.want {
				t.Errorf("requested %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGitHub_ClientContentTypeOnlyWithABody(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Content-Type"))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL} // no HTTP client: the default one is used
	if _, err := c.Do(context.Background(), liveToken(), http.MethodGet, "/x", nil); err != nil {
		t.Fatalf("GET: %v", err)
	}
	if _, err := c.Do(context.Background(), liveToken(), http.MethodPost, "/x", strings.NewReader("{}")); err != nil {
		t.Fatalf("POST: %v", err)
	}
	if len(got) != 2 || got[0] != "" || got[1] != "application/json" {
		t.Errorf("Content-Type per request = %q, want none and then application/json", got)
	}
}

func TestGitHub_ClientReportsTransportFailures(t *testing.T) {
	ctx := context.Background()

	_, err := (&Client{}).Do(ctx, liveToken(), "BAD METHOD", "/x", nil)
	wantErrorContaining(t, err, "build request")

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, err = (&Client{BaseURL: gone.URL}).Do(ctx, liveToken(), http.MethodGet, "/x", nil)
	wantErrorContaining(t, err, "github: request")

	short := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("short"))
	}))
	defer short.Close()
	_, err = (&Client{BaseURL: short.URL}).Do(ctx, liveToken(), http.MethodGet, "/x", nil)
	wantErrorContaining(t, err, "read body")
}

// TestGitHub_APIErrorMessage holds the text an error carries when the body is
// GitHub's own shape, something else, long, or missing.
func TestGitHub_APIErrorMessage(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"message field", `{"message":"Bad credentials"}`, "Bad credentials"},
		{"not JSON", "  <html>gateway</html>\n", "<html>gateway</html>"},
		{"JSON without a message", `{"error":"x"}`, `{"error":"x"}`},
		{"long body is cut", strings.Repeat("a", 500), strings.Repeat("a", 200) + "…"},
		{"no body", "", "(no body)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := answer(t, http.StatusBadGateway, tt.body).Do(context.Background(), liveToken(), http.MethodGet, "/x", nil)
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want an *APIError", err)
			}
			if apiErr.Message != tt.want {
				t.Errorf("message = %q, want %q", apiErr.Message, tt.want)
			}
			if want := "github: api status 502: " + tt.want; apiErr.Error() != want {
				t.Errorf("Error() = %q, want %q", apiErr.Error(), want)
			}
			for _, sentinel := range []error{ErrUnauthorized, ErrForbidden, ErrRateLimited, ErrNotFound, ErrNotConnected} {
				if errors.Is(err, sentinel) {
					t.Errorf("a 502 matches %v", sentinel)
				}
			}
		})
	}
}

// TestGitHub_WritesReportUnreadableAnswers holds that an answer which is not
// the expected JSON is an error for each write call.
func TestGitHub_WritesReportUnreadableAnswers(t *testing.T) {
	ctx := context.Background()
	c := answer(t, http.StatusCreated, "not json")

	pr, err := CreatePull(ctx, c, liveToken(), "o", "r", CreatePullParams{Head: "f"})
	wantErrorContaining(t, err, "decode created pull")
	if pr != nil {
		t.Errorf("pull = %+v beside an error", pr)
	}
	cm, err := CreateComment(ctx, c, liveToken(), "o", "r", 1, "x")
	wantErrorContaining(t, err, "decode comment")
	if cm != nil {
		t.Errorf("comment = %+v beside an error", cm)
	}
	if pr, err := PullForBranch(ctx, c, liveToken(), "o", "r", "f"); err == nil || pr != nil {
		t.Errorf("PullForBranch = %+v, %v; want an error and no pull", pr, err)
	}
}

// TestGitHub_CreatePullKeepsTheRefusalWhenTheLookupFails holds that a 422
// whose follow-up lookup fails is reported as the 422, not as the lookup.
func TestGitHub_CreatePullKeepsTheRefusalWhenTheLookupFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"Validation failed"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	_, err := CreatePull(context.Background(), &Client{BaseURL: srv.URL}, liveToken(), "o", "r", CreatePullParams{Head: "f"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnprocessableEntity || apiErr.Message != "Validation failed" {
		t.Fatalf("error = %v, want the 422 GitHub answered the create with", err)
	}
}

// TestGitHub_PullForBranchMapsThePull holds the query the lookup sends and
// every field of the pull it returns.
func TestGitHub_PullForBranchMapsThePull(t *testing.T) {
	var path, state, head string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, state, head = r.URL.Path, r.URL.Query().Get("state"), r.URL.Query().Get("head")
		_, _ = w.Write([]byte(`[{"number":5,"title":"T","state":"open","draft":true,"body":"B","html_url":"https://github.com/o/r/pull/5",
			"created_at":"2026-01-02T03:04:05Z","updated_at":"yesterday","user":{"login":"me"},"head":{"label":"O:task/a b&c"}}]`))
	}))
	defer srv.Close()
	pr, err := PullForBranch(context.Background(), &Client{BaseURL: srv.URL}, liveToken(), "o", "r", "task/a b&c")
	if err != nil {
		t.Fatalf("PullForBranch: %v", err)
	}
	if path != "/repos/o/r/pulls" || state != "open" || head != "o:task/a b&c" {
		t.Errorf("asked %s state=%q head=%q", path, state, head)
	}
	want := PullRequest{
		Number: 5, Title: "T", State: "open", Author: "me", Draft: true, Body: "B",
		HTMLURL:   "https://github.com/o/r/pull/5",
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		// updated_at does not parse and stays zero.
	}
	if *pr != want {
		t.Errorf("pull = %+v\nwant   %+v", *pr, want)
	}
}

// TestGitHub_PullForBranchPicksItsBranch answers with every open pull request,
// as GitHub does for a filter it does not understand, and expects the one of
// the branch or none.
func TestGitHub_PullForBranchPicksItsBranch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"number":1,"head":{"label":"o:other"}},{"number":2,"head":{"label":"fork:mine"}},
			{"number":3,"head":{"label":"o:mine"}},{"number":4}]`))
	}))
	defer srv.Close()
	for head, want := range map[string]int{"mine": 3, "fork:mine": 2, "other": 1, "Mine": 0, "gone": 0} {
		got, err := PullForBranch(context.Background(), &Client{BaseURL: srv.URL}, liveToken(), "o", "r", head)
		if err != nil {
			t.Fatalf("PullForBranch(%q): %v", head, err)
		}
		if (got == nil) != (want == 0) || got != nil && got.Number != want {
			t.Errorf("PullForBranch(%q) = %+v, want number %d", head, got, want)
		}
	}
}

// TestGitHub_BrokerAnswers holds how each answer of the identity service is
// read: which mean "connect GitHub first" and which are failures.
func TestGitHub_BrokerAnswers(t *testing.T) {
	tests := []struct {
		name, body   string
		status       int
		notConnected bool
		errContains  string
	}{
		{"brokering is off", "", http.StatusServiceUnavailable, true, ""},
		{"no access token", `{"login":"octocat"}`, http.StatusOK, true, ""},
		{"not JSON", "oops", http.StatusOK, false, "decode broker token"},
		{"service failure", "boom", http.StatusBadGateway, false, "broker status 502: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := answer(t, tt.status, tt.body)
			b := &HTTPBroker{AuthBaseURL: c.BaseURL + "/", TokenSource: staticSource("t")}
			tok, err := b.Token(context.Background(), Principal{})
			if tok != nil {
				t.Errorf("token = %+v, want none", tok)
			}
			if got := errors.Is(err, ErrNotConnected); got != tt.notConnected {
				t.Fatalf("error = %v, want not-connected = %v", err, tt.notConnected)
			}
			if tt.errContains != "" {
				wantErrorContaining(t, err, tt.errContains)
			}
		})
	}
}

func TestGitHub_BrokerWithoutAUsableRequest(t *testing.T) {
	ctx := context.Background()
	refused := func(context.Context) (string, error) { return "", errors.New("session expired") }
	if _, err := (&HTTPBroker{AuthBaseURL: "https://auth.example.test", TokenSource: refused}).Token(ctx, Principal{}); !errors.Is(err, ErrNotConnected) {
		t.Errorf("no session token: error = %v, want ErrNotConnected", err)
	}

	_, err := (&HTTPBroker{AuthBaseURL: "://bad", TokenSource: staticSource("t")}).Token(ctx, Principal{})
	wantErrorContaining(t, err, "build broker request")

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	_, err = (&HTTPBroker{AuthBaseURL: gone.URL, TokenSource: staticSource("t")}).Token(ctx, Principal{})
	wantErrorContaining(t, err, "broker request")
}

// TestGitHub_BrokerUnreadableExpiry holds that a token whose expiry does not
// parse is still usable and carries no expiry.
func TestGitHub_BrokerUnreadableExpiry(t *testing.T) {
	c := answer(t, http.StatusOK, `{"access_token":"ghu_x","expires_at":"soon"}`)
	tok, err := (&HTTPBroker{AuthBaseURL: c.BaseURL, TokenSource: staticSource("t")}).Token(context.Background(), Principal{})
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if !tok.Expiry.IsZero() || !tok.Valid() {
		t.Errorf("token = %+v, want a usable token without an expiry", tok)
	}
}
