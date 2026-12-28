// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentgraph"
	"latere.ai/x/wallfacer/internal/agentgraph/graphtest"
)

// testModel is a model that answers without a provider.
func testModel(t *testing.T) agentgraph.ModelConfig {
	t.Helper()
	return agentgraph.ModelConfig{Mode: agentgraph.ModelModeLux, BaseURL: graphtest.ServeModel(t), APIKey: "test-key", Model: "test"}
}

// An agent in this process works with its tools in the folder that it is given, and tells what
// it does while it does it.
func TestRun(t *testing.T) {
	folder := t.TempDir()
	var names, nodes []string
	answer, err := agentgraph.Run(t.Context(), agentgraph.Work{
		ID: "run-1", Agent: "impl", Model: testModel(t), Prompt: "hi > marker.txt", Dir: folder,
		Told: func(ev agentgraph.Event) {
			names = append(names, ev.Name)
			if ev.Node != "" && !slices.Contains(nodes, ev.Node) {
				nodes = append(nodes, ev.Node)
			}
		},
	})
	if err != nil || answer != "The command ran." {
		t.Fatalf("answer %q, %v", answer, err)
	}
	if got, err := os.ReadFile(filepath.Join(folder, "marker.txt")); err != nil || !strings.Contains(string(got), "hi") {
		t.Errorf("the file in the folder has %q, %v", got, err)
	}
	for _, want := range []string{agentgraph.EventBegin, "SessionStart", "AssistantMessage", "PostToolUse", "SessionEnd", agentgraph.EventResult} {
		if !slices.Contains(names, want) {
			t.Errorf("no event %q among %q", want, names)
		}
	}
	if !slices.Equal(nodes, []string{"run-1/impl"}) {
		t.Errorf("the events are of %q", nodes)
	}
}

// Nobody has to listen, and an agent without a name gets one.
func TestRun_WithoutNameAndListener(t *testing.T) {
	if answer, err := agentgraph.Run(t.Context(), agentgraph.Work{ID: "run-1", Model: testModel(t), Prompt: "hi", Dir: t.TempDir()}); err != nil || answer == "" {
		t.Errorf("answer %q, %v", answer, err)
	}
}
