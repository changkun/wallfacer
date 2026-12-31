// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/teamboard"
	boards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/workspace"
)

// links makes what connects this computer to an organization. It has what is the same for all.
type links struct {
	ctx        context.Context
	loop       func(func()) // runs what works until the server stops
	core       *handler.Handler
	workspaces *workspace.Manager
	rules      *rules.Book
	on         *optIn
	configDir  string
	version    string // of Wallfacer

	// configured is the address in WALLFACER_COORDINATION_URL. There is no default: the
	// connector shows the server a token of the person, and no name is known to be held by
	// somebody whom that person trusts. latere has that token. It is nil where a sign-in at
	// Latere has no place.
	configured string
	latere     *commenter
}

// An organization is one that this computer has joined, with all that goes on for it here
// from then until it leaves. That of a server for comments has no membership.
type organization struct {
	joining.Membership
	team      *handler.Team
	reads     *readable
	connector *client.Connector
	signedIn  func() bool // there is something to show the server
	refused   func() bool // there is nothing, because the sign-in service gives it to nobody
	end       context.CancelFunc

	ctx   context.Context // ends when the computer leaves
	bells struct {
		begun bell // there is a connection, for what shows the work
		reads bell // the same for what shows the keys
		news  bell // there may be something new on the boards
		keys  bell // there are new keys in some repository
		ruled bell // there may be other rules
	}
	proof proof
}

// join makes an organization out of a membership.
func (l *links) join(kept joining.Kept, m joining.Membership) *organization {
	token := &heldToken{kept: kept, of: m}
	at := func() (joining.Server, string, bool) {
		if !l.on.is() {
			return "", "", false
		}
		return m.Server, token.value(), true
	}
	one := l.connect(m.ID, func(ws workspace.Workspace) bool { return ws.Organization == m.Key() }, func() (client.Access, bool) {
		value := token.value()
		return client.Access{URL: coordinator.Address(string(m.Server)), Token: value}, value != ""
	}, func() bool { return token.value() != "" })
	one.Membership = m
	one.team.ID, one.team.Name, one.team.Member = m.Key(), m.Organization, m.PersonID
	one.team.Server = at
	one.team.Shipping = func(ctx context.Context) (shipchoice.Suggested, bool, error) {
		server, token, on := at()
		if !on {
			return shipchoice.Suggested{}, false, nil
		}
		return server.Shipping(ctx, token)
	}
	return one
}

// comments makes what connects this computer to the server for comments, or nil when it has
// no name there. It is told of the workspaces for which has returns true.
func (l *links) comments(has func(workspace.Workspace) bool) *organization {
	instance, err := coordinator.LoadOrCreateInstanceID(l.configDir)
	if err != nil {
		logger.Main.Warn("coordination: instance id unavailable; comments are not shared", "err", err)
		return nil
	}
	one := l.connect(instance, has, func() (client.Access, bool) {
		token, ok := l.latere.token(l.ctx)
		return client.Access{URL: l.configured, Token: token}, ok
	}, l.latere.signedIn)
	one.refused = l.latere.isRefused
	return one
}

// connect makes the connection to a server, which is told of the workspaces of an
// organization and of no other. This computer has an ID there.
func (l *links) connect(id string, has func(workspace.Workspace) bool, access func() (client.Access, bool), signedIn func() bool) *organization {
	one := &organization{signedIn: signedIn, refused: func() bool { return false }}
	one.ctx, one.end = context.WithCancel(l.ctx)
	for _, b := range []*bell{&one.bells.begun, &one.bells.reads, &one.bells.news, &one.bells.keys, &one.bells.ruled} {
		*b = make(bell, 1)
	}
	one.reads = &readable{ask: boardkey.Find, workspaces: func() ([]workspace.Workspace, error) {
		list, err := l.workspaces.ListWorkspaces()
		return slices.DeleteFunc(list, func(ws workspace.Workspace) bool { return !has(ws) }), err
	}}
	relay := l.core.NewCommentRelay()
	one.connector = client.NewConnector(client.Config{
		Access:   access,
		OptedIn:  l.on.is,
		Manifest: one.reads.manifest(id, l.version),
		OnInbound: func(frame []byte) {
			relay.HandleInbound(frame)
			one.hearRemark(l.core, frame)
			one.hearNotice(frame)
		},
		Forget: func() {
			relay.Forget()
			one.bells.ruled.ring()
		},
		OnConnect: func() {
			one.bells.begun.ring()
			one.bells.reads.ring()
			one.bells.ruled.ring()
		},
		OnDisconnect: relay.Disconnected,
		Logger:       logger.Main,
	})
	relay.SetSendUp(commentSender(one.ctx, one.reads, one.connector))
	one.team = &handler.Team{
		Show:           func(work coordinator.SharedWork) error { return one.connector.Send(work) },
		Connected:      one.bells.begun,
		News:           one.bells.news,
		Proven:         one.proof.at,
		Comments:       relay,
		SharesComments: func() bool { return l.on.is() && one.signedIn() },
		CannotRead:     one.reads.refused,
	}
	return one
}

// follow keeps an organization up to date until this computer leaves it.
func (l *links) follow(one *organization) {
	l.loop(func() { one.connector.Run(one.ctx) })
	keys := keyShower{one.connector, nil, one.reads, func() {}}
	if one.team.ID != "" {
		keys.boards, keys.shown = boards.New(one.team.Server), func() {
			one.proof.set(time.Now())
			one.bells.news.ring()
		}
		l.loop(func() {
			(&ruleKeeper{at: one.team.Server, computer: one.ID, book: l.rules, version: l.version, changed: l.core.RulesChanged}).follow(one.ctx, one.bells.ruled)
		})
		l.core.FollowTeam(one.ctx, one.team)
	}
	l.loop(func() {
		id, changes := l.workspaces.Subscribe()
		defer l.workspaces.Unsubscribe(id)
		one.reads.follow(one.ctx, keys, one.bells.reads, one.bells.keys, changes)
	})
}

// heldToken is the token of this computer for a server.
type heldToken struct {
	kept joining.Kept
	of   joining.Membership

	mu     sync.Mutex
	token  string
	readAt time.Time
}

// tokenRetry is how long a token that could not be read is left alone. A keyring can ask the
// person to unlock it each time.
const tokenRetry = time.Minute

// value returns the token, or "" when it cannot be read. It is read once, because it does not
// change.
func (h *heldToken) value() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.token != "" || time.Since(h.readAt) < tokenRetry {
		return h.token
	}
	var err error
	if h.token, err = h.kept.Token(h.of); err != nil {
		logger.Main.Warn("the token for the server of an organization cannot be read", "server", h.of.Server, "error", err)
	}
	h.readAt = time.Now()
	return h.token
}

// proof is when the server has seen last which boards the person can see.
type proof struct {
	mu   sync.Mutex
	seen time.Time
}

func (p *proof) at() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen
}

func (p *proof) set(at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seen = at
}

// keyShower shows the server the keys of boards that are found at the hosts, and gives a
// board new ones when the server says that it is time. A server for comments has no boards.
type keyShower struct {
	*client.Connector
	boards *boards.Client
	reads  *readable
	shown  func() // is called when the server has seen them
}

// Show leaves what goes wrong to the next hour.
func (k keyShower) Show(ctx context.Context, all teamboard.Found) {
	if k.boards == nil {
		return
	}
	seen, err := k.boards.Show(ctx, all)
	if err != nil {
		if !errors.Is(err, boards.ErrNoServer) {
			logger.Main.InfoContext(ctx, "the server does not know which boards of the team the person can see", "error", err)
		}
		return
	}
	k.shown()
	for _, b := range seen {
		if !b.KeysDue {
			continue
		}
		if err := k.renew(ctx, b); err != nil {
			logger.Main.WarnContext(ctx, "a board of the team keeps the keys that it has for now", "board", b.Name, "error", err)
		}
	}
}

func (k keyShower) renew(ctx context.Context, b teamboard.Board) error {
	all, err := k.reads.folders()
	if err != nil {
		return err
	}
	folders := map[string]string{}
	for _, repo := range b.Repositories {
		if len(all[repo]) == 0 {
			return fmt.Errorf("no workspace here has %s", repo)
		}
		folders[repo] = all[repo][0]
	}
	return k.boards.Renew(ctx, b.ID, folders)
}

// A bell tells that there is something to do. It rings once, however often it was pressed
// before somebody heard it.
type bell chan struct{}

func (b bell) ring() {
	select {
	case b <- struct{}{}:
	default:
	}
}

// hearNotice rings the bell for a notice of the server, see [teamboard.Notice].
func (o *organization) hearNotice(frame []byte) {
	env, err := coordinator.DecodeEnvelope(frame)
	if err != nil {
		return
	}
	switch env.Type {
	case teamboard.FrameNews:
		o.bells.news.ring()
	case teamboard.FrameKeys:
		o.bells.keys.ring()
	case rules.FrameRules:
		o.bells.ruled.ring()
	}
}

// hearRemark has what a member of the organization says about a task put on it, and
// answers whether it is there. Any other frame is left to others.
func (o *organization) hearRemark(core *handler.Handler, frame []byte) {
	env, err := coordinator.DecodeEnvelope(frame)
	if err != nil || env.Type != coordinator.FrameRemark {
		return
	}
	var r coordinator.TaskRemark
	if err := json.Unmarshal(env.Raw, &r, jsonopt.Read); err != nil {
		logger.Main.Warn("what somebody said about a task cannot be read", "error", err)
		return
	}
	taken := o.team.ID != "" && core.TakeRemark(o.ctx, o.team.ID, r)
	if err := o.connector.Send(coordinator.RemarkTaken{Type: coordinator.FrameRemarkTaken, ID: r.ID, Taken: taken}); err != nil {
		logger.Main.Warn("whoever wrote about a task is not told whether it arrived", "error", err)
	}
}
