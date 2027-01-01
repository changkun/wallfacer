// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atlatere

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A Program is the one of Latere that connects this computer, whoever has started it. It answers
// on a socket (https://github.com/latere-ai/latere-cli/blob/main/docs/devices.md).
type Program struct {
	socket *http.Client
	policy string // the file that says what is shared
}

const (
	// socketAnswers is how long it may take for what it knows by itself.
	socketAnswers = 2 * time.Second
	// connects is how long it may take to make a device of this computer at latere.ai.
	connects = time.Minute
)

// ProgramOf returns the one of whoever has these variables.
func ProgramOf(lookup func(name string) string) (Program, error) {
	state, config, err := places(lookup)
	if err != nil {
		return Program{}, err
	}
	socket := filepath.Join(state, "latere", "devices", "control.sock")
	return Program{
		policy: filepath.Join(config, "latere", "device.yaml"),
		socket: &http.Client{Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "unix", socket)
			},
		}},
	}, nil
}

// places returns the folders in which the programs of Latere have their state and their settings.
// They are the same on every system.
func places(lookup func(name string) string) (state, config string, err error) {
	state, config = lookup("XDG_STATE_HOME"), lookup("XDG_CONFIG_HOME")
	if state != "" && config != "" {
		return state, config, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("find the settings of the latere command: %w", err)
	}
	return cmp.Or(state, filepath.Join(home, ".local", "state")), cmp.Or(config, filepath.Join(home, ".config")), nil
}

// State is what the program says of the connection.
type State string

// The states that somebody asks for.
const (
	StateOnline       State = "online"
	StateStarting     State = "starting"
	statePaused       State = "paused"
	stateNotConnected State = "not_connected"
)

// State returns that of now, and the ID that this computer has at latere.ai. It fails when no
// program runs.
func (p Program) State(ctx context.Context) (is State, device string, err error) {
	var status struct {
		Device string `json:"device"`
		State  State  `json:"state"`
	}
	err = p.ask(ctx, http.MethodGet, "/v1/status", nil, &status)
	return status.State, status.Device, err
}

// RefusedError is that the program does not do something.
type RefusedError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details struct {
		Detail string `json:"detail"`
	} `json:"details"`
}

func (e *RefusedError) Error() string {
	return strings.Join(slices.DeleteFunc([]string{e.Message, e.Details.Detail, e.Code}, func(s string) bool { return s == "" }), ": ")
}

// ask gets an answer of the program.
func (p Program) ask(ctx context.Context, method, path string, body, into any) error {
	ctx, end := context.WithTimeout(ctx, map[bool]time.Duration{true: socketAnswers, false: connects}[method == http.MethodGet])
	defer end()
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body, jsonopt.Write)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://latere"+path, sent)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.socket.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	answer := io.LimitReader(resp.Body, 1<<20)
	if resp.StatusCode != http.StatusOK {
		var refused struct {
			Error *RefusedError `json:"error"`
		}
		if json.UnmarshalRead(answer, &refused, jsonopt.Read) != nil || refused.Error == nil {
			return errors.New(resp.Status)
		}
		return refused.Error
	}
	if into == nil {
		return nil
	}
	return json.UnmarshalRead(answer, into, jsonopt.Read)
}

// Terms are what a person allows with a connection.
//
//ts:export LatereTerms
type Terms struct {
	Facts []Fact `json:"facts"`
	// Consent names them in the answer of the person. Other terms have another one.
	Consent string `json:"consent"`
}

// Fact is a sentence of the terms, with what it is about and what follows from it.
//
//ts:export LatereFact
type Fact struct {
	Text  string   `json:"text"`
	Items []string `json:"items,omitempty"`
	Note  string   `json:"note,omitempty"`
}

// ErrAsksFirst says that the person is asked before each session at latere.ai. Nobody is there to
// answer for a program that runs by itself.
var ErrAsksFirst = errors.New("this computer asks before each session")

// Connect lets sessions at latere.ai work in a folder. It returns the terms when the person has
// not agreed to them as they are now, and changes nothing then. Without an error and without terms
// there is nothing left to do.
func (p Program) Connect(ctx context.Context, folder, consent string) (*Terms, error) {
	is, _, err := p.State(ctx)
	if err != nil {
		return nil, err
	}
	if is == stateNotConnected {
		return p.connect(ctx, folder, consent)
	}
	return p.share(ctx, folder, consent)
}

// connect makes a device of this computer, on the terms that the program proposes for it.
func (p Program) connect(ctx context.Context, folder, consent string) (*Terms, error) {
	var proposed struct {
		Terms
		Policy   jsontext.Value `json:"policy"`
		Problems []string       `json:"problems"`
	}
	asked := url.Values{"folder": {folder}, "session_start": {"allow"}}
	if err := p.ask(ctx, http.MethodGet, "/v1/connect?"+asked.Encode(), nil, &proposed); err != nil {
		return nil, fmt.Errorf("ask what a connection allows: %w", err)
	}
	if len(proposed.Problems) > 0 {
		return nil, fmt.Errorf("connect this computer: %s", strings.Join(proposed.Problems, "; "))
	}
	if consent != proposed.Consent {
		return &proposed.Terms, nil
	}
	if err := p.ask(ctx, http.MethodPost, "/v1/connect", map[string]any{"policy": proposed.Policy, "consent": consent}, nil); err != nil {
		return nil, fmt.Errorf("connect this computer: %w", err)
	}
	return nil, nil
}

// share adds the folder to those that the person has shared before.
func (p Program) share(ctx context.Context, folder, consent string) (*Terms, error) {
	shared, err := p.shared(ctx)
	switch {
	case err != nil:
		return nil, err
	case shared.SessionStart == "ask":
		return nil, ErrAsksFirst
	case shared.holds(folder) == changes:
		return nil, nil
	}
	folders := slices.DeleteFunc(slices.Clone(shared.Folders), func(f sharedFolder) bool { return workspace.FromHome(f.Path) == folder })
	folders = append(folders, sharedFolder{Path: folder, Write: true})
	raw, err := json.Marshal(folders, jsonopt.Write)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	terms := &Terms{Consent: hex.EncodeToString(sum[:]), Facts: []Fact{
		{
			Text:  "Sessions you start at latere.ai can also run commands and read and edit files in this folder:",
			Items: []string{short(folder)},
			Note:  "Commands that sessions run on this computer now are stopped.",
		},
		{Text: "What the agent reads there is sent to latere.ai and saved there."},
	}}
	if consent != terms.Consent {
		return terms, nil
	}
	if err := p.ask(ctx, http.MethodPut, "/v1/policy", map[string]any{"folders": folders}, nil); err != nil {
		return nil, fmt.Errorf("share the folder: %w", err)
	}
	return nil, nil
}

// shared is what the person has allowed.
type shared struct {
	Folders      []sharedFolder `json:"folders"`
	SessionStart string         `json:"session_start"`
}

// sharedFolder is one that sessions may use.
type sharedFolder struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

func (p Program) shared(ctx context.Context) (shared, error) {
	var s shared
	if err := p.ask(ctx, http.MethodGet, "/v1/policy", nil, &s); err != nil {
		return s, fmt.Errorf("ask which folders are shared with latere.ai: %w", err)
	}
	return s, nil
}
