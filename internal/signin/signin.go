// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package signin signs a person in through a service that knows them.
//
// A service answers one question, who somebody is there. It is asked for
// nothing else, and its tokens do not leave this package: what a person may do
// here, and for how long they stay signed in, is decided by the caller.
//
// A sign-in has two halves. [Provider.Address] is where the browser is sent,
// and [Provider.Finish] reads what the browser brings back. The [Attempt]
// connects them. The caller keeps it in the browser that began, and gives it to
// Finish once. An answer that belongs to another browser, or to a sign-in that
// is over, finds no attempt and is refused.
package signin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/otel"
)

// An Identity is what a service says about a person. Issuer and Subject name
// them for good. The rest is for reading and can change, and it proves nothing:
// a service may take any address of mail from a person without a check.
type Identity struct {
	Issuer  string // the address of the service
	Subject string // the person there
	Name    string
	Email   string
	Picture string // address of a portrait
}

// An Attempt is what a sign-in has to remember while the browser is away.
type Attempt struct {
	State    string // comes back with the answer, so that it belongs to this attempt
	Nonce    string // comes back in a signed ID token, for the same reason
	Verifier string // proves to the service that the one who began is asking (PKCE)
}

// NewAttempt returns an attempt that nobody can guess.
func NewAttempt() Attempt {
	return Attempt{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier()}
}

// A Provider signs people in through one service.
type Provider interface {
	// Address returns the page of the service that the browser is sent to.
	Address(ctx context.Context, a Attempt) (string, error)
	// Finish reads the parameters that the browser brings back, and asks the
	// service who the person is.
	Finish(ctx context.Context, a Attempt, answer url.Values) (Identity, error)
}

// A Client is this server as a service knows it, after somebody registered it
// there.
type Client struct {
	ID       string
	Secret   string // empty for one that has none and proves itself by PKCE alone
	Callback string // the address that the service sends the browser back to
}

// newClient returns what a service is asked with. A person looks at an empty
// page meanwhile, so it does not wait for long.
func newClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, Transport: otel.Transport(nil)}
}

// A Service is a provider with the names it goes by.
type Service struct {
	ID   string // in addresses
	Name string // on the button
	Provider
}

var (
	// ErrDeclined says that the person, or the service, called the sign-in off.
	ErrDeclined = errors.New("the sign-in was declined")
	// ErrForeign says that an answer does not belong to the attempt.
	ErrForeign = errors.New("the answer belongs to another sign-in")
)

// codeIn returns the authorization code of an answer to the attempt.
func codeIn(a Attempt, answer url.Values) (string, error) {
	state := answer.Get("state")
	if a.State == "" || subtle.ConstantTimeCompare([]byte(state), []byte(a.State)) != 1 {
		return "", ErrForeign
	}
	if code := answer.Get("error"); code != "" {
		if code == "access_denied" {
			return "", ErrDeclined
		}
		return "", fmt.Errorf("the service answered %s: %s", code, answer.Get("error_description"))
	}
	code := answer.Get("code")
	if code == "" {
		return "", errors.New("the service answered without a code")
	}
	return code, nil
}
