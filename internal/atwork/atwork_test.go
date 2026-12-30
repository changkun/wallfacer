// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atwork_test

import (
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/store"
)

// names returns whom a workspace has at work, in the order of the list.
func names(agents *atwork.Agents, workspace string) []string {
	var found []string
	for _, a := range agents.In(workspace) {
		found = append(found, a.Name)
	}
	return found
}

func TestAgents(t *testing.T) {
	t.Parallel()
	agents := atwork.New()
	begin := func(name, workspace string) (end func()) {
		return agents.Begin(atwork.Piece{Kind: atwork.Note, Name: name, Workspace: workspace}, store.SandboxActivityNote)
	}
	if got := agents.In("a"); got == nil || len(got) != 0 {
		t.Errorf("at first there are %#v, want an empty list, not none", got)
	}
	endFirst := begin("first", "a")
	defer begin("other", "b")()
	defer begin("anywhere", "")()
	defer begin("second", "a")()
	if got, want := names(agents, "a"), []string{"first", "anywhere", "second"}; !slices.Equal(got, want) {
		t.Errorf("at work in a: %q, want %q", got, want)
	}
	if first := agents.In("a")[0]; first.StartedAt.IsZero() || first.Activity != store.SandboxActivityNote {
		t.Errorf("the first is %+v", first)
	}
	endFirst()
	if got, want := names(agents, "a"), []string{"anywhere", "second"}; !slices.Equal(got, want) {
		t.Errorf("after the first has ended there are %q, want %q", got, want)
	}
}

func TestAgents_Watch(t *testing.T) {
	t.Parallel()
	agents := atwork.New()
	changed, stop := agents.Watch()
	defer stop()
	end := agents.Begin(atwork.Piece{Kind: atwork.Draft}, store.SandboxActivityAgentDraft)
	<-changed
	end()
	<-changed
	if got := agents.In(""); len(got) != 0 {
		t.Errorf("after all have ended there are %+v", got)
	}
}
