// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// writers begins a turn in each of these chats, all of which write the specs of a workspace.
func writers(t *testing.T, ws string, chats ...string) map[string]*Writer {
	t.Helper()
	p := New(Config{Folders: func() []string { return []string{ws} }})
	all := map[string]*Writer{}
	for _, chat := range chats {
		turn := begin(t, p, chat)
		all[chat] = turn.Writes(t.Context(), spectest.In(ws))
		t.Cleanup(func() { all[chat].Done(); turn.End() })
	}
	return all
}

// uses has the agent of a turn use a tool on a file.
func (w *Writer) uses(t *testing.T, tool, file string) {
	t.Helper()
	input, err := json.Marshal(map[string]string{"file_path": file})
	if err != nil {
		t.Fatal(err)
	}
	line, err := json.Marshal(harness.Event{Kind: harness.KindToolCallStart, Tool: &harness.ToolCall{Name: tool, Input: input}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.turn.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
}

// TestWriter_KnowsAFileByItsPlace finds the file that a step names from the folder of the
// workspace on, and by the folder that a link leads to. The turn ends first, so a file that it
// did not name is not its own.
func TestWriter_KnowsAFileByItsPlace(t *testing.T) {
	kept := spectest.Repo(t)
	ws := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(kept, ws); err != nil {
		t.Skip("no links here:", err)
	}
	chats := writers(t, ws, "a", "b")
	a := chats["a"]
	for _, file := range []string{"specs/here.md", "specs/there.md", "specs/read.md"} {
		spectest.Write(t, ws, file, "Text.\n")
	}
	a.uses(t, "Write", "specs/here.md")
	a.uses(t, "Edit", filepath.Join(kept, "specs/there.md"))
	a.uses(t, "Read", "specs/read.md")
	a.Settle(t.Context(), nil)
	for file, want := range map[string]bool{"specs/here.md": true, "specs/there.md": true, "specs/read.md": false} {
		if got := a.Wrote(ws, file); got != want {
			t.Errorf("%s is of the turn: %v, want %v", file, got, want)
		}
	}
}

// TestUndo_WhileAnotherChatIsAnswered brings back a spec that a round has deleted. The turn that
// ends last did not write it.
func TestUndo_WhileAnotherChatIsAnswered(t *testing.T) {
	ws := spectest.Repo(t)
	spectest.Write(t, ws, "specs/old.md", "Old.\n")
	spectest.Git(t, ws, "add", "specs")
	spectest.Git(t, ws, "commit", "-q", "-m", "specs")
	turn := writing(t.Context(), t, ws)
	if err := os.Remove(filepath.Join(ws, "specs/old.md")); err != nil {
		t.Fatal(err)
	}
	if n, err := turn.commit(t.Context(), Round{Reply: "Deleted.", Thread: "chat"}, nil); err != nil || n != 1 {
		t.Fatalf("round %d, %v", n, err)
	}

	other := writers(t, ws, "other")["other"]
	if _, err := other.rounds().Undo(t.Context(), spectest.In(ws), "chat"); err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, ws, "specs/new.md", "New.\n")
	other.Settle(t.Context(), nil)
	if other.Wrote(ws, "specs/old.md") || !other.Wrote(ws, "specs/new.md") {
		t.Error("the turn has what the undo brought back, or lacks what it wrote")
	}
}
