// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// program is one of a preview.
type program struct {
	Place

	log     *livelog.Log
	printed addresses
	out     io.Writer // to both, without the codes for a terminal

	// Guarded by the mutex of the previews.
	port  int
	state ProgramState
}

// newPreview returns a preview and what runs it from the end of the one before it, which
// may be nil, to its own.
func (p *Previews) newPreview(key Key, app App) (_ *preview, run func(before *preview)) {
	ctx, stop := context.WithCancelCause(context.Background())
	v := &preview{key: key, label: app.Label, started: time.Now(), stop: stop, ended: make(chan struct{})}
	for _, place := range app.Programs {
		prog := &program{Place: place, log: livelog.Tail(outputKept), state: ProgramState{Name: place.Name, Phase: Starting}}
		if place.Prepare != "" && app.Prepare != PrepareNever {
			prog.state.Phase = Preparing
		}
		prog.out = ansi.NewPlainWriter(io.MultiWriter(prog.log, &prog.printed))
		v.programs = append(v.programs, prog)
	}
	return v, func(before *preview) {
		defer close(v.ended)
		defer stop(nil)
		if before != nil {
			before.end()
		}
		ctx, release := context.WithTimeoutCause(ctx, longest, errTime)
		defer release()
		p.takePorts(ctx, v, before)
		p.prepare(ctx, v, app.Prepare)
		var all sync.WaitGroup
		for _, prog := range v.programs {
			if p.phaseOf(prog) != Ended {
				all.Go(func() { p.serve(ctx, v, prog) })
			}
		}
		all.Wait()
	}
}

func (p *Previews) phaseOf(prog *program) Phase {
	p.mu.Lock()
	defer p.mu.Unlock()
	return prog.state.Phase
}

// change changes the state of a program and says so.
func (p *Previews) change(prog *program, fn func(*ProgramState)) {
	p.mu.Lock()
	before := prog.state
	fn(&prog.state)
	same := prog.state == before
	p.mu.Unlock()
	if !same {
		p.changed.Publish(struct{}{})
	}
}

// takePorts gives each program a port that nobody uses, the one that it had where it is
// free again.
func (p *Previews) takePorts(ctx context.Context, v, before *preview) {
	had := map[string]int{}
	if before != nil {
		for _, prog := range before.programs {
			had[prog.Name] = prog.port
		}
	}
	var free net.ListenConfig
	for _, prog := range v.programs {
		l, err := free.Listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(had[prog.Name])))
		if err != nil {
			l, err = free.Listen(ctx, "tcp", "127.0.0.1:0")
		}
		if err != nil {
			continue // the program has 0, and chooses itself
		}
		// Open until all have one, so that no two get the same.
		defer func() { _ = l.Close() }()
		if at, ok := l.Addr().(*net.TCPAddr); ok {
			p.mu.Lock()
			prog.port = at.Port
			p.mu.Unlock()
		}
	}
}

// prepare runs the commands before the first start, one after the other: two programs can
// share a folder and what is installed there.
func (p *Previews) prepare(ctx context.Context, v *preview, how Preparation) {
	if how == PrepareNever {
		return
	}
	if how == PrepareAgain {
		p.mu.Lock()
		for _, prog := range v.programs {
			delete(p.prepared, preparation{prog.dir, prog.Prepare})
		}
		p.mu.Unlock()
	}
	for _, prog := range v.programs {
		this := preparation{prog.dir, prog.Prepare}
		p.mu.Lock()
		done := p.prepared[this]
		p.mu.Unlock()
		if done || prog.Prepare == "" {
			continue
		}
		if err := prog.command(ctx, v, prog.Prepare); err != nil {
			p.finish(prog, err)
			continue
		}
		p.mu.Lock()
		p.prepared[this] = true
		p.mu.Unlock()
	}
}

// serve runs a program until it ends.
func (p *Previews) serve(ctx context.Context, v *preview, prog *program) {
	p.change(prog, func(s *ProgramState) { s.Phase = Starting })
	looking, enough := context.WithCancel(ctx)
	var search sync.WaitGroup
	search.Go(func() { p.findPage(looking, prog) })
	err := prog.command(ctx, v, prog.Start)
	enough()
	search.Wait()
	p.finish(prog, err)
}

// command runs a line of a program, and writes it before its output.
func (prog *program) command(ctx context.Context, v *preview, line string) error {
	line = strings.ReplaceAll(line, PortWord, strconv.Itoa(prog.port))
	// The system would name the shell as what is missing.
	if _, err := os.Stat(prog.dir); err != nil {
		return fmt.Errorf("go to the folder of the program: %w", err)
	}
	env, err := v.environment(prog)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(prog.log, "$ %s\n", line) // a log takes everything
	return shell.Serve(ctx, prog.dir, line, env, prog.out)
}

// environment returns the variables for a program. Those of its file go to it alone:
// what is written into the folder would be there for an agent too.
func (v *preview) environment(prog *program) ([]string, error) {
	var env []string
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "WALLFACER_") {
			env = append(env, variable)
		}
	}
	if prog.variables != "" {
		raw, err := os.ReadFile(prog.variables)
		if err != nil {
			return nil, fmt.Errorf("read the variables: %w", err)
		}
		for name, value := range dotenv.Parse(raw) {
			env = append(env, name+"="+value)
		}
	}
	// Where a name comes twice the last one counts.
	env = append(env, "BROWSER=none", "NO_COLOR=1", "PORT="+strconv.Itoa(prog.port))
	for _, other := range v.programs {
		if other != prog {
			env = append(env, fmt.Sprintf("%s_PORT=%d", other.prefix(), other.port),
				fmt.Sprintf("%s_URL=http://localhost:%d", other.prefix(), other.port))
		}
	}
	return env, nil
}

// finish notes how a program ended, which is with err.
func (p *Previews) finish(prog *program, err error) {
	exit, exited := errors.AsType[*exec.ExitError](err)
	p.change(prog, func(s *ProgramState) {
		preparing := s.Phase == Preparing
		s.Phase, s.Address, s.Framed = Ended, "", false
		switch {
		case errors.Is(err, errTime):
			s.End = EndedTime
		case errors.Is(err, errStopped):
			// Nobody sees it any more.
		case err == nil || errors.Is(err, exec.ErrWaitDelay):
			s.End, s.Code = EndedItself, new(0)
		case !exited:
			s.End = EndedNotStarted
			_, _ = fmt.Fprintf(prog.log, "%v\n", err)
		case preparing:
			s.End, s.Code = EndedPreparing, new(exit.ExitCode())
		default:
			s.End, s.Code = EndedItself, new(exit.ExitCode())
		}
	})
	prog.log.Close()
}
