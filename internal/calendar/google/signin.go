// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package google reads the calendars of a Google account, and writes into those that the
// person owns when they have allowed it.
//
// The person signs in as with any app for a computer: Google sends the browser back to a
// port of this computer, and PKCE makes what it brings worthless for everybody else.
package google

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/oauth"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Service has the addresses of a Google.
type Service struct {
	Authorize string // the page on which a person allows it
	Token     string
	Revoke    string
	API       string // of the calendars, without a slash at the end
}

// Public is the Google that everybody has.
var Public = Service{
	Authorize: "https://accounts.google.com/o/oauth2/v2/auth",
	Token:     "https://oauth2.googleapis.com/token",
	Revoke:    "https://oauth2.googleapis.com/revoke",
	API:       "https://www.googleapis.com/calendar/v3",
}

// App is an app that is registered with Google as one for a computer. Google gives such
// an app a secret that is none, as everybody has it who has the app.
type App struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
}

// scopes are what is asked for in any case. Google lets a person allow only some of it.
var scopes = []string{
	"https://www.googleapis.com/auth/calendar.calendarlist.readonly",
	"https://www.googleapis.com/auth/calendar.events.readonly",
}

// scopeOfChanges is for the calendars that the person owns, and only for those. So it is
// asked for besides the others, without which the calendars of others could not be read.
const scopeOfChanges = "https://www.googleapis.com/auth/calendar.events.owned"

const (
	signInTakes  = 5 * time.Minute
	patience     = 30 * time.Second // for one answer of Google
	maxAnswer    = 32 << 20         // bytes
	callbackPath = "/callback"
)

// client's trace has the address of each request, in which there is no secret.
var client = &http.Client{Transport: otel.Transport(nil), Timeout: patience}

// grant is what is kept of a connection. The app is part of it, because the connection
// belongs to it: the person can enter another one later.
type grant struct {
	App
	RefreshToken string `json:"refresh_token"`
	Changes      bool   `json:"changes,omitzero"` // the person has allowed them
}

func (g grant) encode() (string, error) {
	raw, err := json.Marshal(g, jsonopt.Write)
	if err != nil {
		return "", fmt.Errorf("google: encode the connection: %w", err)
	}
	return string(raw), nil
}

// tokens is an answer of the token endpoint, for a sign-in and for a renewal.
type tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"` // seconds
	Scope        string `json:"scope"`
}

// SignIn waits until the person has allowed app to read their calendars, and returns
// what [New] needs to do so. It calls show with the page of Google on which they do that.
// When they are asked for changes too and allow only to read, that is what they get.
func SignIn(ctx context.Context, service Service, app App, want calendar.Want, show func(address string)) (string, error) {
	if app.ClientID == "" {
		return "", &calendar.Error{Code: calendar.BadApp, Err: errors.New("google: no app is set")}
	}
	ctx, cancel := context.WithTimeout(ctx, signInTakes)
	defer cancel()
	back, err := oauth.NewCallbackServer(ctx, 0, callbackPath)
	if err != nil {
		return "", fmt.Errorf("google: wait for the browser: %w", err)
	}
	defer back.Close()
	verifier, err := oauth.GenerateCodeVerifier()
	if err != nil {
		return "", fmt.Errorf("google: begin the sign-in: %w", err)
	}
	state, err := oauth.GenerateState()
	if err != nil {
		return "", fmt.Errorf("google: begin the sign-in: %w", err)
	}
	redirect := fmt.Sprintf("http://127.0.0.1:%d%s", back.Port(), callbackPath)
	asked := scopes
	if want.Changes {
		asked = append(slices.Clone(scopes), scopeOfChanges)
	}
	question := url.Values{
		"client_id": {app.ClientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {strings.Join(asked, " ")},
		"state": {state}, "code_challenge": {oauth.S256Challenge(verifier)}, "code_challenge_method": {"S256"},
		// Google gives a new connection only when it asks the person again.
		"access_type": {"offline"}, "prompt": {"consent"},
	}
	if want.Of != "" {
		question.Set("login_hint", want.Of) // Google offers this account first.
	}
	show(service.Authorize + "?" + question.Encode())

	result, err := back.Wait()
	switch {
	case err != nil:
		return "", &calendar.Error{Code: calendar.NoAnswer, Err: fmt.Errorf("google: nobody has signed in: %w", err)}
	case result.State != state:
		return "", &calendar.Error{Code: calendar.Denied, Err: errors.New("google: the answer belongs to another sign-in")}
	case result.Error != "" || result.Code == "":
		return "", &calendar.Error{Code: calendar.Denied, Err: fmt.Errorf("google: the sign-in was refused: %.100q", result.Error)}
	}
	got, err := askForTokens(ctx, service, app, url.Values{
		"grant_type": {"authorization_code"}, "code": {result.Code}, "code_verifier": {verifier}, "redirect_uri": {redirect},
	})
	if err != nil {
		return "", err
	}
	allowed := strings.Fields(got.Scope)
	for _, scope := range scopes {
		if !slices.Contains(allowed, scope) {
			return "", &calendar.Error{Code: calendar.Denied, Err: fmt.Errorf("google: %s was not allowed", scope)}
		}
	}
	if got.RefreshToken == "" {
		return "", errors.New("google: the answer to the sign-in has no refresh token")
	}
	return grant{App: app, RefreshToken: got.RefreshToken, Changes: slices.Contains(allowed, scopeOfChanges)}.encode()
}

// askForTokens sends a form to the token endpoint. No value of an answer is in an error,
// except for the code that RFC 6749 defines, because it could be a token.
func askForTokens(ctx context.Context, service Service, app App, form url.Values) (tokens, error) {
	form.Set("client_id", app.ClientID)
	if app.ClientSecret != "" {
		form.Set("client_secret", app.ClientSecret)
	}
	status, body, err := post(ctx, service.Token, form)
	if err != nil {
		return tokens{}, err
	}
	if status != http.StatusOK {
		var failed struct {
			Error string `json:"error"`
		}
		// An answer that is no JSON comes from something before Google, and is told by
		// its status.
		_ = json.Unmarshal(body, &failed, jsonopt.Read)
		return tokens{}, &calendar.Error{Code: tokenProblem(status, failed.Error), Err: fmt.Errorf("google: no token: status %d, %.50q", status, failed.Error)}
	}
	var got tokens
	if err := json.Unmarshal(body, &got, jsonopt.Read); err != nil || got.AccessToken == "" {
		return tokens{}, errors.New("google: the answer with the token cannot be read")
	}
	return got, nil
}

func tokenProblem(status int, code string) calendar.ProblemCode {
	switch {
	case code == "invalid_grant":
		return calendar.Ended
	case code == "invalid_client", code == "unauthorized_client", code == "deleted_client", code == "invalid_request":
		return calendar.BadApp // a missing secret is an invalid request
	case status == http.StatusTooManyRequests:
		return calendar.Limited
	case status >= http.StatusInternalServerError:
		return calendar.Unreachable
	}
	return calendar.Failed
}

func post(ctx context.Context, address string, form url.Values) (status int, body []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, fmt.Errorf("google: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return send(req)
}

func send(req *http.Request) (status int, body []byte, err error) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, &calendar.Error{Code: calendar.Unreachable, Err: fmt.Errorf("google: %w", err)}
	}
	defer func() { _ = resp.Body.Close() }() // it was read
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return 0, nil, &calendar.Error{Code: calendar.Unreachable, Err: fmt.Errorf("google: read the answer: %w", err)}
	}
	if len(body) > maxAnswer {
		return 0, nil, &calendar.Error{Code: calendar.TooLarge, Err: errors.New("google: the answer is too large")}
	}
	return resp.StatusCode, body, nil
}
