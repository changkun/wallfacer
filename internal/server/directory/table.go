// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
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
)

// A store runs what belongs together at once: nobody sees half of a change, two
// changes behave as if one came after the other, and one that returns an error
// did not happen.
type store interface {
	view(ctx context.Context, read func(tx) error) error
	// change can call the function more than once.
	change(ctx context.Context, work func(tx) error) error
}

// A tx is where a table is read and written: in the database when pg is set,
// else in memory.
type tx struct {
	pg     pgx.Tx
	memory tables
}

type table[R any] struct{ name string }

// find returns the rows with a value in a column, in no order.
func (t table[R]) find(ctx context.Context, x tx, column, value string) ([]R, error) {
	if x.pg != nil {
		rows, err := x.pg.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s = $1", strings.Join(columns(*new(R)), ", "), t.name, column), value)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", t.name, err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByName[R])
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", t.name, err)
		}
		return found, nil
	}
	var found []R
	for _, row := range x.memory[t.name] {
		if text(row, column) == value {
			found = append(found, row.(R)) //nolint:errcheck // a table holds one type
		}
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

// put adds a row, or takes the place of the one with the same id.
func (t table[R]) put(ctx context.Context, x tx, row R) error {
	if x.pg == nil {
		if x.memory[t.name] == nil {
			x.memory[t.name] = map[string]any{}
		}
		x.memory[t.name][text(row, "id")] = row
		return nil
	}
	names := columns(row)
	var places, updates []string
	for i, name := range names {
		places = append(places, fmt.Sprintf("$%d", i+1))
		updates = append(updates, name+" = excluded."+name)
	}
	_, err := x.pg.Exec(ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (id) DO UPDATE SET %s",
		t.name, strings.Join(names, ", "), strings.Join(places, ", "), strings.Join(updates, ", ")), values(row)...)
	if err != nil {
		return fmt.Errorf("write %s: %w", t.name, err)
	}
	return nil
}

// remove deletes the rows with a value in a column.
func (t table[R]) remove(ctx context.Context, x tx, column, value string) error {
	if x.pg == nil {
		maps.DeleteFunc(x.memory[t.name], func(_ string, row any) bool { return text(row, column) == value })
		return nil
	}
	if _, err := x.pg.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = $1", t.name, column), value); err != nil {
		return fmt.Errorf("delete from %s: %w", t.name, err)
	}
	return nil
}

// removeOld deletes the rows that have ended, in a table with that column.
func (t table[R]) removeOld(ctx context.Context, x tx, now time.Time) error {
	if x.pg == nil {
		maps.DeleteFunc(x.memory[t.name], func(_ string, row any) bool {
			ends, _ := reflect.TypeAssert[time.Time](reflect.ValueOf(row).FieldByName("Ends"))
			return !now.Before(ends)
		})
		return nil
	}
	if _, err := x.pg.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE ends <= $1", t.name), now); err != nil {
		return fmt.Errorf("delete from %s: %w", t.name, err)
	}
	return nil
}

func (t table[R]) count(ctx context.Context, x tx) (n int, err error) {
	if x.pg == nil {
		return len(x.memory[t.name]), nil
	}
	rows, err := x.pg.Query(ctx, "SELECT count(*) FROM "+t.name)
	if err == nil {
		n, err = pgx.CollectExactlyOneRow(rows, pgx.RowTo[int])
	}
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", t.name, err)
	}
	return n, nil
}

// columns names the columns of a row, in the order of values.
func columns(row any) []string {
	var names []string
	for f := range reflect.TypeOf(row).Fields() {
		names = append(names, f.Tag.Get("db"))
	}
	return names
}

func values(row any) []any {
	var all []any
	for _, v := range reflect.ValueOf(row).Fields() {
		all = append(all, v.Interface())
	}
	return all
}

// text returns the value in a column that holds text.
func text(row any, column string) string {
	for f, v := range reflect.ValueOf(row).Fields() {
		if f.Tag.Get("db") == column {
			return v.String()
		}
	}
	panic("directory: no column " + column)
}

// tables are the rows by table and id.
type tables map[string]map[string]any

// memory keeps the tables of this process. A change works on a copy, which takes
// the place of the tables when it went through.
type memory struct {
	mu     sync.RWMutex
	tables tables
}

func (m *memory) view(_ context.Context, read func(tx) error) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return read(tx{memory: m.tables})
}

func (m *memory) change(_ context.Context, work func(tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := tables{}
	for name, rows := range m.tables {
		next[name] = maps.Clone(rows)
	}
	if err := work(tx{memory: next}); err != nil {
		return err
	}
	m.tables = next
	return nil
}

// postgres keeps the tables in a database.
type postgres struct{ pool *pgxpool.Pool }

// view reads the database as it is at the first question. Nothing can refuse it.
func (p *postgres) view(ctx context.Context, read func(tx) error) error {
	return pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(t pgx.Tx) error {
		return read(tx{pg: t})
	})
}

// change runs in a transaction that the database refuses when another one read
// or wrote the same at that moment. The refused one is run again.
func (p *postgres) change(ctx context.Context, work func(tx) error) error {
	for try := 1; ; try++ {
		err := pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(t pgx.Tx) error {
			return work(tx{pg: t})
		})
		if try == mostTries || !collided(err) {
			return err
		}
	}
}

const mostTries = 10

// collided reports whether a change met another one. Two that add the same row
// can also find out by the unique index.
func collided(err error) bool {
	e, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (e.Code == pgerrcode.SerializationFailure || e.Code == pgerrcode.DeadlockDetected || e.Code == pgerrcode.UniqueViolation)
}
