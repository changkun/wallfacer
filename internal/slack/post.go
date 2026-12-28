// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package slack

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// longest is how much of a title or a text is sent. Slack takes 3000 characters in a part
// of a message, and writes some with five.
const longest = 250

// service has no tracing, whose spans have the address of each request. An answer that
// leads elsewhere is not followed.
var service = &http.Client{
	Timeout:       30 * time.Second,
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type payload struct {
	Text   string  `json:"text"` // what the notification of a phone shows
	Blocks []block `json:"blocks"`
}

type block struct {
	Type string `json:"type"`
	Text words  `json:"text"`
}

type words struct {
	Type string `json:"type"`
	Text string `json:"text"`
	// Verbatim keeps Slack from making mentions and links of what somebody wrote.
	Verbatim bool `json:"verbatim"`
}

// literal has what Slack asks for so that a text is read as it is.
var literal = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// message is one message for all notices.
func message(notices []notice.Notice, link func(notice.Notice) string) payload {
	var p payload
	var lines []string
	for _, n := range notices {
		title, text := literal.Replace(sanitize.Truncate(n.Title, longest)), literal.Replace(sanitize.Truncate(n.Text, longest))
		line, shown := title, "*"+title+"*"
		if text != "" {
			line, shown = line+": "+text, shown+"\n"+text
		}
		lines = append(lines, line)
		if link != nil {
			if to := link(n); to != "" {
				shown += "\n<" + literal.Replace(to) + "|Open>"
			}
		}
		p.Blocks = append(p.Blocks, block{Type: "section", Text: words{Type: "mrkdwn", Text: shown, Verbatim: true}})
	}
	p.Text = strings.Join(lines, "\n")
	return p
}

// post sends one message. No error has the address in it.
func post(ctx context.Context, address string, p payload) error {
	body, err := json.Marshal(p, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("slack: write the message: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return ErrAddress
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := service.Do(req)
	if err != nil {
		if of, ok := errors.AsType[*url.Error](err); ok {
			err = of.Err
		}
		return fmt.Errorf("slack: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // it was only read
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	return refusal(resp, sanitize.Truncate(strings.TrimSpace(string(said)), 200))
}

// refusal returns why Slack did not take a message, or nil when it did. said is one word,
// such as "no_service".
func refusal(resp *http.Response, said string) error {
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusTooManyRequests:
		wait := time.Minute
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = time.Duration(seconds) * time.Second
		}
		return fmt.Errorf("slack: too many messages: %w", notice.Later{After: wait})
	case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return fmt.Errorf("%w: %s", ErrEnded, said)
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
		return fmt.Errorf("slack: %s: %w", said, notice.ErrRefused)
	}
	return fmt.Errorf("slack: status %d: %s", resp.StatusCode, said)
}
