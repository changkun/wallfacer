// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package linear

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
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const (
	// largest is how much of an answer is read, in bytes. The text of an issue and 250
	// comments is far below it.
	largest = 32 << 20
	// pause is how long Linear is left alone after too many requests when it does not say.
	pause = time.Minute
)

// service asks Linear. An answer that leads to another address would have the key sent
// there, so it is not followed.
var service = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     otel.Transport(nil),
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// request sends one question with a key and reads the data of the answer into out.
func (c *Connection) request(ctx context.Context, key, query string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars}, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("linear: write the request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("linear: %w", err)
	}
	req.Header.Set("Authorization", key) // without "Bearer", which is for the tokens of an app
	req.Header.Set("Content-Type", "application/json")
	resp, err := service.Do(req)
	if err != nil {
		return fmt.Errorf("linear: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // it was only read
	raw, err := io.ReadAll(io.LimitReader(resp.Body, largest))
	if err != nil {
		return fmt.Errorf("linear: read the answer: %w", err)
	}
	answer := struct {
		Data   any     `json:"data"`
		Errors []wrong `json:"errors"`
	}{Data: out}
	unread := json.Unmarshal(raw, &answer, jsonopt.Read)
	if resp.StatusCode != http.StatusOK || len(answer.Errors) > 0 {
		return c.refused(resp, answer.Errors)
	}
	if unread != nil {
		return errors.New("linear: the answer is not what it should be") // the cause can quote an issue
	}
	return nil
}

// wrong is one reason why Linear does not answer a question.
type wrong struct {
	Message    string `json:"message"`
	Extensions struct {
		Type string `json:"type"`
		Code string `json:"code"`
		// ForPeople is the sentence that Linear shows to a person.
		ForPeople string `json:"userPresentableMessage"`
	} `json:"extensions"`
}

// kinds has what the types and codes of Linear's errors are to those who ask a tracker. The
// others can pass, such as an error within Linear.
var kinds = map[string]error{
	"authenticationerror":     issues.ErrEnded,
	"forbidden":               issues.ErrForbidden,
	"featurenotaccessible":    issues.ErrForbidden,
	"ratelimited":             issues.ErrLimited,
	"invalidinput":            issues.ErrRefused,
	"inputerror":              issues.ErrRefused,
	"usererror":               issues.ErrRefused,
	"usagelimitexceeded":      issues.ErrRefused,
	"graphqlerror":            issues.ErrRefused,
	"graphqlvalidationfailed": issues.ErrRefused,
}

// statuses has the kinds of errors that say no more than a status.
var statuses = map[int]error{
	http.StatusUnauthorized:    issues.ErrEnded,
	http.StatusForbidden:       issues.ErrForbidden,
	http.StatusTooManyRequests: issues.ErrLimited,
}

// oneWord makes the names of errors the same that Linear writes as "invalid input" in one
// place and as INVALID_INPUT in another.
var oneWord = strings.NewReplacer(" ", "", "_", "")

// refused returns the error of an answer without data.
func (c *Connection) refused(resp *http.Response, all []wrong) error {
	kind, said := statuses[resp.StatusCode], "status "+strconv.Itoa(resp.StatusCode)
	if len(all) > 0 {
		first := all[0]
		said = sanitize.Truncate(first.Message, 200)
		if first.Extensions.ForPeople != "" {
			said += " (" + sanitize.Truncate(first.Extensions.ForPeople, 200) + ")"
		}
		for _, name := range []string{first.Extensions.Code, first.Extensions.Type} {
			if known := kinds[oneWord.Replace(strings.ToLower(name))]; known != nil {
				kind = known
			}
		}
	}
	if kind == nil {
		return fmt.Errorf("linear: %s", said)
	}
	if errors.Is(kind, issues.ErrLimited) {
		c.wait(resp.Header.Get("Retry-After"))
	}
	return fmt.Errorf("linear: %s: %w", said, kind)
}

// wait leaves Linear alone for as many seconds as it says.
func (c *Connection) wait(said string) {
	long := pause
	if seconds, err := strconv.Atoi(said); err == nil && seconds > 0 {
		long = time.Duration(seconds) * time.Second
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.again = time.Now().Add(long)
}
