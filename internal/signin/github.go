// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signin

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/oauth2"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const gitHubAddress = "https://github.com"

// gitHub signs people in with OAuth 2, because GitHub gives no ID token. Its
// answer to the question whom a token belongs to takes the place of one.
//
// The client can be a GitHub App or an OAuth app, which have the same addresses.
// No scope is asked for: a GitHub App knows none, and the public profile, which
// says who somebody is, needs none.
type gitHub struct {
	config oauth2.Config
	web    string // the address of the service, also its name as an issuer
	user   string // the address that says whom a token belongs to
	http   *http.Client
}

// NewGitHub returns the provider for github.com, or for the GitHub Enterprise
// Server at another address.
func NewGitHub(address string, c Client) Provider {
	web := strings.TrimSuffix(address, "/")
	api := web + "/api/v3"
	if web == gitHubAddress {
		api = "https://api.github.com"
	}
	return &gitHub{
		config: oauth2.Config{
			ClientID: c.ID, ClientSecret: c.Secret, RedirectURL: c.Callback,
			Endpoint: oauth2.Endpoint{
				AuthURL: web + "/login/oauth/authorize", TokenURL: web + "/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		web: web, user: api + "/user", http: newClient(),
	}
}

func (p *gitHub) Address(_ context.Context, a Attempt) (string, error) {
	return p.config.AuthCodeURL(a.State, oauth2.S256ChallengeOption(a.Verifier)), nil
}

func (p *gitHub) Finish(ctx context.Context, a Attempt, answer url.Values) (Identity, error) {
	code, err := codeIn(a, answer)
	if err != nil {
		return Identity{}, err
	}
	token, err := p.config.Exchange(context.WithValue(ctx, oauth2.HTTPClient, p.http), code, oauth2.VerifierOption(a.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange the code: %w", err)
	}
	id, err := p.owner(ctx, token.AccessToken)
	if err != nil {
		return Identity{}, fmt.Errorf("ask who signed in: %w", err)
	}
	return id, nil
}

// owner returns the person that a token belongs to.
func (p *gitHub) owner(ctx context.Context, token string) (Identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.user, nil)
	if err != nil {
		return Identity{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := p.http.Do(req)
	if err != nil {
		return Identity{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Identity{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Identity{}, errors.New(resp.Status)
	}
	var user struct {
		ID      int64  `json:"id"`
		Login   string `json:"login"`
		Name    string `json:"name"`
		Email   string `json:"email"` // empty unless the person shows it to everybody
		Picture string `json:"avatar_url"`
	}
	if err := json.Unmarshal(body, &user, jsonopt.Read); err != nil {
		return Identity{}, err
	}
	if user.ID == 0 {
		return Identity{}, errors.New("the answer names nobody")
	}
	// The login can be given up and taken by somebody else. The number cannot.
	return Identity{
		Issuer: p.web, Subject: strconv.FormatInt(user.ID, 10),
		Name: cmp.Or(user.Name, user.Login), Email: user.Email, Picture: user.Picture,
	}, nil
}
