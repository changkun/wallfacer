// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping"
)

func TestWriterOf(t *testing.T) {
	s := newShop(t)
	first := s.land("one", "a.txt", "1 by one\n2 by one\n")
	second := s.land("two", "a.txt", "1 by one\n2 by one\n3 by two\n")
	s.write("a.txt", "0 by a person\n1 by one\n2 by one\n3 by two\n")
	// A landing can have several commits, and the work of another task between them and now.
	base := s.git("rev-parse", "HEAD")
	s.write("a.txt", "0 by a person\n1 by one\n2 by one\n3 by two\n4 by three\n")
	third := s.land("three", "b.txt", "b\n")
	s.work[len(s.work)-1].Base = base
	s.land("four", "c.txt", "c\n")
	if err := os.WriteFile(filepath.Join(s.dir, "a.txt"), []byte("0 by a person\n1 by one\n2 by one\n3 by two\n4 by three\n5 not committed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		what     string
		file     string
		from, to int
		want     shipping.TaskName
	}{
		{what: "a person", file: "a.txt", from: 1, to: 1},
		{what: "one task", file: "a.txt", from: 2, to: 3, want: first},
		{what: "a later task", file: "a.txt", from: 4, to: 4, want: second},
		{what: "an earlier commit of a landing", file: "a.txt", from: 5, to: 5, want: third},
		{what: "two tasks", file: "a.txt", from: 3, to: 4},
		{what: "a person and a task", file: "a.txt", from: 1, to: 2},
		{what: "nobody yet", file: "a.txt", from: 6, to: 6},
		{what: "lines that are not there", file: "a.txt", from: 40, to: 41},
		{what: "no such file", file: "d.txt", from: 1, to: 1},
	} {
		got, ok := shipping.WriterOf(t.Context(), computer.New(), s.dir, tt.file, tt.from, tt.to, s.work)
		if got != tt.want || ok != (tt.want != shipping.TaskName{}) {
			t.Errorf("%s: the lines are by %q (%t), want %q", tt.what, got.Title, ok, tt.want.Title)
		}
	}
}
