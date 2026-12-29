// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sync"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Sender is the send side of a live instance connection. Frames go out in the order in
// which they come, whoever they are from.
type Sender interface {
	// Send returns before the instance has the frame, so an instance that does not read holds
	// nobody up. When too much waits for it, its connection ends.
	Send(frame any) error
	// Deliver is for whoever works for this instance alone, and has more for it than may wait.
	// The frames are in the line when it returns, and written waits until the last of them is
	// with the instance.
	Deliver(frames ...any) (written func() error)
}

// mostWaiting is how many bytes wait for one instance that it was sent. A computer that is
// awake reads what arrives at once, and one that comes back gets all comments, so nothing is
// lost with them.
const mostWaiting = 8 << 20

var (
	errTooLarge = errors.New("the frame is larger than an instance reads")
	errUnread   = errors.New("the instance does not take what it is sent")
	errUntaken  = fmt.Errorf("the instance has not taken a frame within %s", writeTimeout)
)

// wsSender passes frames to a WebSocket connection, which takes one writer at a time.
type wsSender struct {
	conn *websocket.Conn
	ctx  context.Context // of the connection
	end  context.CancelCauseFunc

	mu      sync.Mutex
	waiting []outgoing
	size    int           // bytes of the frames from Send that are not written
	more    chan struct{} // has a value when there are frames to write
}

type outgoing struct {
	data    []byte
	counts  int             // the bytes that count as waiting
	written chan<- struct{} // closed then, or nil
}

// newSender returns the sender of a connection that lasts as long as ctx, which end ends.
func newSender(ctx context.Context, end context.CancelCauseFunc, conn *websocket.Conn) *wsSender {
	s := &wsSender{conn: conn, ctx: ctx, end: end, more: make(chan struct{}, 1)}
	go s.pass(ctx)
	return s
}

func (s *wsSender) Send(frame any) error {
	data, err := encoded(frame)
	if err != nil {
		return err
	}
	return s.put(outgoing{data: data, counts: len(data)})
}

func (s *wsSender) Deliver(frames ...any) func() error {
	written := make(chan struct{})
	for i, frame := range frames {
		data, err := encoded(frame)
		f := outgoing{data: data}
		if i == len(frames)-1 {
			f.written = written
		}
		if err == nil {
			err = s.put(f)
		}
		if err != nil {
			return func() error { return err }
		}
	}
	return func() error {
		select {
		case <-written:
			return nil
		case <-s.ctx.Done():
			return context.Cause(s.ctx)
		}
	}
}

func encoded(frame any) ([]byte, error) {
	data, err := json.Marshal(frame, jsonopt.Write)
	if err == nil && len(data) > LargestFrame {
		err = errTooLarge
	}
	return data, err
}

func (s *wsSender) put(f outgoing) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() == nil && s.size+f.counts > mostWaiting {
		s.end(errUnread)
	}
	if s.ctx.Err() != nil {
		return context.Cause(s.ctx)
	}
	s.waiting, s.size = append(s.waiting, f), s.size+f.counts
	select {
	case s.more <- struct{}{}:
	default: // it is told already
	}
	return nil
}

// pass writes what waits until the connection ends.
func (s *wsSender) pass(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.more:
		}
		s.mu.Lock()
		frames := s.waiting
		s.waiting = nil
		s.mu.Unlock()
		for _, f := range frames {
			if err := s.write(ctx, f); err != nil {
				s.end(err)
				return
			}
		}
	}
}

func (s *wsSender) write(ctx context.Context, f outgoing) error {
	ctx, cancel := context.WithTimeoutCause(ctx, writeTimeout, errUntaken)
	defer cancel()
	if err := s.conn.Write(ctx, websocket.MessageText, f.data); err != nil {
		return errors.Join(context.Cause(ctx), err)
	}
	if f.written != nil {
		close(f.written)
	}
	s.mu.Lock()
	s.size -= f.counts
	s.mu.Unlock()
	return nil
}
