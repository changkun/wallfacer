// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// What failed with the sign-in of before may work with the new one.
func TestAccount_ForgetsTheTestAfterASignIn(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	must(t, os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$*\" = 'auth login' ] || exit 0\nuntil [ -e '"+dir+"/agreed' ]; do sleep 0.01; done\n"), 0o700))
	a.r.On = harness.Computer{Binaries: harness.Binaries{harness.Claude: bin}}
	a.accountsAnswer("Invalid API key", nil)
	a.testAccount(t, `{"account":"claude"}`)
	begin := func() {
		wantReply(t, a.do(http.MethodPost, "/api/auth/claude/start", ""), http.StatusNoContent, "")
	}
	begin()
	wantReply(t, a.do(http.MethodPost, "/api/auth/claude/cancel", ""), http.StatusNoContent, "")
	a.wantCheck(t, "claude", "Invalid API key", "after a sign-in that was cancelled")
	begin()
	must(t, os.WriteFile(filepath.Join(dir, "agreed"), nil, 0o600))
	testwait.Until(t, func() bool {
		return !strings.Contains(a.do(http.MethodGet, "/api/auth/claude/status", "").Body.String(), "waiting")
	}, "the end of the sign-in")
	a.wantCheck(t, "claude", "", "after a sign-in")
}
