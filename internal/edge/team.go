// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"encoding/json/v2"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// teamOver returns the organization at the server that this computer has joined, which
// is reached over connector. There is none by a sign-in at latere.ai.
func teamOver(gate *coordinationGate, connector *client.Connector, begun <-chan struct{}) handler.Team {
	return handler.Team{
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
