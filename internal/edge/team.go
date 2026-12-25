// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"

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
