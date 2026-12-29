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
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/speccomment"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Timing for the accept-side connection. The client pings every pingInterval;
// the coordinator drops a peer that fails to answer a ping within
// livenessTimeout (the parent's 60 s liveness window), or to take a frame within
// writeTimeout. A connection that does not send its manifest within
// handshakeTimeout is closed.
const (
	handshakeTimeout = 10 * time.Second
	pingInterval     = 20 * time.Second
	livenessTimeout  = 60 * time.Second
	writeTimeout     = 20 * time.Second
)

// Ping asks the other side for an answer, and fails when there is none within a time. A ping
// waits for the frame that is being written, for five seconds and then the library gives up.
// On a slow line that says nothing about the other side, so it is asked again.
func Ping(ctx context.Context, conn *websocket.Conn, within time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	for {
		err := conn.Ping(ctx)
		if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return err
		}
	}
}

// LargestFrame is how much either side reads as one frame. It is more than a workspace with
// MostSharedTasks needs, and than a thread of comments with the names of its authors. A larger
// one ends the connection.
const (
	LargestFrame   = 1 << 20
	roomForAuthors = LargestFrame - speccomment.LargestThread - 1<<10 // for the rest of the frame
)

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
	Reach(Sender)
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

	connCtx, end := context.WithCancelCause(r.Context())
	defer end(nil)
	c.serve(connCtx, end, conn, p)
}

// serve runs one connection: read the manifest, register, then pump frames
// until the socket closes or the peer goes silent. end ends ctx, and with it the
// connection.
func (c *Coordinator) serve(ctx context.Context, end context.CancelCauseFunc, conn *websocket.Conn, p Peer) {
	m, err := c.readManifest(ctx, conn)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "manifest required")
		return
	}

	inst := c.reg.Join(Instance{Principal: p.Principal, Manifest: m, Conn: newSender(ctx, end, conn)})
	defer c.reg.Leave(inst)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "bye") }()
	defer func() {
		if why := context.Cause(ctx); why != nil && !errors.Is(why, context.Canceled) {
			c.log.InfoContext(ctx, "coordinator: a connection was ended", "instance", m.InstanceID, "reason", why)
		}
	}()

	go c.pinger(ctx, end, conn, p)
	if p.Seat != nil {
		p.Seat.Reach(inst.Conn)
		p.Seat.Reads(m.Readable())
	}

	if len(m.Workspaces) > len(m.Readable()) {
		c.log.InfoContext(ctx, "coordinator: the instance does not say whether its person can read its repositories, and gets nothing about them; it has to be updated",
			"instance", m.InstanceID, "version", m.Version)
	}

	registered := func(Instance) {}
	if c.comments != nil {
		registered = c.passComments(ctx)
	}
	registered(inst)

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
		c.dispatch(ctx, p, &inst, registered, data)
	}
}

// passComments sends an instance the comments on the repositories in its manifest, each time
// when registered is called with a new one. The connection is read meanwhile: a computer on a
// slow line can take minutes for them, and pings have to be answered all the time.
func (c *Coordinator) passComments(ctx context.Context) (registered func(Instance)) {
	newest := make(chan Instance, 1)
	go func() {
		before := Manifest{}
		for {
			select {
			case <-ctx.Done():
				return
			case inst := <-newest:
				c.comments.Registered(ctx, inst, before)
				before = inst.Manifest
			}
		}
	}()
	return func(inst Instance) {
		select {
		case <-newest: // nobody has begun with it
		default:
		}
		newest <- inst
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
// socket opened with, and changes inst, which is what this connection has said, and
// calls registered with it.
// Reserved capability frames and unknown types are ignored without dropping the
// connection (forward-compatible with newer peers).
func (c *Coordinator) dispatch(ctx context.Context, p Peer, inst *Instance, registered func(Instance), data []byte) {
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
		inst.Manifest = m
		c.reg.UpdateManifest(*inst)
		if p.Seat != nil {
			p.Seat.Reads(m.Readable())
		}
		registered(*inst) // there can be a repository that it could not read before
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

// Why the coordinator ends a connection.
var (
	errSilent     = errors.New("the instance does not answer a ping")
	errNotAllowed = errors.New("the person may no longer take part")
)

// pinger drives liveness: it pings the peer every pingInterval and ends the
// connection if a ping is not answered within livenessTimeout or the peer may no
// longer take part, which unblocks the read loop and drops the instance from the
// registry.
func (c *Coordinator) pinger(ctx context.Context, end context.CancelCauseFunc, conn *websocket.Conn, p Peer) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if Ping(ctx, conn, livenessTimeout) != nil {
				end(errSilent)
				return
			}
			if !p.still(ctx) {
				end(errNotAllowed)
				return
			}
		}
	}
}
