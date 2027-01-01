// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place/computer"
)

func newTestSpec(path string) *Spec {
	return &Spec{
		Title:   "Test Spec",
		Status:  StatusValidated,
		Effort:  EffortSmall,
		Created: Date{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		Updated: Date{time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		Author:  "test",
		Path:    path,
		Body:    "# Test\n\nSome content.",
	}
}

// findings names what the rules found, as "severity rule", in order.
func findings(results []Result) []string {
	var got []string
	for _, r := range results {
		got = append(got, string(r.Severity)+" "+r.Rule)
	}
	slices.Sort(got)
	return got
}

// TestValidateSpec checks what each rule that concerns one spec finds, and what it leaves
// alone. The repository holds specs/dep.md and nothing else.
func TestValidateSpec(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "specs", "dep.md"), []byte("---\ntitle: Dep\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	task := "550e8400-e29b-41d4-a716-446655440000"
	for name, tc := range map[string]struct {
		change func(*Spec)
		parent bool
		want   []string
	}{
		"valid":    {func(*Spec) {}, false, nil},
		"no title": {func(s *Spec) { s.Title = "" }, false, []string{"error required-fields"}},
		"nothing filled in": {func(s *Spec) { *s = Spec{Path: s.Path} }, false, []string{
			"error required-fields", "error required-fields", "error required-fields",
			"error required-fields", "error required-fields", "error required-fields",
		}},
		"unknown status": {func(s *Spec) { s.Status = "bogus" }, false, []string{"error valid-status"}},
		"unknown effort": {func(s *Spec) { s.Effort = "bogus" }, false, []string{"error valid-effort"}},
		"updated before it was created": {func(s *Spec) {
			s.Updated = Date{time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)}
		}, false, []string{"error date-ordering"}},
		"depends on itself": {func(s *Spec) { s.DependsOn = []string{s.Path} }, false,
			[]string{"error depends-on-exist", "error no-self-dependency"}},
		"depends on a spec that is there": {func(s *Spec) { s.DependsOn = []string{"specs/dep.md"} }, false, nil},
		"depends on a missing spec": {func(s *Spec) { s.DependsOn = []string{"specs/nonexistent.md"} }, false,
			[]string{"error depends-on-exist"}},
		"a task for a leaf":                   {func(s *Spec) { s.DispatchedTaskID = &task }, false, nil},
		"a task for a parent":                 {func(s *Spec) { s.DispatchedTaskID = &task }, true, []string{"error dispatch-consistency"}},
		"affects a missing path":              {func(s *Spec) { s.Affects = []string{"internal/gone/"} }, false, []string{"warning affects-exist"}},
		"archived and affects a missing path": {func(s *Spec) { s.Status, s.Affects = StatusArchived, []string{"internal/gone/"} }, false, nil},
		"drafted and empty":                   {func(s *Spec) { s.Status, s.Body = StatusDrafted, "" }, false, []string{"warning body-not-empty"}},
		"vague and empty":                     {func(s *Spec) { s.Status, s.Body = StatusVague, "" }, false, nil},
		"archived and empty":                  {func(s *Spec) { s.Status, s.Body = StatusArchived, "" }, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestSpec("local/test.md")
			tc.change(s)
			if got := findings(validateSpec(s, In(computer.New(), repo, Usual), !tc.parent, nil)); !slices.Equal(got, tc.want) {
				t.Errorf("found %q, want %q", got, tc.want)
			}
		})
	}
}
