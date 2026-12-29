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
func (d *Directory) Shipping(ctx context.Context, by, slug string) (s shipchoice.Suggested, said bool, err error) {
	err = d.view(ctx, func(t tx) error {
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		p, err := practices.One(ctx, t, "id", place.ID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		s.Check, said = p.Check, err == nil
		s.Shipping = shipchoice.Shipping{Land: p.Land, Release: p.Release, Command: p.Command}
		return err
	})
	return s, said, err
}

// SetShipping says how an organization ships, or with nil that nothing is said any more.
func (d *Directory) SetShipping(ctx context.Context, by, slug string, s *shipchoice.Suggested) error {
	if s != nil {
		proposal, err := s.Proposal()
		if err != nil {
			return err
		}
		s = &proposal
	}
	return d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		switch {
		case err != nil:
			return err
		case s == nil:
			return practices.Remove(ctx, t, "id", o.ID)
		}
		return practices.Put(ctx, t, practice{ID: o.ID, Land: s.Land, Check: s.Check, Release: s.Release, Command: s.Command})
	})
}
