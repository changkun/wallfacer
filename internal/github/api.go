// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// rest asks the REST API as the connected person. path begins with a slash. in is
// sent as JSON unless it is nil. The answer is read into out unless that is nil,
// and as it is when out is a *[]byte.
func (c *Connection) rest(ctx context.Context, method, path string, in, out any) error {
	return c.withToken(ctx, func(app App, token string) error {
		return request(ctx, method, app.api(path), token, in, out)
	})
}

// graph asks the GraphQL API. When GitHub answers only some of the fields, out
// has those and the error is a [Partial].
func (c *Connection) graph(ctx context.Context, query string, vars map[string]any, out any) error {
	return c.withToken(ctx, func(app App, token string) error {
		answer := struct {
			Data   any         `json:"data"`
			Errors []graphFail `json:"errors"`
		}{Data: out}
		in := map[string]any{"query": query, "variables": vars}
		if err := request(ctx, http.MethodPost, app.graph(), token, in, &answer); err != nil {
			return err
		}
		if len(answer.Errors) > 0 {
			return &Partial{fails: answer.Errors}
		}
		return nil
	})
}

// withToken runs ask with a token, and once more with a new one when GitHub does
// not accept the first. That happens before the token's time when a person ended
// and allowed the connection again.
func (c *Connection) withToken(ctx context.Context, ask func(app App, token string) error) error {
	app := c.app()
	if app.ClientID == "" {
		return ErrNoApp
	}
	token, err := c.token(ctx, app, "")
	if err != nil {
		return err
	}
	if err = ask(app, token); !errors.Is(err, ErrUnauthorized) {
		return err
	}
	if token, err = c.token(ctx, app, token); err != nil {
		return err
	}
	return ask(app, token)
}

type graphFail struct {
	Type    string `json:"type"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// Partial is an answer of the GraphQL API without some of the fields that were
// asked for.
type Partial struct{ fails []graphFail }

func (p *Partial) Error() string {
	var said []string
	for _, f := range p.fails {
		said = append(said, f.Message)
	}
	return "github: " + strings.Join(said, "; ")
}

// Is lets errors.Is find the reason of the first field, as for the REST API.
func (p *Partial) Is(target error) bool {
	switch p.fails[0].Type {
	case "NOT_FOUND":
		return target == ErrNotFound
	case "FORBIDDEN", "INSUFFICIENT_SCOPES":
		return target == ErrForbidden
	case "RATE_LIMITED", "RATE_LIMIT":
		return target == ErrRateLimited
	case "UNPROCESSABLE":
		return target == ErrRefused
	}
	return false
}

// Said returns GitHub's own words for why it did not do something, or "".
func Said(err error) string {
	if e, ok := errors.AsType[*APIError](err); ok {
		return e.Message
	}
	if p, ok := errors.AsType[*Partial](err); ok {
		return p.fails[0].Message
	}
	return ""
}

// request sends one request to the REST or the GraphQL API.
func request(ctx context.Context, method, address, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in, jsonopt.Write)
		if err != nil {
			return fmt.Errorf("github: encode the request: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return send(req, out)
}

// send sends req and reads the JSON of the answer into out. Every status but a
// success is an [APIError].
func send(req *http.Request, out any) error {
	client := http.Client{Timeout: 30 * time.Second, Transport: otel.Transport(nil)}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("github: read the answer: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIError(resp, data)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	if raw, ok := out.(*[]byte); ok {
		*raw = data
		return nil
	}
	if err := json.Unmarshal(data, out, jsonopt.Read); err != nil {
		return fmt.Errorf("github: decode the answer: %w", err)
	}
	return nil
}

func newAPIError(resp *http.Response, body []byte) *APIError {
	remaining, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining")) // 0 when it is not said
	e := &APIError{StatusCode: resp.StatusCode, Message: apiMessage(body), Remaining: remaining}
	// A limit on many requests at once says for how long, the one per hour until
	// when.
	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		e.Again = time.Now().Add(time.Duration(seconds) * time.Second)
	} else if at, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && remaining == 0 {
		e.Again = time.Unix(at, 0)
	}
	return e
}
