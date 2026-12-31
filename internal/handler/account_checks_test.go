// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
)

// check is what the server remembers of the last test of an account.
type check struct {
	Works  bool
	Answer string
	At     time.Time
}

// accountsAnswer has every test of an account end like this from now on.
func (a *api) accountsAnswer(answer string, err error) {
	a.r.CheckAccountFn = func(context.Context, account.ID, envconfig.Settings, string) (runner.AccountCheck, error) {
		verdict := map[bool]hooks.Outcome{true: hooks.Passed, false: hooks.Failed}[answer == "PASS"]
		return runner.AccountCheck{Answer: answer, Verdict: verdict}, err
	}
}

func (a *api) testAccount(t *testing.T, body string) {
	t.Helper()
	wantReply(t, a.do(http.MethodPost, "/api/env/test", body), http.StatusOK, `"at":"`)
}

// wantCheck compares the last test of an account with one that has an answer, or with none for "".
func (a *api) wantCheck(t *testing.T, of, answer, when string) {
	t.Helper()
	all, _ := a.accounts(t)
	got := all[of].Checked
	switch {
	case answer == "" && got != nil:
		t.Errorf("%s: %s has the test %+v, want none", when, of, *got)
	case answer != "" && (got == nil || got.Answer != answer || got.Works != (answer == "PASS") || time.Since(got.At) > time.Minute):
		t.Errorf("%s: %s has the test %+v, want one of now with %q", when, of, got, answer)
	}
}

// The console says of an account what the last test has found, for as long as the agents get in
// with the same.
func TestAccount_RemembersTheLastTest(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.wantCheck(t, "claude", "", "before a test")
	a.accountsAnswer("PASS", nil)
	a.testAccount(t, `{"account":"claude"}`)
	a.testAccount(t, `{"account":"grok"}`)
	a.wantCheck(t, "claude", "PASS", "after a test")
	a.wantCheck(t, "openai", "", "after a test of others")

	a.accountsAnswer("Invalid API key", nil)
	a.testAccount(t, `{"account":"claude","api_key":"typed"}`)
	a.wantCheck(t, "claude", "PASS", "after a test of a key that is not saved")
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"openai_api_key":"new","max_agents":3}`), http.StatusNoContent, "")
	a.wantCheck(t, "claude", "PASS", "after a change of another account")
	for _, change := range []string{`{"oauth_token":"new"}`, `{"api_key":"new"}`, `{"remove":["api_key"]}`} {
		a.testAccount(t, `{"account":"claude"}`)
		a.wantCheck(t, "claude", "Invalid API key", "after a test that failed")
		wantReply(t, a.do(http.MethodPut, "/api/env", change), http.StatusNoContent, "")
		a.wantCheck(t, "claude", "", "after "+change)
	}
	a.testAccount(t, `{"account":"grok"}`)
	must(t, os.WriteFile(a.env, []byte("XAI_API_KEY=by hand\n"), 0o600))
	a.wantCheck(t, "grok", "", "after a change of the file")
}

// A test that does not tell about what the agents get in with now is not remembered.
func TestAccount_ForgetsATestThatTellsNothing(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.accountsAnswer("", &harness.NotInstalledError{Program: harness.Program{Command: "claude"}})
	a.testAccount(t, `{"account":"claude"}`)
	a.wantCheck(t, "claude", "", "without the program")

	a.r.CheckAccountFn = func(context.Context, account.ID, envconfig.Settings, string) (runner.AccountCheck, error) {
		must(t, os.WriteFile(a.env, []byte("ANTHROPIC_API_KEY=another\n"), 0o600))
		return runner.AccountCheck{Answer: "PASS", Verdict: hooks.Passed}, nil
	}
	a.testAccount(t, `{"account":"claude"}`)
	a.wantCheck(t, "claude", "", "after a change during the test")

	ctx, leave := context.WithCancel(t.Context())
	a.r.CheckAccountFn = func(ctx context.Context, _ account.ID, _ envconfig.Settings, _ string) (runner.AccountCheck, error) {
		leave()
		<-ctx.Done()
		return runner.AccountCheck{}, errors.New("the agent was stopped")
	}
	a.doUntil(ctx, http.MethodPost, "/api/env/test", `{"account":"claude"}`)
	a.wantCheck(t, "claude", "", "after the person has left")
}
