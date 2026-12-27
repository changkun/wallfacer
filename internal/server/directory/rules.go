// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/rules"
)

// ErrRulesChanged is returned for a change of rules that were changed meanwhile.
var ErrRulesChanged = errors.New("somebody else has changed the rules")

// A requirement is what an organization requires of work. It has the id of the
// organization.
type requirement struct {
	ID     string `db:"id"`
	Number int64  `db:"number"`
	Rules  string `db:"rules"` // JSON
}

// Rules returns what an organization requires, for one of its members.
func (d *Directory) Rules(ctx context.Context, by, slug string) (given rules.Given, err error) {
	err = d.view(ctx, func(t tx) error {
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		given = rules.Given{ID: place.ID, Organization: place.Name, Owner: place.Role == Owner}
		given.Number, given.Rules, err = t.rulesOf(ctx, place.ID)
		return err
	})
	return given, err
}

func (t tx) rulesOf(ctx context.Context, org string) (number int64, r rules.Rules, err error) {
	have, err := requirements.One(ctx, t, "id", org)
	switch {
	case errors.Is(err, ErrNotFound): // no owner has said anything
	case err != nil:
		return 0, r, err
	default:
		if err := json.Unmarshal([]byte(have.Rules), &r, jsonopt.Read); err != nil {
			return 0, r, fmt.Errorf("read the rules of the organization %s: %w", org, err)
		}
	}
	// An earlier version may have kept some that there are not any more.
	if r, err = r.Tidy(); err != nil {
		return 0, r, fmt.Errorf("read the rules of the organization %s: %w", org, err)
	}
	return have.Number, r, nil
}

// SetRules says what an organization requires. It takes the number of the rules that the
// owner has changed, and is ErrRulesChanged when there are others by now. When nobody is to
// be told what members spend, what was told is gone.
func (d *Directory) SetRules(ctx context.Context, by, slug string, number int64, r rules.Rules) error {
	r, err := r.Tidy()
	if err != nil {
		return err
	}
	text, err := json.Marshal(r, jsonopt.Write)
	if err != nil {
		return err
	}
	return d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		have, _, err := t.rulesOf(ctx, o.ID)
		if err != nil {
			return err
		}
		if have != number {
			return ErrRulesChanged
		}
		if r.SpendingHidden {
			if err := accounts.Remove(ctx, t, "org", o.ID); err != nil {
				return err
			}
		}
		return requirements.Put(ctx, t, requirement{ID: o.ID, Number: number + 1, Rules: string(text)})
	})
}

// longestVersion is how much is kept of what a computer says its version is.
const longestVersion = 60

// Report keeps what a computer has said of itself when it asked for the rules.
func (d *Directory) Report(ctx context.Context, computer Edge, says rules.Report) error {
	version, err := CleanName(firstRunes(strings.ToValidUTF8(says.Version, ""), longestVersion))
	if err != nil {
		version = "unknown" // which is more than none: it has asked
	}
	if computer.Holds == says.Number && computer.Version == version {
		return nil
	}
	return d.change(ctx, func(t tx) error {
		e, err := edges.One(ctx, t, "id", computer.ID)
		if err != nil {
			return err
		}
		e.Holds, e.Version = says.Number, version
		return edges.Put(ctx, t, e)
	})
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Computers lists those that are joined to an organization, by the names of their people.
// An owner sees all of them, and any other member their own.
func (d *Directory) Computers(ctx context.Context, by, slug string) (list []Edge, err error) {
	err = d.view(ctx, func(t tx) error {
		list = nil
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		all, err := edges.Find(ctx, t, "org", place.ID)
		if err != nil {
			return err
		}
		for _, e := range all {
			if place.Role != Owner && e.Person != by {
				continue
			}
			described, err := t.describeEdge(ctx, e)
			if err != nil {
				return err
			}
			list = append(list, described)
		}
		return nil
	})
	slices.SortFunc(list, func(a, b Edge) int {
		return cmp.Or(strings.Compare(a.Person.Name, b.Person.Name), strings.Compare(a.Name, b.Name), a.Created.Compare(b.Created))
	})
	return list, err
}
