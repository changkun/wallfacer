// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/programlogin"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// signsIn is a handler for a computer whose claude is a script, and the settings of it. The
// script gets a folder of its own as $DIR.
func signsIn(t *testing.T, settings, script string) (h *Handler, envFile, dir string) {
	t.Helper()
	dir = t.TempDir()
	bin, envFile := filepath.Join(dir, "claude"), filepath.Join(dir, ".env")
	for path, text := range map[string]string{bin: "#!/bin/sh\nDIR='" + dir + "'\n" + script, envFile: settings} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.WaitCompaction)
	ws := t.TempDir()
	r := runner.NewRunner(s, runner.RunnerConfig{
		WorktreesDir: t.TempDir(), EnvFile: envFile, Workspaces: []string{ws}, Binaries: harness.Binaries{harness.Claude: bin},
	})
	t.Cleanup(r.Shutdown)
	h = newHandler(t, s, r, t.TempDir(), []string{ws}, nil).Handler
	t.Cleanup(h.signIns.Close)
	return h, envFile, dir
}

func askSignIn(serve http.HandlerFunc, account string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/auth/"+account, nil)
	r.SetPathValue("account", account)
	w := httptest.NewRecorder()
	serve(w, r)
	return w
}

func statusOf(t *testing.T, h *Handler, account string) (is accountSignIn) {
	t.Helper()
	w := askSignIn(h.SignInStatus, account)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
	if err := json.UnmarshalRead(w.Body, &is, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	return is
}

// claude answers as the program does, whose sign-in is a file. It waits until the test lets
// the person sign in, or refuses.
const claude = `case "$*" in
"auth status") [ -e "$DIR/in" ] && echo '{"loggedIn":true,"authMethod":"claude.ai","email":"mara@example.com","subscriptionType":"max"}' || echo '{"loggedIn":false}' ;;
"auth login") until [ -e "$DIR/agreed" ]; do [ -e "$DIR/refused" ] && exit 1; sleep 0.01; done; touch "$DIR/in" ;;
esac
`

func TestTheSignInOfAnAccount(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "of the shell")
	h, envFile, dir := signsIn(t, "CLAUDE_CODE_OAUTH_TOKEN=ended\n", claude)
	const command = "claude auth login"
	if is, want := statusOf(t, h, "claude"), (accountSignIn{State: programlogin.None, By: harness.AccessToken, Command: command}); is != want {
		t.Errorf("with a token in the settings = %+v, want %+v", is, want)
	}
	if w := askSignIn(h.StartSignIn, "claude"); w.Code != http.StatusNoContent {
		t.Fatalf("start = %d %s", w.Code, w.Body)
	}
	if is, want := statusOf(t, h, "claude"), (accountSignIn{State: programlogin.Waiting, Command: command}); is != want {
		t.Errorf("while the person signs in = %+v, want %+v", is, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "agreed"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, func() bool { return statusOf(t, h, "claude").State == programlogin.None }, "the end of the sign-in")
	// The program would take the token of before in the place of its sign-in.
	want := accountSignIn{State: programlogin.None, By: harness.AccessSignIn, SignedIn: true, Email: "mara@example.com", Plan: "max", Command: command}
	if is := statusOf(t, h, "claude"); is != want {
		t.Errorf("after the sign-in = %+v, want %+v", is, want)
	}
	if settings, err := envconfig.Parse(envFile); err != nil || settings.OAuthToken != "" {
		t.Errorf("the token of before is %q, %v", settings.OAuthToken, err)
	}
	key := "mine"
	if err := envconfig.Update(envFile, envconfig.Updates{APIKey: &key}); err != nil {
		t.Fatal(err)
	}
	if is := statusOf(t, h, "claude"); is.By != harness.AccessKey || !is.SignedIn {
		t.Errorf("with a key in the settings = %+v", is)
	}
}

func TestASignInThatEndsWithoutOne(t *testing.T) {
	h, _, dir := signsIn(t, "", claude)
	begin := func() {
		if w := askSignIn(h.StartSignIn, "claude"); w.Code != http.StatusNoContent {
			t.Fatalf("start = %d %s", w.Code, w.Body)
		}
	}
	begin()
	if w := askSignIn(h.CancelSignIn, "claude"); w.Code != http.StatusNoContent {
		t.Fatalf("cancel = %d %s", w.Code, w.Body)
	}
	if is := statusOf(t, h, "claude"); is.State != programlogin.None || is.By != harness.AccessNone || is.SignedIn {
		t.Errorf("after it was cancelled = %+v", is)
	}
	if err := os.WriteFile(filepath.Join(dir, "refused"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	begin()
	testwait.Until(t, func() bool { return statusOf(t, h, "claude").State != programlogin.Waiting }, "the end of the sign-in")
	if is := statusOf(t, h, "claude"); is.State != programlogin.Failed || is.Why != "The sign-in was not completed." {
		t.Errorf("after it was refused = %+v", is)
	}
}

func TestASignInThatCannotBegin(t *testing.T) {
	h, _, dir := signsIn(t, "", claude)
	for _, serve := range []http.HandlerFunc{h.StartSignIn, h.SignInStatus, h.CancelSignIn} {
		wantResponse(t, askSignIn(serve, "cursor"), http.StatusNotFound, "sign_in_unknown")
	}
	wantResponse(t, askSignIn(h.StartSignIn, "openai"), http.StatusConflict, "sign_in_not_installed")
	if is := statusOf(t, h, "openai"); is.By != harness.AccessNone || is.Command != "codex login" {
		t.Errorf("without the program = %+v", is)
	}
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("no program"), 0o700); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, askSignIn(h.StartSignIn, "claude"), http.StatusInternalServerError, "sign_in_not_started")
}
