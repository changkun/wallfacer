// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/programlogin"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failNoSignIn = failure.New(failure.NotFound, "sign_in_unknown",
		"Signing in to this account is not supported.")
	failNoProgram = failure.New(failure.Conflict, "sign_in_not_installed",
		"The command line tool of this account is not installed. Install it and try again.")
	failSignInNotStarted = failure.New(failure.Fault, "sign_in_not_started",
		"The sign-in could not be started. See the server log.")
)

// accountSignIn is with what the agents of an account get in to it, and how far a sign-in is
// that was begun here.
//
//ts:export AccountSignIn
type accountSignIn struct {
	State programlogin.State `json:"state"`
	Why   string             `json:"why,omitempty"` // a sentence, for one that failed
	// By and SignedIn are absent while the person signs in.
	By       harness.AccessBy `json:"by,omitempty"`
	SignedIn bool             `json:"signed_in,omitzero"` // also when something else counts before that
	Email    string           `json:"email,omitempty"`    // of who is signed in, when the program tells it
	Plan     string           `json:"plan,omitempty"`     // their subscription, as the program calls it
	Command  string           `json:"command"`            // does the same in a terminal
}

// signInOf reads which program a request is about. It answers the request when it returns
// false.
func signInOf(w http.ResponseWriter, r *http.Request) (harness.ID, harness.Login, bool) {
	id, ok := harness.SignsIn(account.ID(r.PathValue("account")))
	if !ok {
		fail(w, r, failNoSignIn, nil)
		return "", harness.Login{}, false
	}
	login, _ := harness.LoginOf(id)
	return id, login, true
}

// StartSignIn has the program of an account sign the person in, in the browser of this
// computer.
func (h *Handler) StartSignIn(w http.ResponseWriter, r *http.Request) {
	id, login, ok := signInOf(w, r)
	if !ok {
		return
	}
	bin, err := h.Runner.Computer("").Binaries.Find(id)
	if err != nil {
		fail(w, r, failNoProgram, err)
		return
	}
	// The sign-in takes the place of the token of an earlier one, which the program would take
	// before it.
	done := func() error {
		if login.Token == "" {
			return nil
		}
		return envconfig.Set(h.EnvFile(), map[string]string{login.Token: ""})
	}
	if err := h.SignIns().Start(r.Context(), id, bin, login, done); err != nil {
		fail(w, r, failSignInNotStarted, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SignInStatus answers with what the agents of an account get in to it.
func (h *Handler) SignInStatus(w http.ResponseWriter, r *http.Request) {
	id, login, ok := signInOf(w, r)
	if !ok {
		return
	}
	state, failed := h.SignIns().At(id)
	program, _ := harness.Lookup(id)
	is := accountSignIn{State: state, Command: program.Program().Command + " " + strings.Join(login.Start, " ")}
	switch {
	case errors.Is(failed, programlogin.ErrTooLate):
		is.Why = "The sign-in timed out after 10 minutes."
	case failed != nil:
		is.Why = "The sign-in was not completed."
	}
	if state != programlogin.Waiting {
		settings, err := envconfig.ReadRaw(h.EnvFile())
		if err != nil {
			fail(w, r, failSettingsNotRead, err)
			return
		}
		var own harness.Own
		if bin, err := h.Runner.Computer("").Binaries.Find(id); err == nil { // without it nobody is signed in
			own = programlogin.Own(r.Context(), bin, login)
		}
		is.By, is.SignedIn = login.By(os.Environ(), settings, own), own.Has == harness.OwnSignIn
		is.Email, is.Plan = own.Email, own.Plan
	}
	reply.JSON(w, http.StatusOK, is)
}

// CancelSignIn ends a sign-in that is under way.
func (h *Handler) CancelSignIn(w http.ResponseWriter, r *http.Request) {
	if id, _, ok := signInOf(w, r); ok {
		h.SignIns().Cancel(id)
		w.WriteHeader(http.StatusNoContent)
	}
}
