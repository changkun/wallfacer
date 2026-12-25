// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package signin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"latere.ai/x/pkg/otel"
)

// A Client is this server as a service knows it, after somebody registered it
// there.
type Client struct {
	ID       string
	Secret   string // empty for one that has none and proves itself by PKCE alone
	Callback string // the address that the service sends the browser back to
}

// openID is a service that speaks OpenID Connect. It uses what the standard
// asks of every such service: the discovery document and a signed ID token.
// The access token can have any form, and is used for the standard's userinfo
// request alone.
type openID struct {
	client Client
	issuer string
	http   *http.Client
	// found is the service as its discovery document describes it, nil until
	// it was read once. It is read at the first sign-in and not at the start,
	// so that a service that is down does not keep the server from starting.
	found atomic.Pointer[oidc.Provider]
}

// NewOpenID returns the provider for the service at issuer.
func NewOpenID(issuer string, c Client) Provider {
	return &openID{
		client: c, issuer: issuer,
		// A person looks at an empty page while the service is asked.
		http: &http.Client{Timeout: 15 * time.Second, Transport: otel.Transport(nil)},
	}
}

func (p *openID) Address(ctx context.Context, a Attempt) (string, error) {
	_, config, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	return config.AuthCodeURL(a.State, oidc.Nonce(a.Nonce), oauth2.S256ChallengeOption(a.Verifier)), nil
}

func (p *openID) Finish(ctx context.Context, a Attempt, answer url.Values) (Identity, error) {
	code, err := codeIn(a, answer)
	if err != nil {
		return Identity{}, err
	}
	service, config, err := p.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	ctx = oidc.ClientContext(ctx, p.http)
	tokens, err := config.Exchange(ctx, code, oauth2.VerifierOption(a.Verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange the code: %w", err)
	}
	signed, ok := tokens.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("the service sent no ID token")
	}
	id, err := service.Verifier(&oidc.Config{ClientID: p.client.ID}).Verify(ctx, signed)
	if err != nil {
		return Identity{}, fmt.Errorf("check the ID token: %w", err)
	}
	if a.Nonce == "" || id.Nonce != a.Nonce {
		return Identity{}, ErrForeign
	}
	var said claims
	if err := id.Claims(&said); err != nil {
		return Identity{}, fmt.Errorf("read the ID token: %w", err)
	}
	if said.Name == "" && service.UserInfoEndpoint() != "" {
		said = p.askMore(ctx, service, id.Subject, tokens, said)
	}
	return said.identity(id.Issuer, id.Subject), nil
}

// discover returns the service as it describes itself, and what to ask it with.
func (p *openID) discover(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	service := p.found.Load()
	if service == nil {
		var err error
		if service, err = oidc.NewProvider(oidc.ClientContext(ctx, p.http), p.issuer); err != nil {
			return nil, nil, fmt.Errorf("discover %s: %w", p.issuer, err)
		}
		p.found.Store(service)
	}
	var said struct {
		Methods []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := service.Claims(&said); err != nil {
		return nil, nil, fmt.Errorf("read the discovery document of %s: %w", p.issuer, err)
	}
	endpoint := service.Endpoint()
	// The standard's default is the header. Trying one after the other, as the
	// library would, can use the code up at the first.
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	if p.client.Secret == "" || len(said.Methods) > 0 && !slices.Contains(said.Methods, "client_secret_basic") {
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	return service, &oauth2.Config{
		ClientID: p.client.ID, ClientSecret: p.client.Secret, RedirectURL: p.client.Callback,
		Endpoint: endpoint, Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}, nil
}

// askMore asks for the name of a person, which a service may leave out of the
// ID token. Without an answer the person signs in all the same, under what is
// known.
func (p *openID) askMore(ctx context.Context, service *oidc.Provider, subject string, tokens *oauth2.Token, known claims) claims {
	info, err := service.UserInfo(ctx, oauth2.StaticTokenSource(tokens))
	if err != nil {
		slog.WarnContext(ctx, "sign-in: the service did not say more about a person", "issuer", p.issuer, "error", err)
		return known
	}
	// The standard forbids to use the answer for anybody else.
	if info.Subject != subject {
		slog.WarnContext(ctx, "sign-in: the service spoke about somebody else", "issuer", p.issuer)
		return known
	}
	var said claims
	if err := info.Claims(&said); err != nil {
		slog.WarnContext(ctx, "sign-in: what the service said about a person cannot be read", "issuer", p.issuer, "error", err)
		return known
	}
	return said
}

// claims are the standard's names for what is known about a person.
type claims struct {
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
	Email    string `json:"email"`
	Picture  string `json:"picture"`
	// EmailVerified is a boolean by the standard, and a string at some services.
	EmailVerified any `json:"email_verified"`
}

func (c claims) identity(issuer, subject string) Identity {
	id := Identity{Issuer: issuer, Subject: subject, Name: cmp.Or(c.Name, c.Username), Email: c.Email, Picture: c.Picture}
	// It is shown to the owners of an organization, who would take it for true.
	if c.EmailVerified == false || c.EmailVerified == "false" {
		id.Email = ""
	}
	return id
}
