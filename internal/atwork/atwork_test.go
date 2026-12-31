// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atwork_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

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
		return agents.Begin(atwork.Piece{Kind: atwork.Note, Name: name, Workspace: workspace}, store.SandboxActivityNote).End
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
	work := agents.Begin(atwork.Piece{Kind: atwork.Draft}, store.SandboxActivityAgentDraft)
	<-changed
	work.End()
	<-changed
	if got := agents.In(""); len(got) != 0 {
		t.Errorf("after all have ended there are %+v", got)
	}
}

// TestWork_Does checks that each action stays for a second, that the last tool is not passed over for
// the thought after it, and that the agent has none once it rests or has ended.
func TestWork_Does(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		agents := atwork.New()
		changed, stop := agents.Watch()
		defer stop()
		rings := 0
		now := func() string {
			select {
			case <-changed:
				rings++
			default:
			}
			all := agents.In("w")
			if len(all) == 0 {
				return "gone"
			}
			switch a := all[0].Action; {
			case a == nil:
				return "nothing"
			case a.Tool == "":
				return "thinks"
			default:
				return a.Tool + " " + a.On
			}
		}
		want := func(what string) {
			t.Helper()
			if got := now(); got != what {
				t.Errorf("the agent does %q, want %q", got, what)
			}
		}
		pass := func(d time.Duration) { time.Sleep(d); synctest.Wait() }
		thinks := func(w *atwork.Work) { w.Does(atwork.Action{Since: time.Now()}) }
		uses := func(w *atwork.Work, tool, on string) { w.Does(atwork.Action{Tool: tool, On: on, Since: time.Now()}) }

		work := agents.Begin(atwork.Piece{Kind: atwork.Task, Workspace: "w"}, store.SandboxActivityImplementation)
		want("nothing")
		thinks(work)
		want("thinks")
		pass(100 * time.Millisecond)
		uses(work, "Read", "a.go")
		uses(work, "Read", "b.go")
		thinks(work)
		thinks(work)
		want("thinks")
		pass(900 * time.Millisecond)
		want("Read b.go")
		pass(time.Second)
		want("thinks")
		if pass(time.Minute); rings != 4 { // it began, and did three things
			t.Errorf("the list has changed %d times, want 4", rings)
		}

		uses(work, "Bash", "make")
		want("Bash make") // at once, after a quiet time
		uses(work, "Read", "c.go")
		work.Rests()
		want("nothing")
		pass(time.Minute)
		want("nothing")

		uses(work, "Bash", "make")
		uses(work, "Read", "c.go")
		work.End()
		uses(work, "Read", "d.go")
		pass(time.Minute)
		want("gone")
	})
}
