// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// A practice is how an organization ships. It has the id of the organization.
type practice struct {
	ID      string             `db:"id"`
	Land    shipchoice.Land    `db:"land"`
	Check   string             `db:"check_command"`
	Release shipchoice.Release `db:"release"`
	Command string             `db:"command"`
}

// Shipping returns how an organization ships, for one of its members, and false while
// no owner has said it.
func (d *Directory) Shipping(ctx context.Context, by, slug string) (s shipchoice.Shipping, said bool, err error) {
	err = d.store.view(ctx, func(t tx) error {
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		p, err := practices.one(ctx, t, "id", place.ID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		s, said = shipchoice.Shipping{Land: p.Land, Check: p.Check, Release: p.Release, Command: p.Command}, err == nil
		return err
	})
	return s, said, err
}

// SetShipping says how an organization ships, or with nil that nothing is said any more.
func (d *Directory) SetShipping(ctx context.Context, by, slug string, s *shipchoice.Shipping) error {
	if s != nil {
		proposal, err := s.Proposal()
		if err != nil {
			return err
		}
		s = &proposal
	}
	return d.store.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		switch {
		case err != nil:
			return err
		case s == nil:
			return practices.remove(ctx, t, "id", o.ID)
		}
		return practices.put(ctx, t, practice{ID: o.ID, Land: s.Land, Check: s.Check, Release: s.Release, Command: s.Command})
	})
}
