// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// given are the turns of a process as the test gives them.
type given struct {
	asks chan error    // nil when it is its turn, and why it is not otherwise
	ends chan error    // why its turn is over
	back chan struct{} // it has given one back
}

func newGiven() *given {
	return &given{make(chan error), make(chan error), make(chan struct{}, 10)}
}

func (g *given) Take(ctx context.Context, standsBy func(error)) error {
	for {
		select {
		case why := <-g.asks:
			if why == nil {
				return nil
			}
			standsBy(why)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (g *given) Keep(ctx context.Context) error {
	select {
	case why := <-g.ends:
		return why
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *given) GiveBack(context.Context) { g.back <- struct{}{} }

// isBack waits until the process has given its turn back.
func (g *given) isBack(t *testing.T) {
	t.Helper()
	select {
	case <-g.back:
	case <-time.After(20 * time.Second):
		t.Fatal("the turn is not given back")
	}
}

// A running is a process of `wallfacer web`.
type running struct {
	t    *testing.T
	url  string
	stop context.CancelFunc
	done chan error
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

func run(t *testing.T, addr string, turns turns, build builder) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{t: t, url: "http://" + addr, stop: cancel, done: make(chan error, 1)}
	go func() {
		r.done <- serve(ctx, &http.Server{Addr: addr}, turns, build, nil)
		close(r.done)
	}()
	t.Cleanup(func() { cancel(); <-r.done })
	waittest.For(t, 10*time.Second, func() bool {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
	return r
}

// ask opens a connection for each request, as whoever comes anew does.
func (r *running) ask(method, path string) answer {
	r.t.Helper()
	req := request(r.t, method, r.url+path, nil)
	req.Close = true
	return send(r.t, http.DefaultClient, req)
}

// ready waits until /readyz answers with a status and a text.
func (r *running) ready(status int, text string) {
	r.t.Helper()
	var got answer
	waittest.For(r.t, 20*time.Second, func() bool {
		got = r.ask("GET", "/readyz")
		return got.status == status && strings.Contains(string(got.body), text)
	})
}

// Whoever stands by is alive, not ready, and says so at every other address. What is wrong
// with the database is for the log alone.
func TestServe_StandsByUntilItIsItsTurn(t *testing.T) {
	addr, g := freeAddress(t), newGiven()
	r := run(t, addr, g, worldAt(t, addr, inMemory()).routes)
	standsBy := func(why string) {
		t.Helper()
		r.ready(http.StatusServiceUnavailable, why)
		for _, path := range []string{"/livez", "/healthz"} {
			r.ask("GET", path).ok()
		}
		for _, path := range []string{"/", "/version", "/api/signin", "/api/live", "/api/coordination/ws", "/nothing"} {
			got := r.ask("GET", path)
			got.refused(http.StatusServiceUnavailable, "server_stands_by")
			if strings.Contains(string(got.body), "10.0.0.7") {
				t.Errorf("GET %s tells everybody where the database is: %s", path, got.body)
			}
		}
		r.ask("POST", "/api/signout").refused(http.StatusServiceUnavailable, "server_stands_by")
	}
	standsBy("this process has just started")
	g.asks <- postgres.ErrAnother
	standsBy("another process serves")
	g.asks <- errors.New("dial tcp 10.0.0.7:5432: connection refused")
	standsBy("the database cannot be reached\n")

	g.asks <- nil
	r.ready(http.StatusOK, "ok")
	if got := r.ask("GET", "/version").ok(); !strings.Contains(string(got.body), "v1.2.3") {
		t.Errorf("the version is %s", got.body)
	}
	r.ask("GET", "/api/signin").ok()

	g.ends <- postgres.ErrAnother
	g.isBack(t)
	standsBy("another process serves")
	g.asks <- nil
	r.ready(http.StatusOK, "ok")
}

// All that goes on over a connection ends when the process stops serving, and nothing of it
// is there when it does so again. The computer comes back with the token that it has.
func TestServe_EndsWhatGoesOn(t *testing.T) {
	addr, g := freeAddress(t), newGiven()
	w := worldAt(t, addr, inMemory())
	r := run(t, addr, g, w.routes)
	g.asks <- nil
	r.ready(http.StatusOK, "")
	ada, bob, org := w.found(t)
	laptop := w.join(t, bob, org)
	open := laptop.connect()
	view := ada.watch(org)
	view.people("ada bob*")
	//nolint:bodyclose // Dial closes the body itself and hands back one that is safe to drop
	page, _, err := websocket.Dial(t.Context(), "ws://"+addr+"/api/live",
		&websocket.DialOptions{HTTPClient: &ada.Client, HTTPHeader: http.Header{"Origin": {w.url}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = page.CloseNow() }()

	before := time.Now()
	g.ends <- postgres.ErrAnother
	// The page can hear that the computer is gone before its own stream ends.
	for goesOn := true; goesOn; {
		_, _, goesOn = view.next()
	}
	if ev, err := open.read(); err == nil {
		t.Errorf("the computer is still connected and gets %+v", ev)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, _, err := page.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("the page is still connected: %v", err)
	}
	g.isBack(t)
	if took := time.Since(before); took >= endsWithin {
		t.Errorf("the turn was given back after %v, when the requests were cut off", took)
	}

	g.asks <- nil
	r.ready(http.StatusOK, "")
	again := ada.watch(org)
	again.people("ada bob")
	laptop.connect()
	again.people("ada bob*")
}

// A server that is told to stop gives its turn back at once, and one that stands by just
// ends.
func TestServe_Stops(t *testing.T) {
	for name, serves := range map[string]bool{"while it serves": true, "while it stands by": false} {
		t.Run(name, func(t *testing.T) {
			addr, g := freeAddress(t), newGiven()
			w := worldAt(t, addr, inMemory())
			r := run(t, addr, g, w.routes)
			if serves {
				g.asks <- nil
				r.ready(http.StatusOK, "")
				ada, _, org := w.found(t)
				ada.watch(org)
				w.join(t, ada, org).connect()
			}
			r.stop()
			if err := <-r.done; err != nil {
				t.Errorf("it ends with %v", err)
			}
			if got := len(g.back) == 1; got != serves {
				t.Errorf("a turn was given back: %v", got)
			}
		})
	}
}

// Without turns there is nobody else, so the first request is answered.
func TestServe_AloneServesAtOnce(t *testing.T) {
	addr := freeAddress(t)
	r := run(t, addr, nil, worldAt(t, addr, inMemory()).routes)
	r.ask("GET", "/readyz").ok()
	r.ask("GET", "/api/signin").ok()
	r.stop()
	if err := <-r.done; err != nil {
		t.Errorf("it ends with %v", err)
	}
}

// A process that cannot serve must not ask for the turn: it would take it from one that can.
func TestServe_WhoCannotServeAsksForNothing(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	broken := errors.New("the settings do not fit")
	fine := func(context.Context) (http.Handler, error) { return http.NotFoundHandler(), nil }
	for name, tt := range map[string]struct {
		addr  string
		build builder
		want  error
	}{
		"without its address": {taken.Addr().String(), fine, nil},
		"with wrong settings": {"127.0.0.1:0", func(context.Context) (http.Handler, error) { return nil, broken }, broken},
	} {
		// It would wait for the end of the test if it was asked.
		err := serve(t.Context(), &http.Server{Addr: tt.addr}, newGiven(), tt.build, nil)
		if err == nil || tt.want != nil && !errors.Is(err, tt.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestServe_EndsWhenItCannotServeAgain(t *testing.T) {
	broken, times := errors.New("the pages are gone"), 0
	g := newGiven()
	r := run(t, freeAddress(t), g, func(context.Context) (http.Handler, error) {
		if times++; times == 2 {
			return nil, broken
		}
		return http.NotFoundHandler(), nil
	})
	g.asks <- nil
	g.ends <- postgres.ErrAnother
	if err := <-r.done; !errors.Is(err, broken) {
		t.Errorf("it ends with %v", err)
	}
}

// pipes are connections without a network, for the tests in which time passes.
type pipes chan net.Conn

func (p pipes) Accept() (net.Conn, error) {
	conn, open := <-p
	if !open {
		return nil, net.ErrClosed
	}
	return conn, nil
}
func (p pipes) Close() error   { close(p); return nil } // once, by the HTTP server
func (p pipes) Addr() net.Addr { return &net.UnixAddr{} }

// A request that is being answered has a moment to end. One that waits for something, or
// for a client that reads nothing, is cut off after that.
func TestDoor_CutsOffWhatTakesTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, ended := make(chan string, 3), make(chan string, 3)
		routes := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started <- r.URL.Path
			defer func() { ended <- r.URL.Path }()
			switch r.URL.Path {
			case "/short":
				time.Sleep(endsWithin / 2)
				_, _ = io.WriteString(w, "all of it")
			case "/waits":
				<-r.Context().Done()
			case "/unread":
				for _, err := w.Write(make([]byte, 1<<16)); err == nil; {
					_, err = w.Write(make([]byte, 1<<16))
				}
			}
		})
		term, err := begin(t.Context(), func(context.Context) (http.Handler, error) { return routes, nil }, nil)
		if err != nil {
			t.Fatal(err)
		}
		d := newDoor()
		d.open(term)
		conns := make(pipes)
		srv := &http.Server{Handler: d.withProbes()}
		go func() { _ = srv.Serve(conns) }()
		var short net.Conn
		for _, path := range []string{"/short", "/waits", "/unread"} {
			ours, theirs := net.Pipe()
			defer func() { _ = ours.Close() }()
			conns <- theirs
			if _, err := io.WriteString(ours, "GET "+path+" HTTP/1.1\r\nHost: a\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			<-started
			if path == "/short" {
				short = ours
			}
		}
		got := make(chan string, 1)
		go func() {
			text := make([]byte, 1<<12)
			n, _ := short.Read(text)
			got <- string(text[:n])
		}()

		begun := time.Now()
		d.close(t.Context(), postgres.ErrAnother)
		if took := time.Since(begun); took != endsWithin {
			t.Errorf("it took %v, want %v", took, endsWithin)
		}
		if text := <-got; !strings.HasSuffix(text, "all of it") {
			t.Errorf("a request that was nearly done got %q", text)
		}
		for range 3 {
			<-ended
		}
		_ = srv.Close()
	})
}

// Two processes at one database, over all of it: a computer and a page go to the one that
// serves, whichever it is.
func TestServe_TwoAtOneDatabase(t *testing.T) {
	dsn := postgrestest.URL(t)
	t.Setenv("WALLFACER_DATABASE_URL", dsn)
	t.Setenv("WALLFACER_DATABASE_POOL_URL", postgrestest.Pooled(t, dsn))
	company := (*world)(nil)
	start := func() (*world, *running) {
		t.Helper()
		kept, err := openStorage(t.Context(), slog.New(slog.DiscardHandler), true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(kept.close)
		addr := freeAddress(t)
		w := worldAt(t, addr, kept)
		if company != nil {
			w.company = company.company
		}
		return w, run(t, addr, kept.turns, w.routes)
	}
	w, first := start()
	company = w
	first.ready(http.StatusOK, "")
	ada, bob, org := w.found(t)
	laptop := w.join(t, bob, org)
	open := laptop.connect()
	open.comment("one")
	open.says(bob.me().ID, "one")

	next, second := start()
	second.ready(http.StatusOK, "")
	first.ready(http.StatusServiceUnavailable, "another process serves")
	if ev, err := open.read(); err == nil {
		t.Errorf("the computer is still at the first one and gets %+v", ev)
	}
	first.ask("GET", "/api/signin").refused(http.StatusServiceUnavailable, "server_stands_by")
	laptop.base, ada.base = next.url, next.url
	if ev := laptop.connect(); ev == nil {
		t.Error("the computer cannot connect to the second one")
	}

	second.stop()
	if err := <-second.done; err != nil {
		t.Error(err)
	}
	first.ready(http.StatusOK, "")
	view := w.arrive(t, "ada").watch(org)
	view.people("ada bob")
	laptop.base = w.url
	laptop.connect()
	view.people("ada bob*")
}
