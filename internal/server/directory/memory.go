// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"maps"
	"reflect"
	"sync"
	"time"
)

// memory keeps the tables of this process. A change works on a copy, which takes
// the place of the tables when it went through.
type memory struct {
	mu     sync.RWMutex
	tables tables
}

func (m *memory) view(_ context.Context, read func(tx) error) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return read(tx{m.tables})
}

func (m *memory) change(_ context.Context, work func(tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := tables{}
	for name, rows := range m.tables {
		next[name] = maps.Clone(rows)
	}
	if err := work(tx{next}); err != nil {
		return err
	}
	m.tables = next
	return nil
}

// tables are the rows by table and id.
type tables map[string]map[string]any

func (all tables) find(_ context.Context, table string, _ reflect.Type, column, value string) ([]any, error) {
	var found []any
	for _, row := range all[table] {
		if text(row, column) == value {
			found = append(found, row)
		}
	}
	return found, nil
}

func (all tables) put(_ context.Context, table string, row any) error {
	if all[table] == nil {
		all[table] = map[string]any{}
	}
	all[table][text(row, "id")] = row
	return nil
}

func (all tables) remove(_ context.Context, table, column, value string) error {
	maps.DeleteFunc(all[table], func(_ string, row any) bool { return text(row, column) == value })
	return nil
}

func (all tables) removeOld(_ context.Context, table string, now time.Time) error {
	maps.DeleteFunc(all[table], func(_ string, row any) bool {
		ends, _ := reflect.TypeAssert[time.Time](reflect.ValueOf(row).FieldByName("Ends"))
		return !now.Before(ends)
	})
	return nil
}

func (all tables) count(_ context.Context, table string) (int, error) { return len(all[table]), nil }

// text returns the value in a column that holds text.
func text(row any, column string) string {
	for f, v := range reflect.ValueOf(row).Fields() {
		if f.Tag.Get("db") == column {
			return v.String()
		}
	}
	panic("directory: no column " + column)
}
