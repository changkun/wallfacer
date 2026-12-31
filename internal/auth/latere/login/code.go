// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package login

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"golang.org/x/oauth2"
)

var (
	// ErrNoCodes is that the service lets nobody sign in to this program with a code. A browser
	// on this computer can, see [Keeper.Begin].
	ErrNoCodes = errors.New("the sign-in service gives no codes to this program")
	// ErrDenied is that the person has said no on the page of the service.
	ErrDenied = errors.New("the sign-in was denied")
	// ErrExpired is that nobody has entered the code in time.
	ErrExpired = errors.New("the code has expired")
)

// codeLasts is how long a code can be entered when the service does not say it.
const codeLasts = 15 * time.Minute

// A Code is what a person confirms on a page of the service, on any device.
type Code struct {
	Text string // what is on the page as well, or is entered there
	Page string
	// Filled is the page with the code in it already.
	Filled  string
	Expires time.Time

	asked *oauth2.DeviceAuthResponse
}

// signInFor asks for a sign-in for an organization, or for the person alone when it is empty.
// Without the parameter the service would take the one of the last time.
func signInFor(organization string) url.Values { return url.Values{"org_id": {organization}} }

// Code asks the service for a code. The sign-in is for an organization, or, when that is empty,
// for the person alone. That is the usual one: the person is in all of their organizations with
// it, and for which of them something is says the workspace.
func (k *Keeper) Code(ctx context.Context, organization string) (*Code, error) {
	asked, err := k.client.DeviceAuth(ctx, signInFor(organization))
	if answer, ok := errors.AsType[*oauth2.RetrieveError](err); ok && (answer.ErrorCode == "unauthorized_client" || answer.ErrorCode == "invalid_client") {
		return nil, fmt.Errorf("%w: %w", ErrNoCodes, err)
	}
	if err != nil {
		return nil, fmt.Errorf("ask the sign-in service for a code: %w", err)
	}
	code := &Code{Text: asked.UserCode, Page: asked.VerificationURI, Filled: cmp.Or(asked.VerificationURIComplete, asked.VerificationURI), Expires: asked.Expiry, asked: asked}
	if code.Expires.IsZero() {
		code.Expires = time.Now().Add(codeLasts)
	}
	return code, nil
}

// Confirmed waits until the person has confirmed a code, and signs this computer in.
func (k *Keeper) Confirmed(ctx context.Context, code *Code) error {
	token, err := k.client.DeviceAccessToken(ctx, code.asked)
	if answer, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
		switch answer.ErrorCode {
		case "expired_token":
			return fmt.Errorf("%w: %w", ErrExpired, err)
		case "access_denied":
			return fmt.Errorf("%w: %w", ErrDenied, err)
		}
	}
	if err != nil {
		return fmt.Errorf("wait for the sign-in: %w", err)
	}
	return k.save(ctx, token)
}
