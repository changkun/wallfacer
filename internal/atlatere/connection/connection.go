// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package connection keeps this computer connected to latere.ai while a server runs, when the
// person has asked for it. It runs the command of Latere that does so for another program.
package connection

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/programlogin"
)

const (
	command = "latere"
	// page says how the command is installed.
	page = "https://github.com/latere-ai/latere-cli#install"
)

// ErrNoCommand says that the command of Latere is not on this computer.
var ErrNoCommand = errors.New("the latere command was not found in PATH")

const (
	// looks is how long the keeper waits before it looks again whether it is needed.
	looks = time.Second
	// rests is how long it waits at most before it starts a command again that has ended.
	rests = time.Minute
	// answers is how long a command that has started, or a connection, may take.
	answers = 10 * time.Second
	// farewell is how long a command that is asked to end may take to end what it runs.
	farewell = 5 * time.Second
)

// A Place is where the work of a server is.
type Place struct {
	Lookup func(name string) string // has the variables of the server
	// Folder has the working copies. Sessions at latere.ai may use it.
	Folder string
	// Remember writes down a program that the server has started, for the next server, which ends
	// what one that was killed has left. What it returns ends all of the program.
	Remember func(name string, pid int) (end func() error, err error)
}

// A Keeper keeps this computer connected, once it is told to and until it is told to stop.
type Keeper struct {
	at Place

	changes sync.Mutex // held by what the person does, one at a time

	mu    sync.Mutex
	stop  func() // ends what keeps the connection; nil while nobody wants it
	ended error  // how the command has ended the last time; nil before, and once it runs again
}

// New returns a keeper that does nothing yet.
func New(at Place) *Keeper { return &Keeper{at: at} }

// Keep begins to keep this computer connected, on the terms that the person has agreed to before.
func (k *Keeper) Keep() {
	k.changes.Lock()
	defer k.changes.Unlock()
	if !k.keeps() {
		k.begin(context.Background())
	}
}

// Stop ends the connection, unless another program has it, and returns when it has ended.
func (k *Keeper) Stop() {
	k.changes.Lock()
	defer k.changes.Unlock()
	k.end()
}

// Connect is Keep for a person who asks for it. It returns terms, and changes nothing, as long as
// they have not agreed to these.
func (k *Keeper) Connect(ctx context.Context, consent string) (*atlatere.Terms, error) {
	k.changes.Lock()
	defer k.changes.Unlock()
	found := atlatere.Check(ctx, k.at.Lookup, k.at.Folder)
	if p, is := errors.AsType[*atlatere.Problem](found); found != nil && (!is || p.Kind == atlatere.Impossible) {
		return nil, found
	}
	kept := k.keeps()
	if !kept {
		if _, err := exec.LookPath(command); err != nil {
			return nil, ErrNoCommand
		}
		k.begin(ctx)
	}
	terms, err := k.agree(ctx, consent)
	if !kept && (terms != nil || err != nil) {
		k.end()
	}
	return terms, err
}

func (k *Keeper) agree(ctx context.Context, consent string) (*atlatere.Terms, error) {
	program, err := atlatere.ProgramOf(k.at.Lookup)
	if err != nil {
		return nil, err
	}
	folder, err := filepath.EvalSymlinks(k.at.Folder)
	if err != nil {
		return nil, err
	}
	// The command has to start, unless another program has the connection.
	var silent error
	if !within(ctx, func() bool { _, _, silent = program.State(ctx); return silent == nil || k.failure() != nil }) || silent != nil {
		return nil, cmp.Or(ctx.Err(), k.failure(), silent)
	}
	terms, err := program.Connect(ctx, folder, consent)
	if terms != nil || err != nil {
		return terms, err
	}
	// Without a network it goes on to try. What is missing then is said where the agent is chosen.
	within(ctx, func() bool { is, _, err := program.State(ctx); return err == nil && is == atlatere.StateOnline })
	return nil, ctx.Err()
}

// within waits until something is so, and reports whether it is.
func within(ctx context.Context, is func() bool) bool {
	ctx, end := context.WithTimeout(ctx, answers)
	defer end()
	for !is() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
	return true
}

// Agent says whether the agent at latere.ai can work here, and what this keeper has to do with it.
func (k *Keeper) Agent(ctx context.Context) harness.Hosted {
	found := atlatere.Check(ctx, k.at.Lookup, k.at.Folder)
	is := atlatere.Agent(found)
	p, isProblem := errors.AsType[*atlatere.Problem](found)
	if found != nil && (!isProblem || p.Kind == atlatere.Impossible) {
		return is
	}
	_, missing := exec.LookPath(command)
	kept, failed := k.keeps(), k.failure() != nil
	switch {
	case found == nil, p.Kind == atlatere.Interrupted, p.Kind == atlatere.Starting && !kept:
		if kept {
			is.Connection = harness.ConnectionKept
		} else if missing == nil { // else nothing here could take it over
			is.Connection = harness.ConnectedByAnother
		}
		return is
	case missing != nil && p.Kind == atlatere.NotShared:
		return is
	case missing != nil:
		return harness.Hosted{Missing: "Install the latere command to connect this computer.", Page: page}
	case p.Kind == atlatere.NotShared, !kept:
		return harness.Hosted{Missing: "The agent of latere.ai cannot use this computer yet. Connect it in Settings › Models.", Connection: harness.NotConnected}
	case failed:
		return harness.Hosted{
			Missing: "This computer could not be connected to latere.ai.", Command: "latere devices connect", Connection: harness.ConnectionKept,
		}
	}
	return harness.Hosted{Ready: true, Connection: harness.ConnectionKept} // it is about to be, and an agent waits for it
}

func (k *Keeper) keeps() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.stop != nil
}

func (k *Keeper) failure() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.ended
}

// note keeps how the command has ended, and logs it unless it is as the last time.
func (k *Keeper) note(err error) {
	k.mu.Lock()
	known := k.ended != nil && err != nil && k.ended.Error() == err.Error()
	k.ended = err
	k.mu.Unlock()
	if err != nil && !known {
		logger.Main.Warn("this computer is not connected to latere.ai", "error", err)
	}
}

// begin keeps the connection for longer than the request that asks for it.
func (k *Keeper) begin(ctx context.Context) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	var work sync.WaitGroup
	k.note(nil)
	k.mu.Lock()
	k.stop = func() {
		cancel()
		work.Wait()
	}
	k.mu.Unlock()
	work.Go(func() { k.keep(ctx) })
}

func (k *Keeper) end() {
	k.mu.Lock()
	stop := k.stop
	k.stop = nil
	k.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// keep runs the command for as long as somebody is signed in and no other program has the
// connection, and again when it has ended by itself.
func (k *Keeper) keep(ctx context.Context) {
	rest := looks
	for {
		wait := looks
		if k.needed(ctx) {
			began := time.Now()
			if err := k.serve(ctx); ctx.Err() == nil {
				k.note(err)
			}
			if time.Since(began) > rests {
				rest = looks
			}
			wait, rest = rest, min(2*rest, rests)
		} else {
			k.note(nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (k *Keeper) needed(ctx context.Context) bool {
	if !k.signedIn() {
		return false
	}
	program, err := atlatere.ProgramOf(k.at.Lookup)
	if err != nil {
		return false
	}
	_, _, silent := program.State(ctx)
	return silent != nil
}

func (k *Keeper) signedIn() bool {
	_, err := atlatere.SignIn(k.at.Lookup)
	return err == nil
}

// serve runs the command until it ends, until nobody is signed in any more, or until ctx ends. It
// stops what sessions run here when it is asked to end.
func (k *Keeper) serve(ctx context.Context) error {
	ctx, end := context.WithCancel(ctx)
	defer end()
	path, err := exec.LookPath(command)
	if err != nil {
		return ErrNoCommand
	}
	said := new(programlogin.Tail)
	cmd := exec.CommandContext(ctx, path, "devices", "serve")
	cmd.Env = k.environment()
	cmd.Stdout, cmd.Stderr = said, said
	wait, err := procgroup.StartAsked(cmd, farewell)
	if err != nil {
		return err
	}
	finish, err := k.at.Remember("latere devices serve", cmd.Process.Pid)
	if err != nil {
		end()
		return errors.Join(err, wait())
	}
	var watch sync.WaitGroup
	watch.Go(func() {
		for k.signedIn() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(looks):
				if program, err := atlatere.ProgramOf(k.at.Lookup); err == nil {
					if _, _, err := program.State(ctx); err == nil {
						k.note(nil)
					}
				}
			}
		}
		end()
	})
	err = wait()
	asked := ctx.Err() != nil
	end()
	watch.Wait()
	if err := finish(); err != nil {
		logger.Main.Warn("the connection to latere.ai may still run", "error", err)
	}
	if asked {
		return nil
	}
	if err == nil {
		err = errors.New("nobody has asked it to")
	}
	return fmt.Errorf("latere devices serve has ended: %w: %s", err, said)
}

// environment is that of this process, with the places that the settings of the server name, and
// without these settings. An account is none of the command, which has the sign-in.
func (k *Keeper) environment() []string {
	env := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return strings.HasPrefix(name, "WALLFACER_") || strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN")
	})
	for _, name := range []string{"XDG_STATE_HOME", "XDG_CONFIG_HOME", "LATERE_AUTH_TOKEN_FILE"} {
		if value := k.at.Lookup(name); value != "" {
			env = append(env, name+"="+value)
		}
	}
	return append(env, "LATERE_NO_UPDATE_CHECK=1") // the person decides when it is replaced
}
