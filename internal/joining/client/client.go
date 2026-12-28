// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package client is the side of the computer when it joins a server: it asks,
// waits until the person has confirmed, and keeps what the server gives it.
package client

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/otel"
	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// A Server is one that a computer can join, by its address as
// [joining.ServerAddress] returns it.
type Server string

var (
	// ErrNoSignIn says that nobody can sign in at a server, so nobody can confirm
	// a computer there either.
	ErrNoSignIn = errors.New("nobody can sign in there: the server has no sign-in service")
	// ErrGone says that a computer is not, or no longer, connected to a server.
	ErrGone = errors.New("this computer is no longer connected to the server")
	// ErrLate says that nobody confirmed a code while it worked.
	ErrLate = errors.New("nobody confirmed the code in time")
)

// codes are the failures of a server that this package gives a meaning.
var codes = map[string]error{
	"unknown_endpoint":   ErrNoSignIn,
	"edge_token_invalid": ErrGone,
	"join_over":          ErrLate,
}

// A Refusal is any other failure of a server, in its own words for a person.
type Refusal struct {
	Status  int
	Code    string // what a program tells failures apart by
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Away says that a server was not reached, or that something else answers in its place.
type Away struct{ Err error }

func (a *Away) Error() string { return a.Err.Error() }

func (a *Away) Unwrap() error { return a.Err }

// passing reports whether a failure can be over in a moment: the server was not
// reached, or had a fault.
func passing(err error) bool {
	if r, ok := errors.AsType[*Refusal](err); ok {
		return r.Status >= http.StatusInternalServerError
	}
	return !errors.Is(err, ErrNoSignIn) && !errors.Is(err, ErrGone) && !errors.Is(err, ErrLate)
}

// ComputerName is what this computer calls itself, for Ask.
func ComputerName() string {
	name, err := os.Hostname()
	if err != nil {
		name = ""
	}
	return cmp.Or(name, "computer")
}

// Ask asks to join under a name.
func (s Server) Ask(ctx context.Context, name string) (offer joining.Offer, err error) {
	if err := s.Send(ctx, http.MethodPost, "/api/edge/join", "", joining.Request{Name: name}, &offer); err != nil {
		return joining.Offer{}, err
	}
	if !page.MatchString(offer.Address) {
		return joining.Offer{}, fmt.Errorf("%s names %q as the page to confirm the code on, which is none of a server", s, offer.Address)
	}
	return offer, nil
}

// page is the form of the address on which a code is confirmed. A browser is
// started with it, on Windows through a shell, so it holds nothing that another
// program could take for a command.
var page = regexp.MustCompile(`^https?://[A-Za-z0-9.:\[\]-]+/connect\?code=[A-Z0-9-]+$`)

// askAgainAfter is how long a computer waits before it asks once more whether
// its code was confirmed.
const askAgainAfter = time.Second

// Await returns the token of this computer once somebody has confirmed the code
// of offer. A server that is away for a moment is asked again.
func (s Server) Await(ctx context.Context, offer joining.Offer) (grant joining.Grant, err error) {
	within, cancel := context.WithTimeout(ctx, time.Duration(offer.Seconds)*time.Second)
	defer cancel()
	err = wait.Until(within, askAgainAfter, func(ctx context.Context) (bool, error) {
		grant = joining.Grant{}
		err := s.Send(ctx, http.MethodPost, "/api/edge/token", "", joining.Claim{Secret: offer.Secret}, &grant)
		if err != nil && passing(err) {
			return false, nil
		}
		return grant.Token != "", err
	})
	if err != nil && ctx.Err() == nil && within.Err() != nil {
		err = ErrLate
	}
	return grant, err
}

// Account returns whom the computer with a token acts for.
func (s Server) Account(ctx context.Context, token string) (account joining.Account, err error) {
	err = s.Send(ctx, http.MethodGet, "/api/edge", token, nil, &account)
	return account, err
}

// Shipping returns how the organization ships that the computer with a token has joined,
// and false when nobody proposes it anything.
func (s Server) Shipping(ctx context.Context, token string) (shipchoice.Shipping, bool, error) {
	var answer shipchoice.OfOrganization
	err := s.Send(ctx, http.MethodGet, "/api/edge/shipping", token, nil, &answer)
	if errors.Is(err, ErrNoSignIn) {
		err = nil // a server from before there was such a proposal
	}
	if err != nil || answer.Shipping == nil {
		return shipchoice.Shipping{}, false, err
	}
	// Whoever wrote to the server need not have asked it, so it is looked at here again.
	proposal, err := answer.Shipping.Proposal()
	return proposal, err == nil, err
}

// Rules says which rules the computer with a token has, and returns those that hold now. It
// is false when the server is one from before there were any.
func (s Server) Rules(ctx context.Context, token string, says rules.Report) (given rules.Given, ok bool, err error) {
	err = s.Send(ctx, http.MethodPut, "/api/edge/rules", token, says, &given)
	if errors.Is(err, ErrNoSignIn) {
		return rules.Given{}, false, nil
	}
	return given, err == nil, err
}

// Leave takes the computer with a token away from the server. It is no error
// when it is gone already.
func (s Server) Leave(ctx context.Context, token string) error {
	if err := s.Send(ctx, http.MethodDelete, "/api/edge", token, nil, nil); !errors.Is(err, ErrGone) {
		return err
	}
	return nil
}

// A way to a server follows no redirect, which would take a token or a secret to an address
// that nobody named.
func way(within time.Duration) *http.Client {
	return &http.Client{
		Timeout:       within,
		Transport:     otel.Transport(nil),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var (
	forRequests = way(15 * time.Second)
	// forFiles has the time that the largest file needs over a slow line.
	forFiles = way(5 * time.Minute)
)

// largestAnswer is more than any answer of a server needs, which is a file, or all tasks of a
// large board.
const largestAnswer = 32 << 20

// Send makes a request with a body, if there is one, and reads the answer into one that
// is not nil. What the server refuses is a [Refusal], or one of the errors of this package.
func (s Server) Send(ctx context.Context, method, path, token string, body, into any) error {
	var text []byte
	if body != nil {
		var err error
		if text, err = json.Marshal(body, jsonopt.Write); err != nil {
			return err
		}
	}
	answer, err := s.ask(ctx, forRequests, method, path, token, text)
	if err != nil {
		return err
	}
	return s.read(answer, into)
}

// SendFile is Send with a body that is a file.
func (s Server) SendFile(ctx context.Context, path, token string, content []byte, into any) error {
	answer, err := s.ask(ctx, forFiles, http.MethodPost, path, token, content)
	if err != nil {
		return err
	}
	return s.read(answer, into)
}

// FetchFile returns a file that a server has, with the name that it says.
func (s Server) FetchFile(ctx context.Context, path, token string) (name string, content []byte, err error) {
	answer, err := s.ask(ctx, forFiles, http.MethodGet, path, token, nil)
	if err != nil {
		return "", nil, err
	}
	if err := s.read(answer, nil); err != nil {
		return "", nil, err
	}
	_, about, err := mime.ParseMediaType(answer.header.Get("Content-Disposition"))
	if err != nil {
		return "", nil, s.stranger(answer)
	}
	return about["filename"], answer.text, nil
}

// Pass makes a request for a program that reads the answer itself, such as a page of the
// console, and returns the answer as it is.
func (s Server) Pass(ctx context.Context, method, path, token string, body []byte) (status int, text []byte, err error) {
	answer, err := s.ask(ctx, forRequests, method, path, token, body)
	if err != nil {
		return 0, nil, err
	}
	switch {
	case answer.status == http.StatusUnauthorized: // which says nothing about the person who asks here
		return 0, nil, s.read(answer, nil)
	case len(answer.text) > 0 && !strings.HasPrefix(answer.header.Get("Content-Type"), "application/json"):
		return 0, nil, s.stranger(answer)
	}
	return answer.status, answer.text, nil
}

// A reply is what a server has answered, read to its end.
type reply struct {
	status int
	header http.Header
	text   []byte
}

func (s Server) ask(ctx context.Context, over *http.Client, method, path, token string, body []byte) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, method, string(s)+path, bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := over.Do(req)
	if err != nil {
		return reply{}, &Away{fmt.Errorf("%s does not answer: %w", s, err)}
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, largestAnswer))
	if err != nil {
		return reply{}, &Away{fmt.Errorf("%s does not answer: %w", s, err)}
	}
	return reply{resp.StatusCode, resp.Header, text}, nil
}

func (s Server) read(answer reply, into any) error {
	switch {
	case answer.status >= http.StatusBadRequest:
		var failed httpjson.ErrorEnvelope
		if err := json.Unmarshal(answer.text, &failed, jsonopt.Read); err != nil || failed.Error.Message == "" {
			return s.stranger(answer)
		}
		if known, ok := codes[failed.Error.Code]; ok {
			return known
		}
		return &Refusal{Status: answer.status, Code: failed.Error.Code, Message: failed.Error.Message}
	case answer.status >= http.StatusMultipleChoices:
		return fmt.Errorf("%s leads to %s; use the address that it leads to", s, answer.header.Get("Location"))
	case into == nil:
		return nil
	}
	if err := json.Unmarshal(answer.text, into, jsonopt.Read); err != nil {
		return s.stranger(answer)
	}
	return nil
}

// stranger is the error for an answer that Wallfacer does not give. Whatever
// stands in front of a server answers in its own form while the server is away.
func (s Server) stranger(answer reply) error {
	return &Away{fmt.Errorf("%s does not answer as a server of Wallfacer does (%d %s)", s, answer.status, http.StatusText(answer.status))}
}
