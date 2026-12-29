// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// TestCommandRegistry_Commands checks that every command has the words a person reads of it,
// and that the one on its button is short.
func TestCommandRegistry_Commands(t *testing.T) {
	r := NewCommandRegistry()
	cmds := r.Commands()

	for _, c := range cmds {
		if words := len(strings.Fields(c.Label)); words < 1 || words > 2 {
			t.Errorf("command %q has the label %q, want one or two words", c.Name, c.Label)
		}
		if c.Description == "" {
			t.Errorf("command %q has empty description", c.Name)
		}
		if c.Usage == "" {
			t.Errorf("command %q has empty usage", c.Name)
		}
	}
}

// TestCommandRegistry_Expand checks that a command becomes its instruction, with the spec the
// chat is about and the words after the command, and that any other message stays as it is.
func TestCommandRegistry_Expand(t *testing.T) {
	r := NewCommandRegistry()
	const about = "specs/local/foo.md"
	for message, want := range map[string][]string{
		"/summarize":                       {about, "200"},
		"/summarize 100":                   {about, "100"},
		"/break-down":                      {about},
		"/refine":                          {about},
		"/refine focus on the API section": {about, "focus on the API section"},
		"/condense":                        {"specs/ideas.md", "Which ones: those whose `updated` is more than 30 days ago."},
		"/condense all of them":            {"specs/ideas.md", "Which ones: all of them."},
		"hello world":                      nil,
		"/unknown arg":                     nil,
		"/status validated":                nil,
	} {
		got, ok := r.Expand(message, about, nil)
		if ok != (want != nil) || !ok && got != message {
			t.Errorf("Expand(%q) = %q, %v", message, got, ok)
		}
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Errorf("Expand(%q) has no %q: %q", message, part, got)
			}
		}
	}
}

// TestCreate names a new spec after the beginning of what the person asks for, and hands all of
// it to the agent.
func TestCreate(t *testing.T) {
	t.Parallel()
	r := NewCommandRegistry()
	for asked, want := range map[string]struct{ title, file string }{
		"Auth Refactor": {"Auth Refactor", "auth-refactor"},
		"a --help flag for the till command line. Keep the spec very short, under 20 lines.": {
			"a --help flag for the till command line", "a-help-flag-for-the-till-command-line"},
		"Dark mode\n\nIt follows the system.\nEach window can differ.": {"Dark mode", "dark-mode"},
		`The "big one" button, on C:\tmp`:                              {`The "big one" button, on C:\tmp`, "the-big-one-button-on-c-tmp"},
		"Größere Schrift. Für alle.":                                   {"Größere Schrift", "größere-schrift"},
		"深色模式。跟随系统设置。":                                                 {"深色模式", "深色模式"},
	} {
		folder := t.TempDir()
		expanded, ok := r.Expand("/create "+asked, "", spectest.In(folder))
		if !ok || !strings.HasSuffix(expanded, "\n\n"+asked+"\n") {
			t.Errorf("/create %q does not end with what was asked: %q", asked, expanded)
		}
		rest, made, err := CreateNamedSpec(expanded, spectest.In(folder), time.Now())
		if err != nil || made.Path != "specs/default/"+want.file+".md" {
			t.Errorf("/create %q makes %q, %v, want %s", asked, made.Path, err, want.file)
			continue
		}
		if !strings.HasPrefix(rest, "This spec is new.") {
			t.Errorf("/create %q asks the agent %q", asked, rest)
		}
		read, err := spec.ParseFile(filepath.Join(folder, made.Path))
		if err != nil || read.Title != want.title {
			t.Errorf("/create %q has the title %q, %v, want %q", asked, read.Title, err, want.title)
		}
	}
}
