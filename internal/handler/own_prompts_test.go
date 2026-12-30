// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// ownPrompts is a runner with the prompt files of a person.
type ownPrompts struct {
	runnertest.MockRunner
	files *prompts.Manager
}

func (r *ownPrompts) Prompts() *prompts.Manager { return r.files }

// TestOwnPrompts checks that the prompt files of a person are used wherever a
// request asks an agent: in a chat about specs, and about a task.
func TestOwnPrompts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"spec_system_empty":    "MY SPECS",
		"spec_system_nonempty": "MY OTHER SPECS",
		"task_prompt_refine":   "MY TASK {{.Prompt}}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".tmpl"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newTestHandler(t)
	h.runner = &ownPrompts{files: prompts.NewManager(dir)}

	task, err := h.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "a parser"})
	if err != nil {
		t.Fatal(err)
	}
	withSpec := t.TempDir()
	if err := os.MkdirAll(filepath.Join(withSpec, "specs", "local"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "---\ntitle: S\nstatus: validated\ndepends_on: []\naffects: []\neffort: small\ncreated: 2026-01-01\nupdated: 2026-01-01\nauthor: a\ndispatched_task_id: null\n---\n\n# S\n"
	if err := os.WriteFile(filepath.Join(withSpec, "specs", "local", "s.md"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	chat, err := agentsession.NewConversationStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for want, turn := range map[string]*agentTurn{
		"MY SPECS":         {places: spectest.In(t.TempDir())},
		"MY OTHER SPECS":   {places: spectest.In(withSpec)},
		"MY TASK a parser": {pinnedTask: task.ID.String()},
	} {
		turn.message, turn.store, turn.conversation = "hello", h.store, chat
		turn.drawings, turn.board = h.drawings().CopyFor("chat"), h.deskOf("chat", chat)
		_, refused := h.buildPrompt(t.Context(), turn)
		asked := turn.instructions.Before(turn.prompt)
		if refused != nil || strings.Count(asked, want) != 1 || !strings.HasSuffix(asked, "\n\nhello") || turn.pinnedTask != "" && strings.Count(asked, "a parser") != 1 {
			t.Errorf("the agent is asked %q (%v), want %q in it once", asked, refused, want)
		}
	}
}
