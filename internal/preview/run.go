// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/place"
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
		p.changed.Ring()
	}
}

// takePorts gives each program a port that nobody uses, the one that it had where it is
// free again. One that gets 0 has to choose itself.
func (p *Previews) takePorts(ctx context.Context, v, before *preview) {
	had := map[string]int{}
	if before != nil {
		for _, prog := range before.programs {
			had[prog.Name] = prog.port
		}
	}
	wanted := make([]int, len(v.programs))
	for i, prog := range v.programs {
		wanted[i] = had[prog.Name]
	}
	ports := p.in.FreePorts(ctx, wanted)
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, prog := range v.programs {
		prog.port = ports[i]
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
	line := strings.ReplaceAll(prog.Start, PortWord, strconv.Itoa(prog.port))
	err := p.in.Serve(ctx, place.Program{
		Line: line, Folder: prog.Folder, Copy: prog.root, Within: prog.Within, Variables: prog.Variables, Env: v.environment(prog),
	}, func() { _, _ = fmt.Fprintf(prog.log, "$ %s\n", line) }, prog.out) // a log takes everything
	enough()
	search.Wait()
	p.finish(prog, err, EndedItself)
}

// environment returns the variables that say where the programs of a preview are.
func (v *preview) environment(prog *program) map[string]string {
	env := map[string]string{"BROWSER": "none", "PORT": strconv.Itoa(prog.port)}
	for _, other := range v.programs {
		if other != prog {
			env[other.prefix()+"_PORT"] = strconv.Itoa(other.port)
			env[other.prefix()+"_URL"] = fmt.Sprintf("http://localhost:%d", other.port)
		}
	}
	return env
}

// finish notes how a program ended, which is with err, and why when that is a command that has
// run to its end.
func (p *Previews) finish(prog *program, err error, why End) {
	exit, exited := errors.AsType[*place.Exited](err)
	p.change(prog, func(s *ProgramState) {
		s.Phase, s.Address, s.Framed = Ended, "", false
		switch {
		case errors.Is(err, errTime):
			s.End = EndedTime
		case errors.Is(err, errStopped):
			// Nobody sees it any more.
		case err == nil:
			s.End, s.Code = why, new(0)
		case !exited:
			s.End = EndedNotStarted
			if why != EndedPreparing {
				_, _ = fmt.Fprintf(prog.log, "%v\n", err)
			}
		default:
			s.End, s.Code = why, new(exit.Code)
		}
	})
	prog.log.Close()
}
