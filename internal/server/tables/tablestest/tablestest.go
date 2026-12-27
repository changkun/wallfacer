// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package tablestest has a store that goes away, for the tests of the packages that
// keep something in one.
package tablestest

import (
	"context"
	"errors"
	"reflect"
	"time"

	"latere.ai/x/wallfacer/internal/server/tables"
)

// ErrAway is what a store that is away answers.
var ErrAway = errors.New("the storage is away")

// A Failing store goes away after its rows were used so many times.
type Failing struct {
	tables.Store
	Uses int
	// Changed is whether a change went through.
	Changed bool
}

// View is that of the store behind it, as long as this one is there.
func (f *Failing) View(ctx context.Context, read func(tables.Rows) error) error {
	return f.Store.View(ctx, func(r tables.Rows) error { return read(failingRows{r, f}) })
}

// Change is that of the store behind it, as long as this one is there.
func (f *Failing) Change(ctx context.Context, work func(tables.Rows) error) error {
	err := f.Store.Change(ctx, func(r tables.Rows) error { return work(failingRows{r, f}) })
	f.Changed = f.Changed || err == nil
	return err
}

type failingRows struct {
	tables.Rows
	of *Failing
}

func (r failingRows) use() error {
	if r.of.Uses == 0 {
		return ErrAway
	}
	r.of.Uses--
	return nil
}

func (r failingRows) Find(ctx context.Context, table string, like reflect.Type, column, value string) ([]any, error) {
	if err := r.use(); err != nil {
		return nil, err
	}
	return r.Rows.Find(ctx, table, like, column, value)
}

func (r failingRows) Put(ctx context.Context, table string, row any) error {
	return errors.Join(r.use(), r.Rows.Put(ctx, table, row))
}

func (r failingRows) Remove(ctx context.Context, table, column, value string) error {
	return errors.Join(r.use(), r.Rows.Remove(ctx, table, column, value))
}

func (r failingRows) RemoveOld(ctx context.Context, table string, now time.Time) error {
	return errors.Join(r.use(), r.Rows.RemoveOld(ctx, table, now))
}

func (r failingRows) Count(ctx context.Context, table string) (int, error) {
	if err := r.use(); err != nil {
		return 0, err
	}
	return r.Rows.Count(ctx, table)
}

func (r failingRows) News(ctx context.Context, table string, like reflect.Type, column, value string, after int64, now time.Time) ([]any, error) {
	if err := r.use(); err != nil {
		return nil, err
	}
	return r.Rows.News(ctx, table, like, column, value, after, now)
}
