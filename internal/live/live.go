// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package live carries all streams that a page follows over one WebSocket.
//
// Over HTTP/1.1 a browser opens at most six connections to a server, for all of
// its tabs together, and a stream holds one for as long as it is open. A few tabs
// use them up, and from then on every request of every tab waits forever. A
// WebSocket is not counted among the six.
package live

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const (
	// maxStreams is far above what a page follows at once.
	maxStreams = 64
	// pieceSize is how much of an answer is held back until its handler flushes.
	pieceSize = 32 << 10
	// writeTimeout ends a connection whose page takes nothing any more.
	writeTimeout = 20 * time.Second
	// requestLimit is the length of a request, which has the address of the
	// stream. It is the limit of the server for the head of a request.
	requestLimit = http.DefaultMaxHeaderBytes
	// numberSize is the length of the number before each piece of an answer.
	numberSize = 4
)

// request is what a page asks for: to begin stream Open with the answer to
// GET Path, or to end stream Close.
type request struct {
	Open  uint32 `json:"open"`
	Path  string `json:"path"`
	Close uint32 `json:"close"`
}

// note is what the server says beside the answers themselves. The first note
// of a stream has the status of its answer, the last one has Ended. A note about
// no stream says that the connection still stands.
type note struct {
	Stream uint32 `json:"stream,omitzero"`
	Status int    `json:"status,omitzero"`
	Ended  bool   `json:"ended,omitzero"`
}

// Over returns the route that a page opens the connection at. ours reports whether a
// request comes from a page of this server, because browsers let any page open a
// WebSocket to any server.
//
// The page sends a request for each stream, whose number it chooses. The answer is
// the one that routes gives to the same request made by itself, so each route goes on
// to check who may read it, and each stream can still be read without this. Who asks
// is settled when the connection opens, as it is for a stream of its own.
//
// The answer comes back in binary messages: the number of the stream in four bytes,
// the highest first, then a piece of the answer. All else is a note.
func Over(routes http.Handler, ours func(*http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ours(r) {
			failure.ForeignOrigin.Answer(w, r, nil)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true, // ours has done it.
		})
		if err != nil {
			// Accept has answered the request.
			slog.Debug("live: no WebSocket", "error", err)
			return
		}
		conn.SetReadLimit(requestLimit)
		ctx, cancel := context.WithCancel(r.Context())
		c := &connection{conn: conn, ctx: ctx, cancel: cancel, opened: r, routes: routes, streams: map[uint32]context.CancelFunc{}}
		c.answers.Go(c.beat)
		c.listen(ctx)
		cancel()
		c.answers.Wait()
		_ = conn.CloseNow() // The page has gone, or is told by listen.
	}
}

// connection is the connection of one page.
type connection struct {
	conn   *websocket.Conn
	ctx    context.Context // ends with the connection
	cancel context.CancelFunc
	opened *http.Request // the request that began it
	routes http.Handler

	answers sync.WaitGroup
	mu      sync.Mutex
	streams map[uint32]context.CancelFunc
}

// listen takes the requests of the page until the connection ends.
func (c *connection) listen(ctx context.Context) {
	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}
		var asked request
		if err := json.Unmarshal(data, &asked, jsonopt.Read); err != nil {
			_ = c.conn.Close(websocket.StatusUnsupportedData, "not a request")
			return
		}
		if asked.Close != 0 {
			c.end(asked.Close)
			continue
		}
		if err := c.begin(ctx, asked.Open, asked.Path); err != nil {
			_ = c.conn.Close(websocket.StatusPolicyViolation, err.Error())
			return
		}
	}
}

// begin answers a request for a stream. An error is one of the page's program,
// which no answer would help.
func (c *connection) begin(ctx context.Context, number uint32, path string) error {
	target, err := url.ParseRequestURI(path)
	if err != nil || target.IsAbs() || !strings.HasPrefix(target.Path, "/api/") {
		return errors.New("the address is none of the API")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, taken := c.streams[number]; taken || number == 0 {
		return fmt.Errorf("the number %d is not free", number)
	}
	if len(c.streams) == maxStreams {
		return fmt.Errorf("more than %d streams", maxStreams)
	}
	ctx, cancel := context.WithCancel(ctx)
	c.streams[number] = cancel
	c.answers.Go(func() {
		defer c.end(number)
		c.serve(number, c.requestFor(ctx, target))
	})
	return nil
}

// end stops a stream. The handler behind it sees that its request is over.
func (c *connection) end(number uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cancel, open := c.streams[number]; open {
		cancel()
		delete(c.streams, number)
	}
}

// requestFor returns the request as the page would have made it by itself. Who
// asks is in the context and the headers of the one that opened the connection.
func (c *connection) requestFor(ctx context.Context, target *url.URL) *http.Request {
	r := c.opened.Clone(ctx)
	r.URL, r.RequestURI, r.Pattern, r.Body = target, target.RequestURI(), "", http.NoBody
	r.Form, r.PostForm = nil, nil
	for name := range r.Header {
		if name == "Connection" || name == "Upgrade" || strings.HasPrefix(name, "Sec-Websocket-") {
			delete(r.Header, name)
		}
	}
	return r
}

// serve runs the handler of r and sends what it writes. Like the server does
// for a request of its own, it lets a panic end only this one.
//
//nolint:contextcheck // a ResponseWriter has no context; its writes end with the connection
func (c *connection) serve(number uint32, r *http.Request) {
	w := &answer{to: c, number: number, header: http.Header{}}
	defer func() {
		p := recover()
		if err, _ := p.(error); p != nil && !errors.Is(err, http.ErrAbortHandler) {
			slog.Error("live: the handler panicked", "path", r.URL.Path, "panic", p)
		}
		w.Flush()
		c.say(note{Stream: number, Ended: true})
	}()
	c.routes.ServeHTTP(w, r)
}

// beat sends a note now and then, so that a page can tell a connection where
// nothing happens from one that is dead.
func (c *connection) beat() {
	tick := time.NewTicker(constants.SSEKeepaliveInterval)
	defer tick.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-tick.C:
			c.say(note{})
		}
	}
}

func (c *connection) say(n note) {
	data, err := json.Marshal(n, jsonopt.Answer)
	if err != nil {
		panic(err) // It has numbers and a truth value only.
	}
	_ = c.send(websocket.MessageText, data) // send has ended the connection.
}

// send writes one message. A page that does not take it in time has gone, and
// with it all of its streams.
func (c *connection) send(kind websocket.MessageType, data []byte) error {
	ctx, cancel := context.WithTimeout(c.ctx, writeTimeout)
	defer cancel()
	err := c.conn.Write(ctx, kind, data)
	if err != nil {
		c.cancel()
	}
	return err
}

// answer is the http.ResponseWriter of one stream.
type answer struct {
	to     *connection
	number uint32
	header http.Header
	begun  bool
	piece  []byte // begins with the number
}

func (w *answer) Header() http.Header { return w.header }

func (w *answer) WriteHeader(status int) {
	if w.begun {
		return
	}
	w.begun = true
	w.to.say(note{Stream: w.number, Status: status})
}

func (w *answer) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if len(w.piece) == 0 {
		w.piece = binary.BigEndian.AppendUint32(w.piece, w.number)
	}
	w.piece = append(w.piece, data...)
	if len(w.piece) < pieceSize {
		return len(data), nil
	}
	return len(data), w.sendPiece()
}

// Flush sends what the handler has written until now. The next write tells the
// handler when the page has gone.
func (w *answer) Flush() {
	w.WriteHeader(http.StatusOK)
	_ = w.sendPiece()
}

func (w *answer) sendPiece() error {
	if len(w.piece) <= numberSize {
		return w.to.ctx.Err()
	}
	err := w.to.send(websocket.MessageBinary, w.piece)
	w.piece = w.piece[:0]
	return err
}
