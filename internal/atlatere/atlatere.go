// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package atlatere is this computer as the agent at latere.ai sees it.
//
// That agent thinks at latere.ai and uses its tools here. A program of Latere lets it: the command
// `latere devices`, or Latere Studio. It keeps the agent in the folders that the person has shared,
// and answers on a socket which of them these are. What is shared changes only with the consent of
// the person, see [Program.Connect].
package atlatere

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A Problem is why the agent cannot work here, as a sentence for the person.
type Problem struct {
	harness.Hosted
	Kind Kind
}

// Kind is what a person, or a server for them, can do about a [Problem].
type Kind int

const (
	// Impossible is what nothing on this computer changes.
	Impossible Kind = iota
	// NotServed is that no program connects this computer.
	NotServed
	// NotShared is that one does, and has no consent of the person to the folder of the work.
	NotShared
	// Starting is that one is about to connect it.
	Starting
	// Interrupted is that the connection is paused or broken off.
	Interrupted
)

func problem(kind Kind, text, command string) *Problem {
	return &Problem{harness.Hosted{Missing: text, Command: command}, kind}
}

func (p *Problem) Error() string { return p.Why() }

// A Computer is this one while it is connected.
type Computer struct {
	ID      string // by which a session names it
	shares  shared
	program Program
}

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
		return nil, problem(Impossible, "The agent of latere.ai works for a personal account only. Sign out of the organization, then sign in again.", "")
	}
	return k, nil
}

// Connected returns this computer, or a [*Problem] when the agent does not reach it. The person is
// told to share a folder with it then.
func Connected(ctx context.Context, lookup func(name string) string, share string) (Computer, error) {
	if runtime.GOOS == "windows" {
		return Computer{}, problem(Impossible, "The agent of latere.ai cannot use a computer with Windows.", "")
	}
	program, err := ProgramOf(lookup)
	if err != nil {
		return Computer{}, err
	}
	c := Computer{program: program}
	is, device, err := program.State(ctx)
	if err != nil {
		connect := "latere devices connect"
		if _, err := os.Stat(program.policy); err != nil { // connected for the first time, it has no folders
			connect += " --folder " + quoted(share)
		}
		return c, problem(NotServed, "This computer is not connected to latere.ai.", connect)
	}
	switch is {
	case StateOnline:
	case statePaused:
		return c, problem(Interrupted, "The connection of this computer to latere.ai is paused.", "latere devices resume")
	case stateNotConnected:
		return c, problem(NotShared, "This computer is not connected to latere.ai. Connect it in Latere Studio.", "")
	case StateStarting:
		return c, problem(Starting, unreached, "")
	default:
		return c, problem(Interrupted, unreached, "")
	}
	c.ID = device
	c.shares, err = program.shared(ctx)
	return c, err
}

const unreached = "This computer cannot reach latere.ai at the moment."

// Reached is [Connected] for the program of an agent, which can wait a little. A server that keeps
// this computer connected may have started only now.
func Reached(ctx context.Context, lookup func(name string) string, share string) (Computer, error) {
	over := time.Now().Add(startsWithin)
	for {
		c, err := Connected(ctx, lookup, share)
		p, is := errors.AsType[*Problem](err)
		waits := is && (p.Kind == Starting || p.Kind == NotServed && IsKept(lookup))
		if !waits || time.Now().After(over) {
			return c, err
		}
		select {
		case <-ctx.Done():
			return c, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// KeptBy is the setting with which a server keeps this computer connected.
const KeptBy = "WALLFACER_CONNECT_LATERE"

// IsKept reports whether the server with these variables does.
func IsKept(lookup func(name string) string) bool { return envconfig.ParseBoolFlag(lookup(KeptBy)) }

// startsWithin is how long a connection takes at most when there is a network.
const startsWithin = 15 * time.Second

// access is what sessions may do in a folder.
type access int

const (
	nothing access = iota
	reads
	changes
)

// holds returns the access to a folder, in which the one that is shared may lie further up.
func (s shared) holds(dir string) access {
	most := nothing
	for _, f := range s.Folders {
		if in, err := relpath.Contains(workspace.FromHome(f.Path), dir); err != nil || !in {
			continue // one that is gone holds nothing
		}
		if f.Write {
			return changes
		}
		most = reads
	}
	return most
}

// Shares returns nil when the agent may use a folder, and change it if it has to, and otherwise a
// [*Problem].
func (c Computer) Shares(dir string, toChange bool) error {
	switch may := c.shares.holds(dir); {
	case may == changes, may == reads && !toChange:
		return nil
	case may == reads:
		return problem(NotShared, fmt.Sprintf("The agent of latere.ai can only read %s. Set write to true for it in %s, then run latere devices connect again.", short(dir), short(c.program.policy)), "")
	}
	return problem(NotShared, fmt.Sprintf("The folder %s is not shared with latere.ai. Add it to folders in %s, then run latere devices connect again.", short(dir), short(c.program.policy)), "")
}

// Check returns nil when the agent at latere.ai can work in a folder of this computer, for a
// program with some variables. The error is that nobody is signed in, or a [*Problem].
func Check(ctx context.Context, lookup func(name string) string, dir string) error {
	if _, err := SignIn(lookup); err != nil {
		return err
	}
	c, err := Connected(ctx, lookup, dir)
	if err != nil {
		return err
	}
	return c.Shares(dir, true)
}

// Agent is what [Check] has found, for the choice of an agent.
func Agent(found error) harness.Hosted {
	if found == nil {
		return harness.Hosted{Ready: true}
	}
	if p, ok := errors.AsType[*Problem](found); ok {
		return p.Hosted
	}
	if !errors.Is(found, login.ErrNone) {
		logger.Runner.Warn("the agent of latere.ai cannot be used", "error", found)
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
