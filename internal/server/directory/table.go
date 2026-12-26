// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"reflect"
	"time"
)

// The tables. A row is a struct whose fields name their columns, each of which
// is text or a time. Every table has the column id as its key.
var (
	people        = table[Person]{"people"}
	identities    = table[Identity]{"identities"}
	sessions      = table[session]{"sessions"}
	organizations = table[Organization]{"organizations"}
	memberships   = table[membership]{"memberships"}
	invitations   = table[invitation]{"invitations"}
	edges         = table[edge]{"edges"}
	joins         = table[join]{"edge_joins"}
	practices     = table[practice]{"organization_shipping"}
)

// A store runs what belongs together at once: nobody sees half of a change, two
// changes behave as if one came after the other, and one that returns an error
// did not happen.
type store interface {
	view(ctx context.Context, read func(tx) error) error
	// change can call the function more than once.
	change(ctx context.Context, work func(tx) error) error
}

// A tx is what a view or a change works with.
type tx struct{ rows }

// rows are those of all tables, as one tx sees them.
type rows interface {
	// find returns the rows with a value in a column, in no order. They have the
	// type like.
	find(ctx context.Context, table string, like reflect.Type, column, value string) ([]any, error)
	// put adds a row, or takes the place of the one with the same id.
	put(ctx context.Context, table string, row any) error
	// remove deletes the rows with a value in a column.
	remove(ctx context.Context, table, column, value string) error
	// removeOld deletes the rows that have ended, in a table with that column.
	removeOld(ctx context.Context, table string, now time.Time) error
	count(ctx context.Context, table string) (int, error)
}

// A table gives the rows of a tx their type.
type table[R any] struct{ name string }

func (t table[R]) find(ctx context.Context, x tx, column, value string) ([]R, error) {
	rows, err := x.find(ctx, t.name, reflect.TypeFor[R](), column, value)
	if err != nil {
		return nil, err
	}
	var found []R
	for _, row := range rows {
		found = append(found, row.(R)) //nolint:errcheck // find was asked for this type
	}
	return found, nil
}

// one returns the row with a value in a column, or ErrNotFound.
func (t table[R]) one(ctx context.Context, x tx, column, value string) (R, error) {
	found, err := t.find(ctx, x, column, value)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return *new(R), err
	}
	return found[0], nil
}

func (t table[R]) put(ctx context.Context, x tx, row R) error { return x.put(ctx, t.name, row) }

func (t table[R]) remove(ctx context.Context, x tx, column, value string) error {
	return x.remove(ctx, t.name, column, value)
}

func (t table[R]) removeOld(ctx context.Context, x tx, now time.Time) error {
	return x.removeOld(ctx, t.name, now)
}

func (t table[R]) count(ctx context.Context, x tx) (int, error) { return x.count(ctx, t.name) }
