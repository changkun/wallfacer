// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// Share makes a board with the keys that the computer of the caller has pushed. To do it
// again changes nothing, for a computer that did not hear the first answer.
func (b *Boards) Share(ctx context.Context, c Caller, n teamboard.NewBoard) error {
	name, err := directory.CleanName(n.Name)
	if err != nil {
		return err
	}
	if uuid.Validate(n.ID) != nil || c.Computer == "" || !areKeys(n.Keys) {
		return ErrInvalid
	}
	return b.change(ctx, c, func(t tx) error {
		if was, err := boards.Find(ctx, t, "id", n.ID); err != nil {
			return err
		} else if len(was) > 0 {
			if was[0].Org == c.Org && was[0].Owner == c.Person {
				return nil
			}
			return ErrInvalid
		}
		all, err := boards.Find(ctx, t, "org", c.Org)
		if err != nil {
			return err
		}
		if len(all) >= mostBoards {
			return ErrTooMany
		}
		if err := boards.Put(ctx, t, record{ID: n.ID, Org: c.Org, Name: name, Owner: c.Person, Revision: 1, Renewed: t.now, Created: t.now}); err != nil {
			return err
		}
		return t.lock(ctx, n.ID, n.Keys)
	})
}

func areKeys(keys map[string]string) bool {
	for repository, key := range keys {
		if repository == "" || key == "" {
			return false
		}
	}
	return len(keys) > 0 && len(keys) <= mostRepositories
}

// lock gives the repositories of a board their keys. The computer that has made them
// has shown them by it.
func (t tx) lock(ctx context.Context, id string, keys map[string]string) error {
	for name, key := range keys {
		if err := repositories.Put(ctx, t, repository{ID: id + "/" + name, Board: id, Repository: name, Key: boardkey.Hash(key)}); err != nil {
			return err
		}
	}
	return t.admit(ctx, id)
}

// admit remembers that the computer of the caller has shown all keys of a board.
func (t tx) admit(ctx context.Context, id string) error {
	return readers.Put(ctx, t, reader{ID: id + "/" + t.Computer, Board: id, Computer: t.Computer, Person: t.Person, Shown: t.now})
}

// Renew replaces the keys of a board by those that the computer of its owner has pushed.
// Who has shown the last ones sees the board as long as that counts.
func (b *Boards) Renew(ctx context.Context, c Caller, id string, keys map[string]string) error {
	if c.Computer == "" || !areKeys(keys) {
		return ErrInvalid
	}
	return b.change(ctx, c, func(t tx) error {
		at, err := t.board(ctx, id)
		if err != nil {
			return err
		}
		if !at.may(c, teamboard.ActBoard, nil) {
			return ErrNotOwner
		}
		of, err := repositories.Find(ctx, t, "board", id)
		if err != nil {
			return err
		}
		if len(of) != len(keys) || slices.ContainsFunc(of, func(r repository) bool { return keys[r.Repository] == "" }) {
			return ErrInvalid
		}
		at.Renewed = t.now
		if err := boards.Put(ctx, t, at.record); err != nil {
			return err
		}
		return t.lock(ctx, id, keys)
	})
}

// Show takes what a computer has found at the hosts, and returns the boards that its
// person sees now. A computer that a host refuses does not count for the boards with this
// repository any more.
func (b *Boards) Show(ctx context.Context, c Caller, found teamboard.Found) (list []teamboard.Board, err error) {
	var changed []Change
	err = b.change(ctx, c, func(t tx) error {
		changed = nil
		all, err := boards.Find(ctx, t, "org", c.Org)
		if err != nil {
			return err
		}
		mine, err := readers.Find(ctx, t, "computer", c.Computer)
		if err != nil {
			return err
		}
		for _, at := range all {
			of, err := repositories.Find(ctx, t, "board", at.ID)
			if err != nil {
				return err
			}
			before := slices.ContainsFunc(mine, func(r reader) bool { return r.Board == at.ID && r.counts(t.now) })
			after := before
			switch {
			case slices.ContainsFunc(of, func(r repository) bool { return slices.Contains(found.Refused, r.Repository) }):
				after, err = false, readers.Remove(ctx, t, "id", at.ID+"/"+c.Computer)
			case !slices.ContainsFunc(of, func(r repository) bool { return !opens(found.Keys[r.Repository][at.ID], r) }):
				after, err = true, t.admit(ctx, at.ID)
			}
			if err != nil {
				return err
			}
			if after == before {
				continue
			}
			sees, _, err := t.readersOf(ctx, at.ID)
			if err != nil {
				return err
			}
			changed = append(changed, Change{Board: at.ID, Org: c.Org, People: sees})
		}
		list, err = t.list(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, change := range changed {
		b.changed.Publish(change)
	}
	return list, nil
}

func opens(key string, r repository) bool { return key != "" && boardkey.Hash(key) == r.Key }
