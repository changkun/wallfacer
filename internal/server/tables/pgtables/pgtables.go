// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package pgtables keeps the tables of a server in PostgreSQL. It is apart from [tables],
// because its tests need a database beside them.
package pgtables

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"latere.ai/x/pkg/retry"

	"latere.ai/x/wallfacer/internal/server/tables"
)

type store struct{ pool *pgxpool.Pool }

// New returns a store that is kept in the database behind pool. The tables are made by
// internal/store/postgres, which owns the pool.
func New(pool *pgxpool.Pool) tables.Store { return &store{pool: pool} }

// View reads the database as it is at the first question. Nothing can refuse it.
func (s *store) View(ctx context.Context, read func(tables.Rows) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(t pgx.Tx) error {
		return read(rows{t})
	})
}

// Change runs in a transaction that the database refuses when another one read
// or wrote the same at that moment. The refused one is run again.
func (s *store) Change(ctx context.Context, work func(tables.Rows) error) error {
	return retry.Do(ctx, collisions, func(ctx context.Context) error {
		err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(t pgx.Tx) error {
			return work(rows{t})
		})
		if !collided(err) {
			return retry.Stop(err)
		}
		return err
	})
}

// collisions has changes that met try again at different moments. At once they would
// meet again, and refuse each other until none has a try left.
var collisions = retry.Policy{MaxAttempts: 10, Base: 5 * time.Millisecond, Max: 200 * time.Millisecond, Jitter: 1}

// collided reports whether a change met another one. Two that add the same row
// can also find out by the unique index.
func collided(err error) bool {
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (e.Code == pgerrcode.SerializationFailure || e.Code == pgerrcode.DeadlockDetected || e.Code == pgerrcode.UniqueViolation)
}

// rows are those of all tables as a transaction sees them. The names of tables and columns
// come from the program, never from a request.
type rows struct{ pgx.Tx }

func (x rows) Find(ctx context.Context, table string, like reflect.Type, column, value string) ([]any, error) {
	return x.read(ctx, table, like, column+" = $1", value)
}

func (x rows) News(ctx context.Context, table string, like reflect.Type, column, value string, after int64, now time.Time) ([]any, error) {
	return x.read(ctx, table, like, column+" = $1 AND revision > $2 AND leaves > $3", value, after, now)
}

func (x rows) read(ctx context.Context, table string, like reflect.Type, where string, values ...any) (found []any, err error) {
	answer, err := x.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s", strings.Join(columns(like), ", "), table, where), values...)
	if err == nil {
		found, err = pgx.CollectRows(answer, func(r pgx.CollectableRow) (any, error) {
			row := reflect.New(like).Elem()
			var fields []any
			for _, field := range row.Fields() {
				fields = append(fields, field.Addr().Interface())
			}
			err := r.Scan(fields...)
			return row.Interface(), err
		})
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", table, err)
	}
	return found, nil
}

func (x rows) Put(ctx context.Context, table string, row any) error {
	names := columns(reflect.TypeOf(row))
	var places, updates []string
	for i, name := range names {
		places = append(places, fmt.Sprintf("$%d", i+1))
		updates = append(updates, name+" = excluded."+name)
	}
	var values []any
	for _, v := range reflect.ValueOf(row).Fields() {
		values = append(values, v.Interface())
	}
	_, err := x.Exec(ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (id) DO UPDATE SET %s",
		table, strings.Join(names, ", "), strings.Join(places, ", "), strings.Join(updates, ", ")), values...)
	if err != nil {
		return fmt.Errorf("write %s: %w", table, err)
	}
	return nil
}

func (x rows) Remove(ctx context.Context, table, column, value string) error {
	if _, err := x.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = $1", table, column), value); err != nil {
		return fmt.Errorf("delete from %s: %w", table, err)
	}
	return nil
}

func (x rows) RemoveOld(ctx context.Context, table string, now time.Time) error {
	if _, err := x.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE ends <= $1", table), now); err != nil {
		return fmt.Errorf("delete what ended from %s: %w", table, err)
	}
	return nil
}

func (x rows) Count(ctx context.Context, table string) (n int, err error) {
	if err := x.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		return 0, fmt.Errorf("count %s: %w", table, err)
	}
	return n, nil
}

// columns names the columns of a row, in the order of its fields.
func columns(row reflect.Type) []string {
	var names []string
	for f := range row.Fields() {
		names = append(names, f.Tag.Get("db"))
	}
	return names
}
