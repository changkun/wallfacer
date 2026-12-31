// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
)

// codeSignIn is a sign-in with a code from the console (RFC 8628):
//
//	POST /api/auth/device/start  -> { user_code, verification_uri, ... }
//	GET  /api/auth/device/poll   -> { status: pending | done | denied, ... }
//	POST /api/auth/device/cancel -> {}
//
// There is one at a time. Whoever starts another one ends the first.
type codeSignIn struct {
	mu  sync.Mutex
	now *askedCode // nil while none is under way
}

// askedCode is a code that waits to be confirmed. err is there once done is closed.
type askedCode struct {
	give func() // gives up waiting
	done chan struct{}
	err  error
}

// replace makes next the sign-in that is under way, and ends the one before.
func (s *codeSignIn) replace(next *askedCode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now != nil {
		s.now.give()
	}
	s.now = next
}

var (
	failSignInCodeUnavailable = failure.New(http.StatusConflict, "sign_in_code_unavailable",
		"The sign-in service does not support signing in with a code here.")
	failSignInCodeNotGiven = failure.New(http.StatusBadGateway, "sign_in_code_not_given",
		"The sign-in service did not return a code. Check the network and try again.")
	failSignInAtComputer = failure.New(http.StatusConflict, "sign_in_at_computer",
		"Sign in on the computer that runs Wallfacer.")
	failSignInElsewhere = failure.New(http.StatusConflict, "sign_in_elsewhere",
		"This computer is signed in at another sign-in service. Sign out there first.")
)

// startResponse has the code and the page to enter it on.
//
//ts:export DeviceSignIn
type startResponse struct {
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	UserCode                string `json:"user_code"`
	ExpiresIn               int    `json:"expires_in"` // seconds
}

// AuthDeviceStart begins a sign-in with a code. When the service gives none to this program, it
// answers with the code of [failSignInCodeUnavailable], and the console goes to /login. That way
// is open to the computer itself only.
//
//nolint:contextcheck // a code is confirmed on another page, long after this request
func (a *accountRoutes) AuthDeviceStart(w http.ResponseWriter, r *http.Request) {
	if a.keeper == nil {
		failNoSignIn.Answer(w, r, nil)
		return
	}
	a.code.replace(nil)
	code, err := a.keeper.Code(r.Context(), "")
	switch {
	case errors.Is(err, login.ErrNoCodes) && !fromThisComputer(r):
		failSignInAtComputer.Answer(w, r, err)
		return
	case errors.Is(err, login.ErrNoCodes):
		failSignInCodeUnavailable.Answer(w, r, err)
		return
	case err != nil:
		failSignInCodeNotGiven.Answer(w, r, err)
		return
	}
	ctx, give := context.WithDeadline(a.ctx, code.Expires)
	asked := &askedCode{give: give, done: make(chan struct{})}
	a.code.replace(asked)
	go func() {
		defer give()
		defer close(asked.done)
		asked.err = a.keeper.Confirmed(ctx, code)
	}()
	reply.JSON(w, http.StatusOK, startResponse{
		VerificationURI: code.Page, VerificationURIComplete: code.Filled, UserCode: code.Text,
		ExpiresIn: max(int(time.Until(code.Expires).Seconds()), 0),
	})
}

// pollResponse says how far a sign-in with a code is. Error is a sentence for
// the person who signs in.
//
//ts:export DeviceSignInProgress
type pollResponse struct {
	Status deviceStatus `json:"status"`
	Error  string       `json:"error,omitempty"`
}

type deviceStatus string

const (
	deviceIdle    deviceStatus = "idle" // no sign-in is under way
	devicePending deviceStatus = "pending"
	deviceDone    deviceStatus = "done"
	deviceDenied  deviceStatus = "denied"
	deviceExpired deviceStatus = "expired"
	deviceFailed  deviceStatus = "failed"
)

// AuthDevicePoll says how far the sign-in with a code is.
func (a *accountRoutes) AuthDevicePoll(w http.ResponseWriter, _ *http.Request) {
	a.code.mu.Lock()
	defer a.code.mu.Unlock()
	if a.code.now == nil {
		reply.JSON(w, http.StatusOK, pollResponse{Status: deviceIdle})
		return
	}
	select {
	case <-a.code.now.done:
		err := a.code.now.err
		a.code.now = nil
		reply.JSON(w, http.StatusOK, ended(err))
	default:
		reply.JSON(w, http.StatusOK, pollResponse{Status: devicePending})
	}
}

// ended says how a sign-in with a code has ended.
func ended(err error) pollResponse {
	switch {
	case err == nil:
		return pollResponse{Status: deviceDone}
	case errors.Is(err, login.ErrExpired), errors.Is(err, context.DeadlineExceeded):
		return pollResponse{Status: deviceExpired, Error: "The code expired. Try again."}
	case errors.Is(err, login.ErrDenied):
		return pollResponse{Status: deviceDenied, Error: "Sign-in was denied."}
	}
	logger.Main.Warn("somebody has tried to sign in at Latere, and could not", "error", err)
	if errors.Is(err, login.ErrElsewhere) {
		return pollResponse{Status: deviceFailed, Error: failSignInElsewhere.Message()}
	}
	return pollResponse{Status: deviceFailed, Error: "Sign-in failed. Try again."}
}

// AuthDeviceCancel ends a sign-in with a code that is on its way.
func (a *accountRoutes) AuthDeviceCancel(w http.ResponseWriter, _ *http.Request) {
	a.code.replace(nil)
	w.WriteHeader(http.StatusNoContent)
}
