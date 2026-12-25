// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const (
	// maxLiveStreams is far above what a page follows at once.
	maxLiveStreams = 64
	// livePiece is how much of an answer is held back until its handler flushes.
	livePiece = 32 << 10
	// liveWriteTimeout ends a connection whose page takes nothing any more.
	liveWriteTimeout = 20 * time.Second
	// liveRequestLimit is the length of a request, which has the address of the
	// stream. It is the limit of the server for the head of a request.
	liveRequestLimit = http.DefaultMaxHeaderBytes
	// liveNumberSize is the length of the number before each piece of an answer.
	liveNumberSize = 4
)

// liveRequest is what a page asks for: to begin stream Open with the answer to
// GET Path, or to end stream Close.
type liveRequest struct {
	Open  uint32 `json:"open"`
	Path  string `json:"path"`
	Close uint32 `json:"close"`
}

// liveNote is what the server says beside the answers themselves. The first note
// of a stream has the status of its answer, the last one has Ended. A note about
// no stream says that the connection still stands.
type liveNote struct {
	Stream uint32 `json:"stream,omitzero"`
	Status int    `json:"status,omitzero"`
	Ended  bool   `json:"ended,omitzero"`
}

// OpenLive carries all streams that a page follows over one WebSocket.
//
// Over HTTP/1.1 a browser opens at most six connections to a server, for all of
// its tabs together, and a stream holds one for as long as it is open. A few tabs
// use them up, and from then on every request of every tab waits forever. A
// WebSocket is not counted among the six.
//
// The page sends a liveRequest for each stream, whose number it chooses. The
// answer is the one that routes gives to the same request made by itself, so
// each route goes on to check who may read it, and each stream can still be read
// without this. Who asks is settled when the connection opens, as it is for a
// stream of its own.
//
// The answer comes back in binary messages: the number of the stream in four
// bytes, the highest first, then a piece of the answer. All else is a liveNote.
func OpenLive(routes http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Browsers let any page open a WebSocket to any server.
		if !SameHostOrigin(r.Header.Get("Origin"), r.Host) {
			fail(w, r, failForeignOrigin, nil)
			return
		}
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true, // SameHostOrigin has done it.
		})
		if err != nil {
			// Accept has answered the request.
			logger.Handler.Debug("live: no WebSocket", "error", err)
			return
		}
		conn.SetReadLimit(liveRequestLimit)
		ctx, cancel := context.WithCancel(r.Context())
		l := &liveConnection{conn: conn, ctx: ctx, cancel: cancel, request: r, routes: routes, streams: map[uint32]context.CancelFunc{}}
		l.answers.Go(l.beat)
		l.listen(ctx)
		cancel()
		l.answers.Wait()
		_ = conn.CloseNow() // The page has gone, or is told by listen.
	}
}

// liveConnection is the connection of one page.
type liveConnection struct {
	conn    *websocket.Conn
	ctx     context.Context // ends with the connection
	cancel  context.CancelFunc
	request *http.Request // the one that opened the connection
	routes  http.Handler

	answers sync.WaitGroup
	mu      sync.Mutex
	streams map[uint32]context.CancelFunc
}

// listen takes the requests of the page until the connection ends.
func (l *liveConnection) listen(ctx context.Context) {
	for {
		_, data, err := l.conn.Read(ctx)
		if err != nil {
			return
		}
		var asked liveRequest
		if err := json.Unmarshal(data, &asked, jsonopt.Read); err != nil {
			_ = l.conn.Close(websocket.StatusUnsupportedData, "not a request")
			return
		}
		if asked.Close != 0 {
			l.end(asked.Close)
			continue
		}
		if err := l.begin(ctx, asked.Open, asked.Path); err != nil {
			_ = l.conn.Close(websocket.StatusPolicyViolation, err.Error())
			return
		}
	}
}

// begin answers a request for a stream. An error is one of the page's program,
// which no answer would help.
func (l *liveConnection) begin(ctx context.Context, number uint32, path string) error {
	target, err := url.ParseRequestURI(path)
	if err != nil || target.IsAbs() || !strings.HasPrefix(target.Path, "/api/") {
		return errors.New("the address is none of the API")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, taken := l.streams[number]; taken || number == 0 {
		return fmt.Errorf("the number %d is not free", number)
	}
	if len(l.streams) == maxLiveStreams {
		return fmt.Errorf("more than %d streams", maxLiveStreams)
	}
	ctx, cancel := context.WithCancel(ctx)
	l.streams[number] = cancel
	l.answers.Go(func() {
		defer l.end(number)
		l.answer(number, l.requestFor(ctx, target))
	})
	return nil
}

// end stops a stream. The handler behind it sees that its request is over.
func (l *liveConnection) end(number uint32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if cancel, open := l.streams[number]; open {
		cancel()
		delete(l.streams, number)
	}
}

// requestFor returns the request as the page would have made it by itself. Who
// asks is in the context and the headers of the one that opened the connection.
func (l *liveConnection) requestFor(ctx context.Context, target *url.URL) *http.Request {
	r := l.request.Clone(ctx)
	r.URL, r.RequestURI, r.Pattern, r.Body = target, target.RequestURI(), "", http.NoBody
	r.Form, r.PostForm = nil, nil
	for name := range r.Header {
		if name == "Connection" || name == "Upgrade" || strings.HasPrefix(name, "Sec-Websocket-") {
			delete(r.Header, name)
		}
	}
	return r
}

// answer runs the handler of r and sends what it writes. Like the server does
// for a request of its own, it lets a panic end only this one.
//
//nolint:contextcheck // a ResponseWriter has no context; its writes end with the connection
func (l *liveConnection) answer(number uint32, r *http.Request) {
	w := &liveAnswer{to: l, number: number, header: http.Header{}}
	defer func() {
		p := recover()
		if err, _ := p.(error); p != nil && !errors.Is(err, http.ErrAbortHandler) {
			logger.Handler.Error("live: the handler panicked", "path", r.URL.Path, "panic", p)
		}
		w.Flush()
		l.say(liveNote{Stream: number, Ended: true})
	}()
	l.routes.ServeHTTP(w, r)
}

// beat sends a note now and then, so that a page can tell a connection where
// nothing happens from one that is dead.
func (l *liveConnection) beat() {
	tick := time.NewTicker(constants.SSEKeepaliveInterval)
	defer tick.Stop()
	for {
		select {
		case <-l.ctx.Done():
			return
		case <-tick.C:
			l.say(liveNote{})
		}
	}
}

func (l *liveConnection) say(note liveNote) {
	data, err := json.Marshal(note, jsonopt.Write)
	if err != nil {
		panic(err) // It has numbers and a truth value only.
	}
	_ = l.send(websocket.MessageText, data) // send has ended the connection.
}

// send writes one message. A page that does not take it in time has gone, and
// with it all of its streams.
func (l *liveConnection) send(kind websocket.MessageType, data []byte) error {
	ctx, cancel := context.WithTimeout(l.ctx, liveWriteTimeout)
	defer cancel()
	err := l.conn.Write(ctx, kind, data)
	if err != nil {
		l.cancel()
	}
	return err
}

// liveAnswer is the http.ResponseWriter of one stream.
type liveAnswer struct {
	to     *liveConnection
	number uint32
	header http.Header
	begun  bool
	piece  []byte // begins with the number
}

func (w *liveAnswer) Header() http.Header { return w.header }

func (w *liveAnswer) WriteHeader(status int) {
	if w.begun {
		return
	}
	w.begun = true
	w.to.say(liveNote{Stream: w.number, Status: status})
}

func (w *liveAnswer) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if len(w.piece) == 0 {
		w.piece = binary.BigEndian.AppendUint32(w.piece, w.number)
	}
	w.piece = append(w.piece, data...)
	if len(w.piece) < livePiece {
		return len(data), nil
	}
	return len(data), w.sendPiece()
}

// Flush sends what the handler has written until now. The next write tells the
// handler when the page has gone.
func (w *liveAnswer) Flush() {
	w.WriteHeader(http.StatusOK)
	_ = w.sendPiece()
}

func (w *liveAnswer) sendPiece() error {
	if len(w.piece) <= liveNumberSize {
		return w.to.ctx.Err()
	}
	err := w.to.send(websocket.MessageBinary, w.piece)
	w.piece = w.piece[:0]
	return err
}
