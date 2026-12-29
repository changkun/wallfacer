// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package prompts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOverrideCanUseTheSharedFunctions(t *testing.T) {
	m := NewManager(t.TempDir())
	if err := m.WriteOverride("title", `{{add 2 3}} {{mul 2.0 1.5}} {{sub 2.0 0.5}} {{.Prompt}}`); err != nil {
		t.Fatal(err)
	}
	if got, want := m.Title("fix it"), "5 3 1.5 fix it"; got != want {
		t.Errorf("rendered override = %q, want %q", got, want)
	}
}

// TestOverrideThatFailsToExecuteFallsBack covers an override that parses and
// then names a field the prompt's data does not have.
func TestOverrideThatFailsToExecuteFallsBack(t *testing.T) {
	m := NewManager(t.TempDir())
	if err := m.WriteOverride("title", `{{.NoSuchField}}`); err != nil {
		t.Fatal(err)
	}
	if got, want := m.Title("fix it"), Default.Title("fix it"); got != want {
		t.Errorf("rendered = %q, want the built-in prompt %q", got, want)
	}
}

func TestContentReportsAnOverrideItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "title.tmpl"), 0o755); err != nil {
		t.Fatal(err)
	}
	content, hasOverride, err := NewManager(dir).Content("title")
	if err == nil || !hasOverride || content != "" {
		t.Errorf("Content = %q, %v, %v; want an error and hasOverride", content, hasOverride, err)
	}
}

func TestOverridesNeedAKnownNameAndADirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	withDir := NewManager(t.TempDir())
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"write without a directory", NewManager("").WriteOverride("title", "x"), "no user prompts directory"},
		{"write below a file", NewManager(filepath.Join(file, "prompts")).WriteOverride("title", "x"), "create prompts dir"},
		{"delete without a directory", NewManager("").DeleteOverride("title"), "no user prompts directory"},
		{"delete an unknown name", withDir.DeleteOverride("nope"), `unknown template name "nope"`},
	}
	for _, c := range cases {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, c.err, c.want)
		}
	}
}

// TestOverrideOfAnEarlierVersion covers a test prompt that a person wrote when the changes
// themselves stood in it.
func TestOverrideOfAnEarlierVersion(t *testing.T) {
	m := NewManager(t.TempDir())
	if err := m.WriteOverride("test_verification", `Test {{.OriginalPrompt}}.{{if .Diff}} The changes: {{.Diff}}{{end}}`); err != nil {
		t.Fatal(err)
	}
	if got, want := m.TestVerification(TestData{OriginalPrompt: "it", Changes: "run git diff"}), "Test it. The changes: run git diff"; got != want {
		t.Errorf("rendered override = %q, want %q", got, want)
	}
}
