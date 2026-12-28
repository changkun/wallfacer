// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// InvitationLife is how long the link of an invitation works. It works once.
const InvitationLife = 7 * 24 * time.Hour

type invitation struct {
	ID      string    `db:"id"`
	Secret  string    `db:"secret"` // hash of the one in the link
	Org     string    `db:"org"`
	By      string    `db:"by_person"`
	Created time.Time `db:"created"`
	Ends    time.Time `db:"ends"`
}

// An Invitation lets whoever has its link join an organization. One that was
// used is gone.
type Invitation struct {
	ID      string
	To      Organization
	By      string // name of the owner who made it
	Created time.Time
	Ends    time.Time
}

// Invite makes an invitation and returns the secret for its link, which cannot
// be shown again. The error is ErrTooManyInvitations when too many are open.
func (d *Directory) Invite(ctx context.Context, by, slug string) (_ Invitation, secret string, err error) {
	secret = rand.Text()
	var made Invitation
	err = d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		now := now()
		if err := invitations.RemoveOld(ctx, t, now); err != nil {
			return err
		}
		open, err := invitations.Find(ctx, t, "org", o.ID)
		if err != nil {
			return err
		}
		if len(open) >= mostInvitations {
			return ErrTooManyInvitations
		}
		i := invitation{ID: uuid.NewString(), Secret: hash(secret), Org: o.ID, By: by, Created: now, Ends: now.Add(InvitationLife)}
		if err := invitations.Put(ctx, t, i); err != nil {
			return err
		}
		made, err = t.describe(ctx, i)
		return err
	})
	return made, secret, err
}

// Invitations lists those of an organization that can still be used, the newest
// first, for an owner.
func (d *Directory) Invitations(ctx context.Context, by, slug string) (list []Invitation, err error) {
	err = d.view(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		all, err := invitations.Find(ctx, t, "org", o.ID)
		if err != nil {
			return err
		}
		for _, i := range all {
			if !now().Before(i.Ends) {
				continue
			}
			described, err := t.describe(ctx, i)
			if err != nil {
				return err
			}
			list = append(list, described)
		}
		return nil
	})
	slices.SortFunc(list, func(a, b Invitation) int { return b.Created.Compare(a.Created) })
	return list, err
}

// Withdraw ends an invitation before it was used.
func (d *Directory) Withdraw(ctx context.Context, by, slug, id string) error {
	return d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		i, err := invitations.One(ctx, t, "id", id)
		if err != nil {
			return err
		}
		if i.Org != o.ID {
			return ErrNotFound
		}
		return invitations.Remove(ctx, t, "id", id)
	})
}

// Invitation returns what a link leads to, for whoever has it. The error is
// ErrNotFound for one that was used, withdrawn or has run out.
func (d *Directory) Invitation(ctx context.Context, secret string) (found Invitation, err error) {
	err = d.view(ctx, func(t tx) error {
		i, err := t.invitation(ctx, secret)
		if err != nil {
			return err
		}
		found, err = t.describe(ctx, i)
		return err
	})
	return found, err
}

// Accept lets a person join by a link, and opens the organization. Somebody who
// is a member already uses nothing up.
func (d *Directory) Accept(ctx context.Context, person, secret string) (o Organization, err error) {
	err = d.change(ctx, func(t tx) error {
		i, err := t.invitation(ctx, secret)
		if err != nil {
			return err
		}
		if o, err = organizations.One(ctx, t, "id", i.Org); err != nil {
			return err
		}
		switch _, err := t.membership(ctx, person, o.ID); {
		case errors.Is(err, ErrNotFound):
			if err := t.join(ctx, o.ID, person, Plain, now()); err != nil {
				return err
			}
			if err := invitations.Remove(ctx, t, "id", i.ID); err != nil {
				return err
			}
		case err != nil:
			return err
		}
		return t.open(ctx, person, o.ID)
	})
	return o, err
}

func (t tx) invitation(ctx context.Context, secret string) (invitation, error) {
	i, err := invitations.One(ctx, t, "secret", hash(secret))
	if err == nil && !now().Before(i.Ends) {
		err = ErrNotFound
	}
	return i, err
}

// removeInvitations ends those that a person made for an organization.
func (t tx) removeInvitations(ctx context.Context, person, org string) error {
	all, err := invitations.Find(ctx, t, "org", org)
	if err != nil {
		return err
	}
	for _, i := range all {
		if i.By != person {
			continue
		}
		if err := invitations.Remove(ctx, t, "id", i.ID); err != nil {
			return err
		}
	}
	return nil
}

func (t tx) describe(ctx context.Context, i invitation) (Invitation, error) {
	o, err := organizations.One(ctx, t, "id", i.Org)
	if err != nil {
		return Invitation{}, err
	}
	by, err := people.One(ctx, t, "id", i.By)
	if err != nil {
		return Invitation{}, err
	}
	return Invitation{ID: i.ID, To: o, By: by.Name, Created: i.Created, Ends: i.Ends}, nil
}
