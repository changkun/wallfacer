// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package jsontest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type point struct {
	X int `json:"x"`
	Y int `json:"y,omitzero"`
}

type sealed struct{}

func (sealed) MarshalJSON() ([]byte, error) { return nil, errors.New("sealed") }

// recorder collects the failures RoundTrip reports instead of failing the
// test that runs it.
type recorder struct {
	testing.TB
	failures []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatal(args ...any) {
	r.failures = append(r.failures, fmt.Sprint(args...))
	runtime.Goexit()
}

func failures(t *testing.T, file string, types ...any) []string {
	t.Helper()
	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		RoundTrip(r, file, types...)
	}()
	<-done
	return r.failures
}

func TestRoundTrip(t *testing.T) {
	cases := []struct {
		name   string
		record string
		types  []any
		want   string // part of the one failure expected; empty for none
	}{
		{"unchanged", "point full {\"x\":1,\"y\":2}\npoint zero {\"x\":0}\n", []any{new(point)}, ""},
		{"a zero that is now left out", `point zero {"x":0,"y":0}`, []any{new(point)}, "reads and writes differently"},
		{"a renamed field", `point full {"x":1,"z":2}`, []any{new(point)}, "reads and writes differently"},
		{"a value that no longer decodes", "point full {\"x\":\"one\"}\npoint zero {\"x\":0}", []any{new(point)}, "point full does not decode"},
		{"a value that no longer encodes", `sealed zero {}`, []any{new(sealed)}, "sealed zero does not encode: "},
		{"a line without a value", "point\npoint zero {\"x\":0}", []any{new(point)}, `got "point"`},
		{"a record of a removed type", "line zero {}\npoint zero {\"x\":0}", []any{new(point)}, "the type line is not in the list"},
		{"a type without a record", `point zero {"x":0}`, []any{new(point), new(sealed)}, "holds no line for the type sealed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "wire.txt")
			if err := os.WriteFile(file, []byte(c.record), 0o600); err != nil {
				t.Fatal(err)
			}
			got := failures(t, file, c.types...)
			if c.want == "" {
				if len(got) != 0 {
					t.Errorf("failures = %q, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("failures = %q, want one that says %q", got, c.want)
			}
		})
	}
	if got := failures(t, filepath.Join(t.TempDir(), "missing.txt"), new(point)); len(got) != 1 {
		t.Errorf("failures for a missing record = %q, want one", got)
	}
}
