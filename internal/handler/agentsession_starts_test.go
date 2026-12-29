// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// starts returns the names of what an empty chat offers, with the number of files.
func (f *turnFixture) starts(t *testing.T, query string) []string {
	t.Helper()
	rec := callRoute(t, f.h.GetChatStarts, http.MethodGet, "/x"+query, "")
	wantResponse(t, rec, http.StatusOK, "")
	var starts []agentsession.Start
	if err := json.Unmarshal(rec.Body.Bytes(), &starts, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range starts {
		name := s.Command.Name
		if s.Files > 0 {
			name += " " + strconv.Itoa(s.Files)
		}
		names = append(names, name)
	}
	return names
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func TestChatStarts(t *testing.T) {
	t.Parallel()
	want := func(f *turnFixture, when, query string, names ...string) {
		t.Helper()
		if got := f.starts(t, query); !slices.Equal(got, names) {
			t.Errorf("%s the chat offers %q, want %q", when, got, names)
		}
	}

	empty := t.TempDir()
	put(t, filepath.Join(empty, "README.md"), "# To come")
	want(newTurnFixture(t, []string{empty}), "in a folder without code", "", "begin", "create")

	repo := testrepo.New(t, "main.go", "package main")
	f := newTurnFixture(t, []string{empty, repo}, scriptedTurn{stdout: agentReply("s1", "It parses.")})
	want(f, "in a project that nobody has asked about", "", "explain", "find-bug", "next", "create")
	put(t, filepath.Join(repo, "main.go"), "package main // changed")
	put(t, filepath.Join(repo, "new", "a.go"), "package new")
	want(f, "with changes", "", "review 2", "explain", "find-bug", "next")
	f.sendAccepted(t, map[string]any{"message": "/explain"})
	want(f, "after the first message", "", "review 2", "find-bug", "next", "create")
}

func TestChatStarts_AboutASpec(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := newTurnFixture(t, []string{dir})
	for status, first := range map[string]string{
		"drafted": "break-down", "validated": "dispatch", "complete": "review-impl", "archived": "summarize", "no such status": "break-down",
	} {
		put(t, filepath.Join(dir, "specs", "local", "a.md"), "---\ntitle: A\nstatus: "+status+"\n---\n\n# A\n")
		if got := f.starts(t, "?spec=specs/local/a.md"); got[0] != first {
			t.Errorf("for a spec that is %s the chat offers %q first, want %s", status, got, first)
		}
	}
	wantResponse(t, callRoute(t, f.h.GetChatStarts, http.MethodGet, "/x?spec=specs/none.md", ""), http.StatusNotFound, "spec_not_found")
}

// TestAgentCommands_AboutASpec checks that a chat is offered no command that would be refused.
func TestAgentCommands_AboutASpec(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := newTurnFixture(t, []string{dir})
	commands := func(query string) []string {
		t.Helper()
		rec := callRoute(t, f.h.GetAgentCommands, http.MethodGet, "/x"+query, "")
		wantResponse(t, rec, http.StatusOK, "")
		var names []string
		for _, c := range decodeResponse[[]agentsession.Command](t, rec) {
			names = append(names, c.Name)
		}
		return names
	}
	all := commands("")
	task := "\ndispatched_task_id: 8a5f0c1e-0000-4000-8000-000000000001"
	for _, tc := range []struct{ status, without string }{
		{"vague", "begin diff dispatch review-impl wrapup"},
		{"drafted", "begin diff dispatch review-impl wrapup"},
		{"validated", "begin"},
		{"validated" + task, "begin dispatch"},
		{"complete", "begin break-down dispatch impact refine review-breakdown"},
		{"stale", "begin dispatch wrapup"},
		{"archived", "begin break-down diff dispatch impact refine review-breakdown review-impl validate wrapup"},
	} {
		put(t, filepath.Join(dir, "specs", "local", "a.md"), "---\ntitle: A\nstatus: "+tc.status+"\n---\n\n# A\n")
		got := commands("?spec=specs/local/a.md")
		missing := slices.DeleteFunc(slices.Clone(all), func(name string) bool { return slices.Contains(got, name) })
		if strings.Join(missing, " ") != tc.without {
			t.Errorf("a chat about a spec that is %s is not offered %q, want %q", tc.status, missing, tc.without)
		}
		for _, start := range f.starts(t, "?spec=specs/local/a.md") {
			if !slices.Contains(got, start) {
				t.Errorf("a chat about a spec that is %s begins with %s, which does not fit it", tc.status, start)
			}
		}
	}
	wantResponse(t, callRoute(t, f.h.GetAgentCommands, http.MethodGet, "/x?spec=specs/none.md", ""), http.StatusNotFound, "spec_not_found")
}

// TestChat_CommandAlone checks a message that is a command and nothing else: the agent is
// asked what the command stands for, and the chat is called what its button said.
func TestChat_CommandAlone(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "It parses.")})
	f.sendAccepted(t, map[string]any{"message": "/explain"})
	for _, part := range []string{"Explain this project", "Mermaid", "path/to/file.go:123", "````task"} {
		if prompt := f.agent.launches()[0].Prompt; !strings.Contains(prompt, part) {
			t.Errorf("the agent is not told of %q: %q", part, prompt)
		}
	}
	if name := f.session.Sessions().List(false)[0].Name; name != "Explain this project" {
		t.Errorf("the chat is called %q", name)
	}
}

func TestChat_CommandOnASpecNeedsOne(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	wantResponse(t, f.send(t, map[string]any{"message": "/impact"}), http.StatusUnprocessableEntity, "chat_command_on_spec")
	if n := len(f.agent.launches()); n != 0 {
		t.Errorf("the agent was started %d times", n)
	}
}
