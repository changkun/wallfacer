// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// apiVersion pins the GitHub REST API version. GitHub honors the
// X-GitHub-Api-Version header and warns on omission; pinning avoids silent
// behavior drift when the default version advances.
const apiVersion = "2022-11-28"

// APIError is a non-2xx GitHub response mapped to a Go error. Callers branch on
// the sentinels ([ErrUnauthorized], [ErrRateLimited], [ErrForbidden],
// [ErrNotFound]) via errors.Is.
type APIError struct {
	StatusCode int
	Message    string
	// Remaining is how many requests GitHub still accepts in this period, 0 also
	// when the response does not say.
	Remaining int
	// Again is the time from which GitHub takes requests again, when it says so.
	Again time.Time
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github: api status %d: %s", e.StatusCode, e.Message)
}

// Sentinels for the status conditions handlers must distinguish. APIError
// matches the relevant one through Is so callers can use errors.Is.
var (
	// ErrUnauthorized is a 401: token missing/expired -> refresh or reconnect.
	ErrUnauthorized = errors.New("github: unauthorized")
	// ErrForbidden is a 403 that is not a rate limit (e.g. org boundary).
	ErrForbidden = errors.New("github: forbidden")
	// ErrRateLimited is a primary or secondary rate-limit rejection -> back off.
	ErrRateLimited = errors.New("github: rate limited")
	// ErrNotFound is a 404.
	ErrNotFound = errors.New("github: not found")
	// ErrRefused is a 422: GitHub understood the request and does not do it.
	ErrRefused = errors.New("github: refused")
)

// Is matches an APIError against the package status sentinels so callers can
// use errors.Is. A 403 maps to ErrRateLimited when the budget is exhausted and
// to ErrForbidden otherwise (the two are mutually exclusive).
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.StatusCode == http.StatusUnauthorized
	case ErrRateLimited:
		return e.limited()
	case ErrForbidden:
		return e.StatusCode == http.StatusForbidden && !e.limited()
	case ErrNotFound:
		return e.StatusCode == http.StatusNotFound
	case ErrRefused:
		return e.StatusCode == http.StatusUnprocessableEntity
	}
	return false
}

// limited reports whether GitHub wants fewer requests. The limit on many at once
// leaves some of the hour, and says for how long to wait.
func (e *APIError) limited() bool {
	return e.StatusCode == http.StatusTooManyRequests ||
		e.StatusCode == http.StatusForbidden && (e.Remaining == 0 || !e.Again.IsZero())
}

// apiMessage extracts what GitHub says about an error from a response body, falling back to a
// truncated raw body when it is not the expected shape. For what it could not process, the
// reason is in a list beside a message that is always the same.
func apiMessage(data []byte) string {
	var payload struct {
		Message string           `json:"message"`
		Errors  []jsontext.Value `json:"errors"` // texts, or objects with a message
	}
	if err := json.Unmarshal(data, &payload, jsonopt.Read); err == nil && payload.Message != "" {
		var reasons []string
		for _, e := range payload.Errors {
			var object struct {
				Message string `json:"message"`
			}
			var text string
			if json.Unmarshal(e, &text, jsonopt.Read) != nil && json.Unmarshal(e, &object, jsonopt.Read) == nil {
				text = object.Message
			}
			if text != "" {
				reasons = append(reasons, text)
			}
		}
		if len(reasons) > 0 {
			return strings.Join(reasons, ". ")
		}
		return payload.Message
	}
	s := sanitize.Truncate(strings.TrimSpace(string(data)), 200)
	if s == "" {
		return "(no body)"
	}
	return s
}
