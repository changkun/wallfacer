// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package jsonlines_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonlines"
)

func TestRead(t *testing.T) {
	const most = 3 << 20 // more than is read at once
	long := func(length int) string { return `"` + strings.Repeat("x", length-2) + `"` }
	for name, tc := range map[string]struct {
		text    string
		lengths []int // of the values
		skipped []int // the numbers of the lines
	}{
		"nothing":                 {text: ""},
		"empty lines":             {text: "\n\"a\"\n\n\"b\"\n", lengths: []int{1, 1}},
		"no end of the last line": {text: "\"a\"\n\"bc\"", lengths: []int{1, 2}},
		"no end of a last line that is read in pieces": {text: "\"a\"\n" + long(2<<20), lengths: []int{1, 2<<20 - 2}},
		"a line that is no value":                      {text: "\"a\"\n\"b\n\"cde\"\n", lengths: []int{1, 3}, skipped: []int{2}},
		"a line of another kind":                       {text: "\"a\"\n{}\n\"cde\"\n", lengths: []int{1, 3}, skipped: []int{2}},
		"the longest line":                             {text: long(most) + "\n\"b\"\n", lengths: []int{most - 2, 1}},
		"a line that is too long":                      {text: "\"a\"\n" + long(most+1) + "\n\"b\"\n", lengths: []int{1, 1}, skipped: []int{2}},
		"a last line that is too long":                 {text: "\"a\"\n" + long(most+1), lengths: []int{1}, skipped: []int{2}},
		"two lines that are too long":                  {text: long(2*most) + "\n" + long(most+1) + "\n\"b\"", lengths: []int{1}, skipped: []int{1, 2}},
		"a line that ends as on Windows":               {text: "\"a\"\r\n\"b\"\r\n", lengths: []int{1, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "lines")
			if err := os.WriteFile(file, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			var skipped []int
			values, err := jsonlines.Read[string](file, most, func(line int, why error) {
				skipped = append(skipped, line)
				if tooLong := strings.Contains(name, "too long"); why == nil || errors.Is(why, jsonlines.ErrTooLong) != tooLong {
					t.Errorf("line %d is left out: %v", line, why)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			var lengths []int
			for _, v := range values {
				lengths = append(lengths, len(v))
			}
			if !slices.Equal(lengths, tc.lengths) || !slices.Equal(skipped, tc.skipped) {
				t.Errorf("values of the lengths %v without the lines %v, want %v without %v", lengths, skipped, tc.lengths, tc.skipped)
			}
		})
	}
}

func TestRead_WhereNoFileIs(t *testing.T) {
	dir := t.TempDir()
	if values, err := jsonlines.Read[string](filepath.Join(dir, "later"), 100, nil); err != nil || len(values) != 0 {
		t.Errorf("a file that is not there has %v, %v", values, err)
	}
	if values, err := jsonlines.Read[string](dir, 100, nil); err == nil {
		t.Errorf("a folder in the place of a file has %v and no error", values)
	}
}

func TestAppend(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lines")
	for _, v := range []map[string][]string{{"b": nil, "a": {"<x>"}}, {"c": {"two\nlines"}}} {
		if err := jsonlines.Append(file, v); err != nil {
			t.Fatal(err)
		}
	}
	const want = `{"a":["\u003cx\u003e"],"b":null}` + "\n" + `{"c":["two\nlines"]}` + "\n"
	if text, err := os.ReadFile(file); err != nil || string(text) != want {
		t.Errorf("the file has %q, %v, want %q", text, err, want)
	}
	if err := jsonlines.Append(filepath.Join(file, "none"), 1); err == nil {
		t.Error("a line is in a folder that is none")
	}
	if err := jsonlines.Append(file, func() {}); err == nil {
		t.Error("a function is a line")
	}
}
