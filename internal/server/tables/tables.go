// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package tables keeps the records of a server: in its database, which is what the
// package pgtables is for, or in the memory of its process. The packages that have the rules, such as internal/server/directory, say
// what a row is.
package tables

import (
	"context"
	"errors"
	"reflect"
	"time"
)

// ErrNotFound says that no row has the value.
var ErrNotFound = errors.New("not found")

// A Store runs what belongs together at once: nobody sees half of a change, two
// changes behave as if one came after the other, and one that returns an error
// did not happen.
type Store interface {
	View(ctx context.Context, read func(Rows) error) error
	// Change can call the function more than once.
	Change(ctx context.Context, work func(Rows) error) error
}

// Rows are those of all tables, as one view or change sees them. A [Table] gives
// them their type.
type Rows interface {
	// Find returns the rows with a value in a column, in no order. They have the
	// type like.
	Find(ctx context.Context, table string, like reflect.Type, column, value string) ([]any, error)
	// Put adds a row, or takes the place of the one with the same id.
	Put(ctx context.Context, table string, row any) error
	// Remove deletes the rows with a value in a column.
	Remove(ctx context.Context, table, column, value string) error
	// RemoveOld deletes the rows that have ended, in a table with that column.
	RemoveOld(ctx context.Context, table string, now time.Time) error
	Count(ctx context.Context, table string) (int, error)
	// News returns the rows with a value in a column that have changed after a revision
	// and have not left yet, in a table with the columns revision and leaves.
	News(ctx context.Context, table string, like reflect.Type, column, value string, after int64, now time.Time) ([]any, error)
}

// A Table has rows of one type: a struct whose fields name their columns, with one
// called id as the key. Rows are found by a column that holds text. A second Table of the
// same name whose type has only some of the columns reads these and writes nothing.
type Table[R any] struct{ Name string }

// Find returns the rows with a value in a column, in no order.
func (t Table[R]) Find(ctx context.Context, x Rows, column, value string) ([]R, error) {
	return typed[R](x.Find(ctx, t.Name, reflect.TypeFor[R](), column, value))
}

func typed[R any](rows []any, err error) ([]R, error) {
	if err != nil {
		return nil, err
	}
	var found []R
	for _, row := range rows {
		found = append(found, row.(R)) //nolint:errcheck // this type was asked for
	}
	return found, nil
}

// One returns the row with a value in a column, or ErrNotFound.
func (t Table[R]) One(ctx context.Context, x Rows, column, value string) (R, error) {
	found, err := t.Find(ctx, x, column, value)
	if err == nil && len(found) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return *new(R), err
	}
	return found[0], nil
}

// Put adds a row, or takes the place of the one with the same id.
func (t Table[R]) Put(ctx context.Context, x Rows, row R) error { return x.Put(ctx, t.Name, row) }

// Remove deletes the rows with a value in a column.
func (t Table[R]) Remove(ctx context.Context, x Rows, column, value string) error {
	return x.Remove(ctx, t.Name, column, value)
}

// RemoveOld deletes the rows whose column ends has passed.
func (t Table[R]) RemoveOld(ctx context.Context, x Rows, now time.Time) error {
	return x.RemoveOld(ctx, t.Name, now)
}

// Count returns how many rows there are.
func (t Table[R]) Count(ctx context.Context, x Rows) (int, error) { return x.Count(ctx, t.Name) }

// News returns the rows with a value in a column whose revision is higher than after,
// and whose column leaves has not passed. They are in no order.
func (t Table[R]) News(ctx context.Context, x Rows, column, value string, after int64, now time.Time) ([]R, error) {
	return typed[R](x.News(ctx, t.Name, reflect.TypeFor[R](), column, value, after, now))
}
