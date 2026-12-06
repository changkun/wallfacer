// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package jsontest holds the check that a package's JSON types still read and
// write the bytes encoding/json produced for them.
package jsontest

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// RoundTrip reads file, a record of what encoding/json wrote before the tree
// moved to encoding/json/v2. Each line is "<type> <shape> <json>": the name of
// a type, a label for the shape of the value (zero, full, empty and so on) and
// the JSON encoding/json produced for it. RoundTrip decodes each JSON into a
// new value of the named type with jsonopt.Read, encodes that value with
// jsonopt.Write, and fails when the bytes differ from the line's.
//
// A line therefore fails when a field is renamed, when a tag gains or loses
// omitempty or omitzero, or when an option set changes: each is a change to
// files already on disk or to what a client parses. When the change is
// intended, the line is edited to the new bytes in the same commit, which
// puts the format change in front of the reviewer.
//
// types holds a pointer to each type the file may name, as new(T). Every
// listed type must have a line and every line must name a listed type, so a
// type added to the package without a record is reported, and so is a record
// left behind by a removed type.
func RoundTrip(t *testing.T, file string, types ...any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]reflect.Type{}
	for _, p := range types {
		typ := reflect.TypeOf(p).Elem()
		byName[typ.Name()] = typ
	}
	seen := map[string]bool{}
	for n, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		parts := strings.SplitN(line, " ", 3)
		if len(parts) != 3 {
			t.Errorf("%s:%d: want \"<type> <shape> <json>\", got %q", file, n+1, line)
			continue
		}
		name, shape, want := parts[0], parts[1], parts[2]
		typ, ok := byName[name]
		if !ok {
			t.Errorf("%s:%d: the type %s is not in the list this test passes", file, n+1, name)
			continue
		}
		seen[name] = true
		v := reflect.New(typ)
		if err := json.Unmarshal([]byte(want), v.Interface(), jsonopt.Read); err != nil {
			t.Errorf("%s:%d: %s %s does not decode: %v", file, n+1, name, shape, err)
			continue
		}
		got, err := json.Marshal(v.Interface(), jsonopt.Write)
		if err != nil {
			t.Errorf("%s:%d: %s %s does not encode: %v", file, n+1, name, shape, err)
			continue
		}
		if !bytes.Equal(got, []byte(want)) {
			t.Errorf("%s:%d: %s %s reads and writes differently\n was %s\n now %s", file, n+1, name, shape, want, got)
		}
	}
	for name := range byName {
		if !seen[name] {
			t.Errorf("%s holds no line for the type %s", file, name)
		}
	}
}
