// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place"
)

// agents are programs on this computer.
type agents struct{ programs executor.Backend }

// errNoAgents is why nobody works on a computer that [New] has returned.
var errNoAgents = errors.New("agents are not started here")

// Ask implements [place.Agents].
func (c computer) Ask(ctx context.Context, run place.Run, told place.Told) (int, error) {
	if c.agents == nil {
		return 0, &place.NotStarted{Err: errNoAgents}
	}
	program, err := c.agents.programs.Launch(ctx, executor.Spec{
		Harness: run.Harness, Request: run.Request, Name: run.Name, Task: run.Task, Env: run.Env, Settings: run.Settings,
	})
	if err != nil {
		return 0, &place.NotStarted{Err: err}
	}
	if told.Began != nil {
		told.Began(func() { _ = program.Kill() }) // it fails when the program has ended
	}
	// Both are read at once: a program waits for whoever reads the one that is full.
	var reading sync.WaitGroup
	reading.Go(func() { _ = pass(program.Stderr(), told.Stderr) }) // without the rest the answer is the same
	unread := pass(program.Stdout(), told.Agent, told.Stdout)
	told.Agent.End()
	reading.Wait()
	exit, err := program.Wait()
	return exit, errors.Join(unread, err)
}

// pass gives each of the writers that there are what can be read, up to its end.
func pass(from io.Reader, to ...io.Writer) error {
	_, err := io.Copy(io.MultiWriter(slices.DeleteFunc(to, func(w io.Writer) bool { return w == nil })...), from)
	return err
}

// Running implements [place.Agents].
func (c computer) Running(ctx context.Context) ([]place.Running, error) {
	if c.agents == nil {
		return nil, nil
	}
	programs, err := c.agents.programs.List(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]place.Running, 0, len(programs))
	for _, p := range programs {
		all = append(all, place.Running{Name: p.Name, Task: p.Task})
	}
	return all, nil
}
