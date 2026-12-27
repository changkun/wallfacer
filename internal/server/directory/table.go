// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"

	"latere.ai/x/wallfacer/internal/server/tables"
)

// The tables. Each column is text, a number or a time.
var (
	people        = tables.Table[Person]{Name: "people"}
	identities    = tables.Table[Identity]{Name: "identities"}
	sessions      = tables.Table[session]{Name: "sessions"}
	organizations = tables.Table[Organization]{Name: "organizations"}
	memberships   = tables.Table[membership]{Name: "memberships"}
	invitations   = tables.Table[invitation]{Name: "invitations"}
	edges         = tables.Table[edge]{Name: "edges"}
	joins         = tables.Table[join]{Name: "edge_joins"}
	practices     = tables.Table[practice]{Name: "organization_shipping"}
	requirements  = tables.Table[requirement]{Name: "organization_rules"}
	accounts      = tables.Table[account]{Name: "member_spending"}
)

// A tx is what a view or a change of the directory works with.
type tx struct{ tables.Rows }

func (d *Directory) view(ctx context.Context, read func(tx) error) error {
	return d.store.View(ctx, func(r tables.Rows) error { return read(tx{r}) })
}

// change can call the function more than once.
func (d *Directory) change(ctx context.Context, work func(tx) error) error {
	return d.store.Change(ctx, func(r tables.Rows) error { return work(tx{r}) })
}
