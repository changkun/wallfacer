// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/teamboard"

	boards "latere.ai/x/wallfacer/internal/teamboard/client"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// teamOver returns the organization at the server that this computer has joined, which
// is reached over connector. There is none by a sign-in at latere.ai.
func teamOver(gate *coordinationGate, connector *client.Connector, begun, news <-chan struct{}) handler.Team {
	return handler.Team{
		Boards: gate.boards(),
		News:   news,
		Organization: func() string {
			m, _ := gate.Joined()
			return organizationOf(m)
		},
		Show: func(organization string, work coordinator.SharedWork) error {
			m, joined := gate.Joined()
			if !joined || organizationOf(m) != organization {
				return client.ErrNotConnected
			}
			// For a moment, the connection can still be that of a server before.
			return connector.SendAs(m.ID, work)
		},
		Connected: begun,
		Shipping: func(ctx context.Context) (shipchoice.Shipping, bool, error) {
			m, joined := gate.Joined()
			if !joined || !gate.OptedIn() {
				return shipchoice.Shipping{}, false, nil
			}
			return m.Server.Shipping(ctx, gate.servers.joined.tokenOf(m))
		},
	}
}

// boards returns what asks the server that this computer has joined about the boards of
// the team, unless its person has switched off that anything goes there.
func (g *coordinationGate) boards() *boards.Client {
	return boards.New(func() (joining.Server, string, bool) {
		m, joined := g.Joined()
		if !joined || !g.OptedIn() {
			return "", "", false
		}
		return m.Server, g.servers.joined.tokenOf(m), true
	})
}

// keyShower shows the server the keys of boards that are found at the hosts, and gives a
// board new ones when the server says that it is time.
type keyShower struct {
	*client.Connector
	boards *boards.Client
	reads  *readable
	shown  func() // is called when the server has seen them
}

// Show leaves what goes wrong to the next hour.
func (k keyShower) Show(ctx context.Context, all teamboard.Found) {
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
func hearNotice(frame []byte, news, shared, ruled bell) {
	env, err := coordinator.DecodeEnvelope(frame)
	if err != nil {
		return
	}
	switch env.Type {
	case teamboard.FrameNews:
		news.ring()
	case teamboard.FrameKeys:
		shared.ring()
	case rules.FrameRules:
		ruled.ring()
	}
}

// organizationOf names the organization that a computer belongs to: a server can have
// several, and two servers can have one of the same name. A server that does not say
// its ID yet has the computer in its place, which is another one after each joining.
func organizationOf(m joining.Membership) string {
	if m.Server == "" {
		return ""
	}
	return string(m.Server) + "/" + cmp.Or(m.OrganizationID, m.ID)
}

// hearRemark has what a member of the organization says about a task put on it, and
// answers whether it is there. Any other frame is left to others.
func hearRemark(ctx context.Context, h *handler.Handler, answer func(any) error, frame []byte) {
	env, err := coordinator.DecodeEnvelope(frame)
	if err != nil || env.Type != coordinator.FrameRemark {
		return
	}
	var r coordinator.TaskRemark
	if err := json.Unmarshal(env.Raw, &r, jsonopt.Read); err != nil {
		logger.Main.Warn("what somebody said about a task cannot be read", "error", err)
		return
	}
	taken := h.TakeRemark(ctx, r)
	if err := answer(coordinator.RemarkTaken{Type: coordinator.FrameRemarkTaken, ID: r.ID, Taken: taken}); err != nil {
		logger.Main.Warn("whoever wrote about a task is not told whether it arrived", "error", err)
	}
}
