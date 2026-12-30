// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"latere.ai/x/pkg/health"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/store/postgres"
)

var failStandsBy = failure.New(http.StatusServiceUnavailable, "server_stands_by",
	"This server is on standby. Try again in a moment.")

// Why a process stands by, beside [postgres.ErrAnother].
var (
	errStarts = errors.New("this process has just started")
	errEnds   = errors.New("this process ends")
	errAway   = errors.New("the database cannot be reached")
)

// A door passes requests on while this process serves, and otherwise says that it stands
// by.
type door struct {
	mu   sync.Mutex
	term *term // nil while the process stands by
	why  error // it does, nil while it serves
}

func newDoor() *door { return &door{why: errStarts} }

// withProbes adds what tells a proxy whether to send requests here. /healthz is the former
// name of /livez.
func (d *door) withProbes() http.Handler {
	mux := http.NewServeMux()
	probes := health.Handler(health.Options{Ready: d.ready})
	mux.Handle("GET /livez", probes)
	mux.Handle("GET /readyz", probes)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.URL.Path = "/livez"
		probes.ServeHTTP(w, r)
	})
	mux.Handle("/", d)
	return mux
}

func (d *door) ready(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.term != nil:
		return nil
	case errors.Is(d.why, errStarts), errors.Is(d.why, errEnds), errors.Is(d.why, postgres.ErrAnother):
		return d.why
	}
	return errAway // The cause can name the database, and anybody can ask here.
}

func (d *door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	t, why := d.term, d.why
	if t != nil {
		t.work.Add(1)
	}
	d.mu.Unlock()
	if t == nil {
		// The next connection may lead to the process that serves.
		w.Header().Set("Connection", "close")
		failStandsBy.AnswerStranger(w, withoutSecret(r), why)
		return
	}
	defer t.work.Done()
	t.answer(w, r)
}

func (d *door) open(t *term) {
	t.start()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.term, d.why = t, nil
}

// close has the process stand by. It returns when everything has ended that it did while it
// served.
func (d *door) close(ctx context.Context, why error) {
	if ctx.Err() != nil {
		why = errEnds
	}
	d.standBy(ctx, why).close(ctx)
}

// standBy says why the process does not serve, and returns the term that ends with it, if
// there is one. It is called again and again with the same, which the log says once.
func (d *door) standBy(ctx context.Context, why error) *term {
	d.mu.Lock()
	before, t := d.why, d.term
	d.why, d.term = why, nil
	d.mu.Unlock()
	switch {
	case before != nil && before.Error() == why.Error(), errors.Is(why, errEnds):
	case errors.Is(why, postgres.ErrAnother):
		slog.InfoContext(ctx, "this process stands by", "reason", why)
	default:
		slog.ErrorContext(ctx, "this process stands by", "reason", errAway, "error", why)
	}
	return t
}

const (
	// endsWithin is how long the requests have that are being answered when a process stops
	// to serve.
	endsWithin = 5 * time.Second
	// cutWithin is how long they have after that to notice that they are cut off.
	cutWithin = time.Second
)

// A builder returns the routes of the server. What goes on without an end behind them, such
// as a stream, ends with ctx.
type builder func(ctx context.Context) (http.Handler, error)

// A term is a time for which a process serves. What its routes have in memory goes with it:
// another process may serve before this one does again.
type term struct {
	routes http.Handler
	beside func(context.Context) // goes on while the process serves, can be nil
	open   context.Context       // for that, and for the requests without an end
	end    context.CancelFunc    // ends open
	last   context.Context       // ends with cut
	cut    context.CancelFunc    // ends every request
	work   sync.WaitGroup        // all that goes on
}

func begin(ctx context.Context, build builder, beside func(context.Context)) (*term, error) {
	open, end := context.WithCancel(ctx)
	routes, err := build(open)
	if err != nil {
		end()
		return nil, err
	}
	last, cut := context.WithCancel(context.WithoutCancel(ctx))
	return &term{routes: routes, beside: beside, open: open, end: end, last: last, cut: cut}, nil
}

func (t *term) start() {
	if t.beside != nil {
		t.work.Go(func() { t.beside(t.open) })
	}
}

func (t *term) answer(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(t.last, func() { //nolint:contextcheck // ctx follows the request, and this one the term
		cancel()
		// Writing to somebody who reads nothing does not end by itself. It fails for a
		// connection that is none of the HTTP server any more, which has ended before.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now())
	})()
	t.routes.ServeHTTP(w, r.WithContext(ctx))
}

// close ends the streams and the connections of the computers at once, and gives the other
// requests a moment.
func (t *term) close(ctx context.Context) {
	defer t.cut()
	t.end()
	done := make(chan struct{})
	go func() {
		t.work.Wait()
		close(done)
	}()
	select {
	case <-done:
		return
	case <-time.After(endsWithin):
	}
	t.cut()
	select {
	case <-done:
	case <-time.After(cutWithin):
		slog.ErrorContext(ctx, "something goes on although this process serves no more")
	}
}

// until ends the requests of a route with ctx. The HTTP server does not know of a
// connection that a WebSocket has taken over, and would leave it open.
func until(ctx context.Context, route http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		own, cancel := context.WithCancel(r.Context())
		defer cancel()
		defer context.AfterFunc(ctx, cancel)()
		route.ServeHTTP(w, r.WithContext(own)) //nolint:contextcheck // it follows the request and ctx
	})
}
