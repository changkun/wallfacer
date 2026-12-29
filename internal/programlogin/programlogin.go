// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package programlogin signs a person in to an account through the program that runs its models.
//
// Wallfacer starts the program, which opens the page of the provider in the browser of this
// computer, waits for the answer there, and keeps and renews what it got. No credential goes
// through Wallfacer.
package programlogin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

const (
	// patience is how long a person has for the page of the provider.
	patience = 10 * time.Minute
	// answerTime is how long a program may take to say whether somebody is signed in.
	answerTime = 15 * time.Second
	// outputGrace is how long the output of a program that has ended may stay open, such as
	// by the browser that it has started.
	outputGrace = 2 * time.Second
)

// Own asks a program what it has of its own to get in with. A program that does not answer
// has nothing.
func Own(ctx context.Context, bin string, login harness.Login) harness.Own {
	ctx, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	cmd := command(ctx, bin, login, login.Status)
	answer, err := cmd.Output()
	return login.Own(answer, err == nil)
}

// command returns a run of the program without the variables that it would take before its
// own sign-in, and which it would then tell of in the place of that.
func command(ctx context.Context, bin string, login harness.Login, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = login.Bare(os.Environ())
	cmd.WaitDelay = outputGrace
	return cmd
}

// State is how far a sign-in is that was begun here.
//
//ts:export SignInState
type State string

// The states of a sign-in.
const (
	None    State = "none"
	Waiting State = "waiting" // for the person, on the page of the provider
	Failed  State = "failed"
)

// ErrTooLate is that the person did not sign in in time.
var ErrTooLate = errors.New("the time for the sign-in is over")

// Desk is where the sign-ins of this computer take place, one at a time for each program.
type Desk struct {
	mu        sync.Mutex
	at        map[harness.ID]*attempt
	completed map[harness.ID]int
	running   sync.WaitGroup
}

// attempt is one sign-in. Its fields but cancel are those of the desk's lock.
type attempt struct {
	cancel context.CancelFunc
	state  State
	err    error
}

// NewDesk returns a desk at which nobody is.
func NewDesk() *Desk {
	return &Desk{at: map[harness.ID]*attempt{}, completed: map[harness.ID]int{}}
}

// Start begins the sign-in of a program, in the place of one that is under way. It outlives
// the request that began it. done is called when the person has signed in; its error makes the
// sign-in a failed one.
func (d *Desk) Start(ctx context.Context, id harness.ID, bin string, login harness.Login, done func() error) error {
	d.Cancel(id)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), patience)
	cmd := command(ctx, bin, login, login.Start)
	said := &tail{}
	cmd.Stdout, cmd.Stderr = said, said
	if _, err := procgroup.Start(cmd); err != nil {
		cancel()
		return fmt.Errorf("start the sign-in: %w", err)
	}
	mine := &attempt{cancel: cancel, state: Waiting}
	d.mu.Lock()
	d.at[id] = mine
	d.mu.Unlock()
	d.running.Go(func() {
		defer cancel()
		err := cmd.Wait()
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			err = ErrTooLate
		case ctx.Err() != nil:
			return // it was taken away, and nobody asks for it
		case err != nil:
			err = fmt.Errorf("the program ended with %w: %s", err, said)
		default:
			err = done()
		}
		d.end(id, mine, err)
	})
	return nil
}

func (d *Desk) end(id harness.ID, mine *attempt, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	mine.state, mine.err = None, err
	if err != nil {
		mine.state = Failed
		logger.Main.Warn("a sign-in did not work", "program", id, "error", err)
		return
	}
	d.completed[id]++
}

// Completed returns how many sign-ins of a program have come to their end here. What was found
// out about an account before the last one does not hold for it any more.
func (d *Desk) Completed(id harness.ID) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.completed[id]
}

// At returns how far the sign-in of a program is, and why it failed.
func (d *Desk) At(id harness.ID) (State, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a := d.at[id]; a != nil {
		return a.state, a.err
	}
	return None, nil
}

// Cancel ends the sign-in of a program that is under way, and forgets one that is over.
func (d *Desk) Cancel(id harness.ID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a := d.at[id]; a != nil {
		a.cancel()
		delete(d.at, id)
	}
}

// Close ends every sign-in and waits for their programs.
func (d *Desk) Close() {
	d.mu.Lock()
	for _, a := range d.at {
		a.cancel()
	}
	d.mu.Unlock()
	d.running.Wait()
}
