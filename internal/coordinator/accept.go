// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/speccomment"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Timing for the accept-side connection. The client pings every pingInterval;
// the coordinator drops a peer that fails to answer a ping within
// livenessTimeout (the parent's 60 s liveness window). A connection that does
// not send its manifest within handshakeTimeout is closed.
const (
	handshakeTimeout = 10 * time.Second
	pingInterval     = 20 * time.Second
	livenessTimeout  = 60 * time.Second
)

// LargestFrame is how much either side reads as one frame. It is more than a workspace with
// MostSharedTasks needs. A larger one ends the connection.
const LargestFrame = 1 << 20

// Coordinator is the accept side of the coordination plane: the part of
// `wallfacer web` that terminates the outbound WebSocket each signed-in, opted-in local instance
// dials. It validates the principal, registers the instance's manifest, and
// keeps the connection live; capability code (presence, projection, remote
// control, comments) reads the registry it feeds. It holds no task or content
// data.
type Coordinator struct {
	reg      *Registry
	log      *slog.Logger
	comments *CommentService // nil until SetCommentService; the spec-comment capability
}

// NewCoordinator returns a Coordinator feeding the given registry.
func NewCoordinator(reg *Registry) *Coordinator {
	return &Coordinator{reg: reg, log: slog.Default()}
}

// SetCommentService attaches the spec-comment capability so the coordinator
// dispatches FrameSpecComment ops and syncs threads on connect. Without it,
// comment frames are ignored (forward-compatible).
func (c *Coordinator) SetCommentService(s *CommentService) { c.comments = s }

// HandleWS is the GET /api/coordination/ws handler. It must run behind the
// server's auth path: the principal is read from the validated request context
// (never from the manifest body), so a failed validation never reaches here.
func (c *Coordinator) HandleWS(w http.ResponseWriter, r *http.Request) {
	ident, ok := auth.PrincipalFromContext(r.Context())
	if !ok || ident == nil || ident.Sub == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	c.Serve(w, r, Peer{Sub: ident.Sub, OrgID: ident.OrgID})
}

// A Peer is whom an instance connects for.
type Peer struct {
	Principal
	// Still reports whether the instance may stay connected. It is asked before
	// each change that the instance sends and at each ping, because a connection
	// outlives the check it began with: somebody who was removed from an
	// organization changes nothing any more, and hears of it for one ping
	// interval at most. Without it the peer stays until the connection ends.
	Still func(ctx context.Context) bool
	// Seat is its place among the members of its organization. Without it, what the
	// instance shows of its work is ignored.
	Seat Seat
}

// A Seat is the place of an instance that is connected.
type Seat interface {
	// Reach gives the way to the instance, before anything comes from it.
	Reach(send func(frame any) error)
	// Reads takes the repositories that its person can read, at first and after each change.
	Reads(repositories []string)
	// Show takes what the instance shows of one of its workspaces.
	Show(SharedWork)
	// Took takes what became of a remark that was sent to it.
	Took(RemarkTaken)
}

func (p Peer) still(ctx context.Context) bool { return p.Still == nil || p.Still(ctx) }

// Serve connects the instance that sent r, for a peer that the caller has
// checked.
func (c *Coordinator) Serve(w http.ResponseWriter, r *http.Request, p Peer) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// The dialer is a programmatic wallfacer instance authenticated by its
		// bearer JWT, not a browser, so there is no Origin to check (this is not
		// a CSRF surface). Auth is the JWT validated upstream of this handler.
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}

	conn.SetReadLimit(LargestFrame)

	connCtx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c.serve(connCtx, cancel, conn, p)
}

// serve runs one connection: read the manifest, register, then pump frames
// until the socket closes or the peer goes silent.
func (c *Coordinator) serve(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, p Peer) {
	m, err := c.readManifest(ctx, conn)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "manifest required")
		return
	}

	sender := &wsSender{conn: conn, ctx: ctx}
	inst := Instance{Principal: p.Principal, Manifest: m, Conn: sender}
	reg := c.reg.Join(inst)
	defer c.reg.LeaveRegistration(reg)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "bye") }()

	go c.pinger(ctx, cancel, conn, p)
	if p.Seat != nil {
		p.Seat.Reach(sender.Send)
		p.Seat.Reads(m.Readable())
	}

	if len(m.Workspaces) > len(m.Readable()) {
		c.log.InfoContext(ctx, "coordinator: the instance does not say whether its person can read its repositories, and gets nothing about them; it has to be updated",
			"instance", m.InstanceID, "version", m.Version)
	}

	// Push the comment threads for the repos this instance serves, so a freshly
	// connected board has its comments without a separate fetch.
	if c.comments != nil {
		c.comments.Registered(ctx, inst, Manifest{})
	}

	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		if !p.still(ctx) {
			_ = conn.Close(websocket.StatusPolicyViolation, "no longer allowed")
			return
		}
		c.dispatch(ctx, p, reg, &inst, data)
	}
}

// readManifest reads and validates the first frame as a manifest. The instance
// id must be present; principal and org are intentionally absent from the body
// (the coordinator derives them from the JWT).
func (c *Coordinator) readManifest(ctx context.Context, conn *websocket.Conn) (Manifest, error) {
	hctx, hcancel := context.WithTimeout(ctx, handshakeTimeout)
	defer hcancel()
	typ, data, err := conn.Read(hctx)
	if err != nil {
		return Manifest{}, err
	}
	if typ != websocket.MessageText {
		return Manifest{}, errors.New("manifest must be a text frame")
	}
	env, err := DecodeEnvelope(data)
	if err != nil {
		return Manifest{}, err
	}
	if env.Type != FrameManifest {
		return Manifest{}, fmt.Errorf("first frame must be %q, got %q", FrameManifest, env.Type)
	}
	var m Manifest
	if err := json.Unmarshal(env.Raw, &m, jsonopt.Read); err != nil {
		return Manifest{}, err
	}
	if m.InstanceID == "" {
		return Manifest{}, errors.New("manifest missing instance_id")
	}
	return m, nil
}

// dispatch handles a post-handshake frame. A manifest re-registers the instance
// (reconnect or workspace-set change), but only for the same instance id this
// socket opened with, and changes inst, which is what this connection has said.
// Reserved capability frames and unknown types are ignored without dropping the
// connection (forward-compatible with newer peers).
func (c *Coordinator) dispatch(ctx context.Context, p Peer, reg Registration, inst *Instance, data []byte) {
	env, err := DecodeEnvelope(data)
	if err != nil {
		c.log.WarnContext(ctx, "coordinator: bad frame", "err", err)
		return
	}
	switch env.Type {
	case FrameManifest:
		m, ok := readFrame[Manifest](ctx, c, env)
		if !ok {
			return
		}
		if m.InstanceID != inst.ID() {
			c.log.WarnContext(ctx, "coordinator: manifest instance_id mismatch on live socket",
				"want", inst.ID(), "got", m.InstanceID)
			return
		}
		before := inst.Manifest
		inst.Manifest = m
		c.reg.UpdateManifest(reg, m)
		if p.Seat != nil {
			p.Seat.Reads(m.Readable())
		}
		// There can be a repository that it could not read before; re-sync the comments.
		if c.comments != nil {
			c.comments.Registered(ctx, *inst, before)
		}
	case FrameSpecComment:
		c.dispatchComment(ctx, *inst, env)
	case FrameWork:
		if w, ok := readFrame[SharedWork](ctx, c, env); ok && w.Workspace != "" && p.Seat != nil {
			p.Seat.Show(w.Cleaned())
		}
	case FrameRemarkTaken:
		if taken, ok := readFrame[RemarkTaken](ctx, c, env); ok && p.Seat != nil {
			p.Seat.Took(taken)
		}
	default:
		c.log.DebugContext(ctx, "coordinator: ignoring frame type", "type", env.Type)
	}
}

// readFrame reads a frame of a known type. One that does not have its form is logged
// and left out, and the connection goes on.
func readFrame[T any](ctx context.Context, c *Coordinator, env Envelope) (frame T, ok bool) {
	if err := json.Unmarshal(env.Raw, &frame, jsonopt.Read); err != nil {
		c.log.WarnContext(ctx, "coordinator: a frame cannot be read", "type", env.Type, "err", err)
		return frame, false
	}
	return frame, true
}

// dispatchComment decodes a spec-comment op and applies it through the comment
// capability, which mints ids, stamps the principal, persists, and fans out. The
// principal is the validated connection identity, never the wire body.
func (c *Coordinator) dispatchComment(ctx context.Context, from Instance, env Envelope) {
	if c.comments == nil {
		return
	}
	ev, ok := readFrame[speccomment.Event](ctx, c, env)
	if !ok {
		return
	}
	if err := c.comments.Apply(ctx, from, ev); err != nil {
		c.log.DebugContext(ctx, "coordinator: spec-comment op rejected", "op", ev.Op, "err", err)
	}
}

// pinger drives liveness: it pings the peer every pingInterval and cancels the
// connection if a ping is not answered within livenessTimeout or the peer may no
// longer take part, which unblocks the read loop and drops the instance from the
// registry.
func (c *Coordinator) pinger(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, p Peer) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, pcancel := context.WithTimeout(ctx, livenessTimeout)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil || !p.still(ctx) {
				cancel()
				return
			}
		}
	}
}

// wsSender adapts a WebSocket connection to the registry's Sender interface so
// capability code can push a frame to an instance without touching socket
// plumbing. Writes are serialized: the WebSocket allows only one writer at a
// time, and fan-out may call Send from several goroutines.
type wsSender struct {
	conn *websocket.Conn
	ctx  context.Context
	mu   sync.Mutex
}

// Send marshals v to JSON and writes it as a text frame.
func (s *wsSender) Send(v any) error {
	b, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.Write(s.ctx, websocket.MessageText, b)
}
