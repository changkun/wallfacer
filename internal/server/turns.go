// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"latere.ai/x/pkg/otel"
)

// turns has one of several processes serve at a time, see [postgres.Turns].
type turns interface {
	Take(ctx context.Context, standsBy func(why error)) error
	Keep(ctx context.Context) (why error)
	GiveBack(ctx context.Context)
}

// serve answers at the address of srv until ctx ends. The routes are there while it is the
// turn of this process. Without turns it always is: what is in the memory of this process,
// nobody else can serve. beside goes on for as long as the process serves, and can be nil.
func serve(ctx context.Context, srv *http.Server, turns turns, build builder, beside func(context.Context)) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	prepare := func() (*term, error) { return begin(ctx, build, beside) }
	// Before all else, so that a process that cannot serve takes the turn from nobody.
	first, err := prepare()
	if err != nil {
		return err
	}
	d := newDoor()
	work := func() error { return d.takeTurns(ctx, turns, first, prepare) }
	if turns == nil {
		d.open(first)
		work = func() error {
			<-ctx.Done()
			d.close(ctx, nil)
			return nil
		}
	}
	srv.Handler = d.withProbes()
	ended := make(chan error, 1)
	// The HTTP server calls it once it has the address. A process that cannot get it does
	// not ask for the turn either.
	srv.BaseContext = func(net.Listener) context.Context {
		go func() {
			ended <- work()
			stop()
		}()
		return context.WithoutCancel(ctx)
	}
	return otel.RunServer(ctx, srv, 10*time.Second, func(ctx context.Context) error {
		select {
		case err := <-ended:
			return err
		case <-ctx.Done(): // nothing has begun, because the address was taken at the same moment
			return ctx.Err()
		}
	})
}

// takeTurns serves whenever it is the turn of this process, until ctx ends. next is the
// first term, and prepare returns those after it.
func (d *door) takeTurns(ctx context.Context, turns turns, next *term, prepare func() (*term, error)) error {
	// Take fails when ctx ends, and only then.
	for turns.Take(ctx, func(why error) { d.standBy(ctx, why) }) == nil {
		slog.InfoContext(ctx, "this process serves now")
		d.open(next)
		d.close(ctx, turns.Keep(ctx))
		turns.GiveBack(ctx)
		if ctx.Err() != nil {
			break
		}
		var err error
		if next, err = prepare(); err != nil {
			return err
		}
	}
	next.close(ctx)
	return nil //nolint:nilerr // to be told to stop is no failure
}
