// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
)

func open(gh *githubtest.Server, keep github.Keeper) *github.Connection {
	return github.NewConnection(func() github.App { return gh.App }, keep)
}

// status asks until the state is what the test waits for. GitHub allows one
// question in a second.
func status(t *testing.T, c *github.Connection, until func(github.Status) bool) github.Status {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		s, err := c.Status(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if until(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("the state stayed %+v", s)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestConnectWithACode(t *testing.T) {
	gh := githubtest.New(t)
	keep := &githubtest.Kept{}
	c := open(gh, keep)
	s, err := c.Status(t.Context())
	if err != nil || !s.Available || s.Login != "" || s.Code != nil {
		t.Fatalf("before: %+v, %v", s, err)
	}
	s, err = c.Connect(t.Context())
	if err != nil || s.Code == nil {
		t.Fatalf("Connect: %+v, %v", s, err)
	}
	if !strings.HasPrefix(s.Code.Code, "ABCD-") || s.Code.URL != gh.URL+"/login/device" || time.Until(s.Code.ExpiresAt) < 14*time.Minute {
		t.Errorf("code = %+v", s.Code)
	}
	if s.RepositoriesURL != gh.URL+"/apps/wallfacer-test/installations/new" {
		t.Errorf("the page for the repositories is %s", s.RepositoriesURL)
	}
	// Reading the state again and again asks GitHub only as often as it allows,
	// which is once in a second.
	const question = "POST /login/oauth/access_token"
	begin := time.Now()
	status(t, c, func(github.Status) bool { return gh.Requests(question) > 0 })
	for range 50 {
		if s, err = c.Status(t.Context()); err != nil || s.Login != "" || s.Code == nil {
			t.Fatalf("while waiting: %+v, %v", s, err)
		}
	}
	if n, took := gh.Requests(question), time.Since(begin); n > int(took.Seconds()) {
		t.Errorf("GitHub was asked %d times in %v", n, took)
	}
	gh.Allow("octo")
	s = status(t, c, func(s github.Status) bool { return s.Login != "" })
	if s.Login != "octo" || s.Code != nil || s.Ended {
		t.Errorf("after: %+v", s)
	}
	if s, err = open(gh, keep).Status(t.Context()); err != nil || s.Login != "octo" {
		t.Errorf("after a restart: %+v, %v", s, err)
	}
}

func TestACodeThatIsRefusedOrEnds(t *testing.T) {
	for _, reason := range []string{"access_denied", "expired_token"} {
		t.Run(reason, func(t *testing.T) {
			gh := githubtest.New(t)
			c := open(gh, &githubtest.Kept{})
			if _, err := c.Connect(t.Context()); err != nil {
				t.Fatal(err)
			}
			gh.Answer(reason)
			if s := status(t, c, func(s github.Status) bool { return s.Code == nil }); s.Login != "" {
				t.Errorf("connected as %q", s.Login)
			}
		})
	}
}

func TestAnAppThatCannotConnect(t *testing.T) {
	gh := githubtest.New(t)
	c := github.NewConnection(func() github.App { return github.App{URL: gh.URL} }, &githubtest.Kept{})
	if s, err := c.Status(t.Context()); err != nil || s.Available {
		t.Errorf("without an app: %+v, %v", s, err)
	}
	if _, err := c.Connect(t.Context()); !errors.Is(err, github.ErrNoApp) {
		t.Errorf("without an app: %v", err)
	}
	c = github.NewConnection(func() github.App { return github.App{URL: gh.URL, ClientID: "wrong"} }, &githubtest.Kept{})
	if _, err := c.Connect(t.Context()); !errors.Is(err, github.ErrAppRefused) {
		t.Errorf("with an app that GitHub does not know: %v", err)
	}
	gh.Refuse("/login/device/code", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":"device_flow_disabled"}`))
	})
	if _, err := open(gh, &githubtest.Kept{}).Connect(t.Context()); !errors.Is(err, github.ErrAppRefused) {
		t.Errorf("with an app that allows no codes: %v", err)
	}
}

// answer is what the tests read from the stand-in to see that a token works.
const answer = "GET /api/v3/repos/octo/tally/branches/main"

func withBranch(gh *githubtest.Server) {
	gh.Handle(answer, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
}

func read(t *testing.T, c *github.Connection) error {
	t.Helper()
	found, err := c.HasBranch(t.Context(), github.Repo{Owner: "octo", Name: "tally"}, "main")
	if err == nil && !found {
		t.Error("the branch was not found")
	}
	return err
}

func TestManyRequestsRenewATokenOnce(t *testing.T) {
	gh := githubtest.New(t)
	withBranch(gh)
	keep := gh.Connected("octo")
	c := open(gh, keep)
	before := gh.Requests("POST /login/oauth/access_token")
	gh.Expire()
	var all sync.WaitGroup
	for range 10 {
		all.Go(func() {
			if err := read(t, c); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if n := gh.Requests("POST /login/oauth/access_token") - before; n != 1 {
		t.Errorf("renewed %d times", n)
	}
	// A restart right after the renewal has the new pair.
	gh.Expire()
	if err := read(t, open(gh, keep)); err != nil {
		t.Errorf("after a restart: %v", err)
	}
}

func TestTwoProgramsShareAConnection(t *testing.T) {
	gh := githubtest.New(t)
	withBranch(gh)
	keep := gh.Connected("octo")
	one, two := open(gh, keep), open(gh, keep)
	if err := read(t, two); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		gh.Expire()
		if err := errors.Join(read(t, one), read(t, two)); err != nil {
			t.Fatal(err)
		}
	}
	if n := gh.Requests("POST /login/oauth/access_token"); n != 3 {
		t.Errorf("GitHub was asked for tokens %d times after they ended 3 times", n)
	}
}

func TestAConnectionThatGitHubEnded(t *testing.T) {
	gh := githubtest.New(t)
	withBranch(gh)
	c := open(gh, gh.Connected("octo"))
	gh.Revoke()
	if err := read(t, c); !errors.Is(err, github.ErrUnauthorized) {
		t.Fatalf("err = %v", err)
	}
	s, err := c.Status(t.Context())
	if err != nil || s.Login != "octo" || !s.Ended {
		t.Errorf("state = %+v, %v", s, err)
	}
	asked := gh.Requests("POST /login/oauth/access_token")
	if err := read(t, c); !errors.Is(err, github.ErrUnauthorized) {
		t.Errorf("err = %v", err)
	}
	if gh.Requests("POST /login/oauth/access_token") != asked {
		t.Error("GitHub was asked again for a connection that it ended")
	}
}

func TestARenewedTokenThatCannotBeKept(t *testing.T) {
	gh := githubtest.New(t)
	withBranch(gh)
	keep := gh.Connected("octo")
	c := open(gh, keep)
	keep.Fail(errors.New("disk full"))
	for range 3 {
		gh.Expire()
		if err := read(t, c); err != nil {
			t.Fatalf("the program cannot go on: %v", err)
		}
	}
}

func TestDisconnect(t *testing.T) {
	gh := githubtest.New(t)
	keep := gh.Connected("octo")
	c := open(gh, keep)
	if err := c.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if value, err := keep.Load(); err != nil || value != "" {
		t.Error("the tokens are still kept")
	}
	if err := read(t, c); !errors.Is(err, github.ErrNotConnected) {
		t.Errorf("err = %v", err)
	}
	if s, err := c.Status(t.Context()); err != nil || s.Login != "" || s.Ended {
		t.Errorf("state = %+v, %v", s, err)
	}
}

func TestAConnectionIsForItsAppOnly(t *testing.T) {
	gh, other := githubtest.New(t), githubtest.New(t)
	c := open(other, gh.Connected("octo"))
	if s, err := c.Status(t.Context()); err != nil || s.Login != "" {
		t.Errorf("state = %+v, %v", s, err)
	}
	if err := read(t, c); !errors.Is(err, github.ErrNotConnected) {
		t.Errorf("err = %v", err)
	}
	if n := other.Requests(answer); n != 0 {
		t.Error("the token of one GitHub was sent to another")
	}
}
