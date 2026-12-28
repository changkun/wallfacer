// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package tables

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"
)

// memory keeps the tables of this process. A change works on a copy, which takes
// the place of the tables when it went through.
type memory struct {
	mu     sync.RWMutex
	tables inMemory
}

// NewMemory returns a store that is empty at each start. It is for trying the
// server out.
func NewMemory() Store { return &memory{tables: inMemory{}} }

func (m *memory) View(_ context.Context, read func(Rows) error) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return read(m.tables)
}

func (m *memory) Change(_ context.Context, work func(Rows) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := inMemory{}
	for name, rows := range m.tables {
		next[name] = maps.Clone(rows)
	}
	if err := work(next); err != nil {
		return err
	}
	m.tables = next
	return nil
}

// inMemory has the rows by table and id.
type inMemory map[string]map[string]any

func (all inMemory) Find(_ context.Context, table string, like reflect.Type, column, value string) ([]any, error) {
	var found []any
	for _, row := range all[table] {
		if text(row, column) == value {
			found = append(found, as(like, row))
		}
	}
	return found, nil
}

// as returns a row with the columns that the type like has.
func as(like reflect.Type, row any) any {
	all := reflect.ValueOf(row)
	if all.Type() == like {
		return row
	}
	part := reflect.New(like).Elem()
	for f, to := range part.Fields() {
		to.Set(valueIn(all, f.Tag.Get("db")))
	}
	return part.Interface()
}

func (all inMemory) Put(_ context.Context, table string, row any) error {
	if all[table] == nil {
		all[table] = map[string]any{}
	}
	all[table][text(row, "id")] = row
	return nil
}

func (all inMemory) Remove(_ context.Context, table, column, value string) error {
	maps.DeleteFunc(all[table], func(_ string, row any) bool { return text(row, column) == value })
	return nil
}

func (all inMemory) RemoveOld(_ context.Context, table string, now time.Time) error {
	maps.DeleteFunc(all[table], func(_ string, row any) bool {
		ends, _ := reflect.TypeAssert[time.Time](reflect.ValueOf(row).FieldByName("Ends"))
		return !now.Before(ends)
	})
	return nil
}

func (all inMemory) Count(_ context.Context, table string) (int, error) { return len(all[table]), nil }

func (all inMemory) News(ctx context.Context, table string, like reflect.Type, column, value string, after int64, now time.Time) ([]any, error) {
	found, err := all.Find(ctx, table, like, column, value)
	return slices.DeleteFunc(found, func(row any) bool {
		of := reflect.ValueOf(row)
		leaves, _ := reflect.TypeAssert[time.Time](of.FieldByName("Leaves"))
		return of.FieldByName("Revision").Int() <= after || !now.Before(leaves)
	}), err
}

// text returns the value in a column that holds text.
func text(row any, column string) string { return valueIn(reflect.ValueOf(row), column).String() }

func valueIn(row reflect.Value, column string) reflect.Value {
	of := columnOf{row.Type(), column}
	field, known := columns.Load(of)
	if !known {
		field, _ = columns.LoadOrStore(of, of.field())
	}
	index, _ := field.([]int)
	return row.FieldByIndex(index)
}

// A columnOf is a column of the rows with a type.
type columnOf struct {
	row  reflect.Type
	name string
}

// columns has the field of each [columnOf], because each look at a table asks for it with
// each row.
var columns sync.Map

func (c columnOf) field() []int {
	for f := range c.row.Fields() {
		if f.Tag.Get("db") == c.name {
			return f.Index
		}
	}
	panic("tables: no column " + c.name)
}
