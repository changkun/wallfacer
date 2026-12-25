// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/loopback"
)

// endpoint is what follows the address of a service. OpenAI has made it common.
const endpoint = "/v1/audio/transcriptions"

const (
	patience    = 3 * time.Minute // for one piece
	maxAnswer   = 1 << 20         // bytes
	maxAsPrompt = 800             // characters; whisper reads the last 224 tokens of it
)

// ErrAddress means that a text is no address that sound may be sent to.
var ErrAddress = errors.New("speech: not an https address")

// parseAddress returns the address of a service in the text of a person, without the
// path that is the same for all. Without encryption it can only be on this computer.
func parseAddress(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return "", ErrAddress
	}
	encrypted := u.Scheme == "https" || u.Scheme == "http" && loopback.Host(u.Hostname())
	if u.Hostname() == "" || !encrypted || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", ErrAddress
	}
	address := strings.TrimRight(u.String(), "/")
	address = strings.TrimSuffix(address, strings.TrimPrefix(endpoint, "/v1"))
	return strings.TrimSuffix(address, "/v1"), nil
}

// A Service is somebody else who writes down what is said. The sound goes there.
type Service struct {
	Address string `json:"address"` // without "/v1/audio/transcriptions"
	Model   string `json:"model"`
	Key     string `json:"key"`
}

// services asks a service. One that leads to another address would have the key and the
// sound sent there, so it is not followed. A trace has the address and no more.
var services = &http.Client{
	Timeout:       patience,
	Transport:     otel.Transport(nil),
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Timed is false: the newest models answer with the text alone.
func (s Service) Timed() bool { return false }

// Listen sends the sound and returns its text as one line.
func (s Service) Listen(ctx context.Context, sound Wave, hint Hint) ([]Line, error) {
	body, kind, err := s.form(sound, hint)
	if err != nil {
		return nil, fmt.Errorf("speech: write the request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Address+endpoint, body)
	if err != nil {
		return nil, problem(NotThere, "%w", ErrAddress) // the address was checked when it was saved
	}
	req.Header.Set("Content-Type", kind)
	if s.Key != "" {
		req.Header.Set("Authorization", "Bearer "+s.Key)
	}
	resp, err := services.Do(req)
	if err != nil {
		return nil, unreached(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }() // it was only read
	if resp.StatusCode != http.StatusOK {
		return nil, answered(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return nil, unreached(ctx, err)
	}
	var answer struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(raw, &answer, jsonopt.Read); err != nil || answer.Text == nil {
		// The answer is not in the error: it can be what was said.
		return nil, problem(NotThere, "the service answers with something else than a text")
	}
	return []Line{{Text: *answer.Text}}, nil
}

// form is the request. What every model takes is in it and nothing more.
func (s Service) form(sound Wave, hint Hint) (_ *bytes.Buffer, kind string, _ error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fields := [][2]string{{"model", s.Model}, {"response_format", "json"}}
	if hint.Language != "" {
		fields = append(fields, [2]string{"language", hint.Language})
	}
	if words := asPrompt(hint.Words); words != "" {
		fields = append(fields, [2]string{"prompt", words})
	}
	for _, f := range fields {
		if err := w.WriteField(f[0], f[1]); err != nil {
			return nil, "", err
		}
	}
	file, err := w.CreateFormFile("file", "sound.wav")
	if err != nil {
		return nil, "", err
	}
	if _, err := file.Write(sound.file()); err != nil {
		return nil, "", err
	}
	return &body, w.FormDataContentType(), w.Close()
}

// asPrompt is how a model is told which words can come up.
func asPrompt(words []string) string {
	text := ""
	for _, w := range words {
		if len(text)+len(w) > maxAsPrompt {
			break
		}
		if text != "" {
			text += ", "
		}
		text += w
	}
	return text
}

// unreached is why a service gave no answer. The address stays out of it, as some have
// a secret in it.
func unreached(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if u, ok := errors.AsType[*url.Error](err); ok {
		err = u.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return problem(TookLong, "the service took longer than %s", patience)
	}
	return problem(Unreachable, "ask the service: %w", err)
}

// answered is what the status of a failed answer means. What else is in the answer can
// repeat the request, so it is not in the error.
func answered(status int) error {
	why := Unreachable
	switch {
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		why = Refused
	case status == http.StatusNotFound, status == http.StatusMethodNotAllowed, status >= 300 && status < 400:
		why = NotThere
	case status == http.StatusPaymentRequired, status == http.StatusTooManyRequests:
		why = Limited
	case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
		why = Unfit
	}
	return problem(why, "the service answered %d", status)
}
