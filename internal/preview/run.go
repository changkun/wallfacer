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
		if !p.prepare(ctx, v, app.Prepare) {
			return
		}
		var all sync.WaitGroup
		for _, prog := range v.programs {
			all.Go(func() { p.serve(ctx, v, prog) })
		}
		all.Wait()
	}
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

// prepare has the folders of an app made ready, and reports whether its programs can start.
// They share what is prepared, so each of them shows it.
func (p *Previews) prepare(ctx context.Context, v *preview, ready func(context.Context, io.Writer) error) bool {
	if ready == nil {
		return true
	}
	err := ready(ctx, preparing{p, v})
	if err == nil {
		return true
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	for _, prog := range v.programs {
		if ctx.Err() == nil {
			_, _ = fmt.Fprintf(prog.log, "%v\n", err) // a log takes everything
		}
		p.finish(prog, err, EndedPreparing)
	}
	return false
}

// preparing takes what is printed while an app is prepared. Most of the time everything is
// there already and nothing is.
type preparing struct {
	previews *Previews
	of       *preview
}

func (w preparing) Write(text []byte) (int, error) {
	for _, prog := range w.of.programs {
		w.previews.change(prog, func(s *ProgramState) { s.Phase = Preparing })
		_, _ = prog.log.Write(text) // a log takes everything
	}
	return len(text), nil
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
	p.finish(prog, err, EndedItself)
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
	env := shell.Environment()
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
	env = append(env, "BROWSER=none", "PORT="+strconv.Itoa(prog.port))
	for _, other := range v.programs {
		if other != prog {
			env = append(env, fmt.Sprintf("%s_PORT=%d", other.prefix(), other.port),
				fmt.Sprintf("%s_URL=http://localhost:%d", other.prefix(), other.port))
		}
	}
	return env, nil
}

// finish notes how a program ended, which is with err, and why when that is a command that has
// run to its end.
func (p *Previews) finish(prog *program, err error, why End) {
	exit, exited := errors.AsType[*exec.ExitError](err)
	p.change(prog, func(s *ProgramState) {
		s.Phase, s.Address, s.Framed = Ended, "", false
		switch {
		case errors.Is(err, errTime):
			s.End = EndedTime
		case errors.Is(err, errStopped):
			// Nobody sees it any more.
		case err == nil || errors.Is(err, exec.ErrWaitDelay):
			s.End, s.Code = why, new(0)
		case !exited:
			s.End = EndedNotStarted
			if why != EndedPreparing {
				_, _ = fmt.Fprintf(prog.log, "%v\n", err)
			}
		default:
			s.End, s.Code = why, new(exit.ExitCode())
		}
	})
	prog.log.Close()
}
