// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package atlatere is this computer as the agent at latere.ai sees it.
//
// That agent thinks at latere.ai and uses its tools here. A program of Latere lets it: the command
// `latere devices connect`, or Latere Studio. It keeps the agent in the folders that the person
// has shared, and answers on a socket which of them these are. Nothing here changes what is shared.
package atlatere

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A Problem is why the agent cannot work here, as a sentence for the person.
type Problem struct{ harness.Hosted }

func problem(text, command string) *Problem {
	return &Problem{harness.Hosted{Missing: text, Command: command}}
}

func (p *Problem) Error() string { return p.Why() }

// A Computer is this one while it is connected.
type Computer struct {
	ID      string // by which a session names it
	folders []folder
	policy  string // the file that says what is shared
}

// folder is one that sessions may use.
type folder struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

// socketAnswers is how long the program on this computer may take.
const socketAnswers = 2 * time.Second

// SignIn returns the sign-in with which the agent works, for a program with some variables. The
// error is that nobody is signed in, or a [*Problem].
func SignIn(lookup func(name string) string) (*login.Keeper, error) {
	k, err := login.Found(lookup)
	if err != nil {
		return nil, err
	}
	switch {
	case k.Who() == "":
		return nil, login.ErrNone
	case k.Organization() != "":
		return nil, problem("The agent of latere.ai works for a personal account only. Sign out of the organization, then sign in again.", "")
	}
	return k, nil
}

// Connected returns this computer, or a [*Problem] when the agent does not reach it. The person is
// told to share a folder with it then.
func Connected(ctx context.Context, lookup func(name string) string, share string) (Computer, error) {
	if runtime.GOOS == "windows" {
		return Computer{}, problem("The agent of latere.ai cannot use a computer with Windows.", "")
	}
	state, config, err := places(lookup)
	if err != nil {
		return Computer{}, err
	}
	socket := filepath.Join(state, "latere", "devices", "control.sock")
	client := &http.Client{Timeout: socketAnswers, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	var status struct {
		Device string `json:"device"`
		State  string `json:"state"`
	}
	c := Computer{policy: filepath.Join(config, "latere", "device.yaml")}
	if err := ask(ctx, client, "/v1/status", &status); err != nil {
		connect := "latere devices connect"
		if _, err := os.Stat(c.policy); err != nil { // connected for the first time, it has no folders
			connect += " --folder " + quoted(share)
		}
		return c, problem("This computer is not connected to latere.ai.", connect)
	}
	switch status.State {
	case "online":
	case "paused":
		return c, problem("The connection of this computer to latere.ai is paused.", "latere devices resume")
	case "not_connected":
		return c, problem("This computer is not connected to latere.ai. Connect it in Latere Studio.", "")
	default:
		return c, problem("This computer cannot reach latere.ai at the moment.", "")
	}
	var policy struct {
		Folders []folder `json:"folders"`
	}
	if err := ask(ctx, client, "/v1/policy", &policy); err != nil {
		return c, fmt.Errorf("ask which folders are shared with latere.ai: %w", err)
	}
	c.ID, c.folders = status.Device, policy.Folders
	return c, nil
}

// ask gets an answer of the program that connects this computer.
func ask(ctx context.Context, client *http.Client, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://latere"+path, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return json.UnmarshalRead(io.LimitReader(resp.Body, 1<<20), into, jsonopt.Read)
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

// Shares returns nil when the agent may use a folder, and change it if it has to, and otherwise a
// [*Problem].
func (c Computer) Shares(dir string, changes bool) error {
	reads := false
	for _, f := range c.folders {
		if in, err := relpath.Contains(workspace.FromHome(f.Path), dir); err != nil || !in {
			continue // one that is gone holds nothing
		}
		if reads = true; f.Write || !changes {
			return nil
		}
	}
	if reads {
		return problem(fmt.Sprintf("The agent of latere.ai can only read %s. Set write to true for it in %s, then run latere devices connect again.", short(dir), short(c.policy)), "")
	}
	return problem(fmt.Sprintf("The folder %s is not shared with latere.ai. Add it to folders in %s, then run latere devices connect again.", short(dir), short(c.policy)), "")
}

// Agent says whether the agent at latere.ai can work in a folder of this computer, for a program
// with some variables.
func Agent(ctx context.Context, lookup func(name string) string, dir string) harness.Hosted {
	_, err := SignIn(lookup)
	var c Computer
	if err == nil {
		c, err = Connected(ctx, lookup, dir)
	}
	if err == nil {
		err = c.Shares(dir, true)
	}
	if err == nil {
		return harness.Hosted{Ready: true}
	}
	if p, ok := errors.AsType[*Problem](err); ok {
		return p.Hosted
	}
	if !errors.Is(err, login.ErrNone) {
		logger.Runner.Warn("the agent of latere.ai cannot be used", "error", err)
	}
	return harness.Hosted{}
}

// short returns a path as a person writes it.
func short(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return dir
	}
	if rel, err := filepath.Rel(home, dir); err == nil && filepath.IsLocal(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return dir
}

// quoted returns a path as one word of a shell. The sign for the home folder has to stay outside of
// the quotes.
func quoted(dir string) string {
	word := short(dir)
	if !strings.ContainsAny(word, " \t'\"\\$`&;()<>|*?[]#!{}") {
		return word
	}
	sign := ""
	if rest, ok := strings.CutPrefix(word, "~/"); ok {
		sign, word = "~/", rest
	}
	return sign + "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
