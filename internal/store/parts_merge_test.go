// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
)

// writers is a split whose lead sleeps, with the parts "import" and "export" that change files.
func writers(t *testing.T) *split {
	t.Helper()
	s := asleep(t)
	for _, name := range []string{"import", "export"} {
		s.addPart(t, store.Part{Lead: s.lead, Name: name, Review: hooks.OneReviewer})
	}
	for _, name := range []string{"first", "second", "last"} {
		s.done(t, name)
	}
	return s
}

func (s *split) toMerge(t *testing.T, name string) uuid.UUID {
	t.Helper()
	s.works(t, s.parts[name])
	if next := s.passes(t, name); next != store.TaskStatusCommitting {
		t.Fatalf("%s is %s, want its work to be merged next", name, next)
	}
	return s.parts[name]
}

func (s *split) wakes(t *testing.T, name string) bool {
	t.Helper()
	woke, err := s.Wake(t.Context(), s.parts[name], func(task *store.Task) bool { return task.HasNews() || task.IsAsked(5) })
	must(t, err)
	return woke
}

// The work of a part is with that of its lead before the part is done, and what was there first
// goes first. When it has brought something, the lead has its turns without a person again.
func TestPartMerged(t *testing.T) {
	t.Parallel()
	s := writers(t)
	export, imports := s.toMerge(t, "export"), s.toMerge(t, "import")
	if got := idsOf(s.PartsToMerge(t.Context(), s.lead)); !slices.Equal(got, []uuid.UUID{export, imports}) {
		t.Errorf("the parts to merge are %v, want export and import", got)
	}
	s.wantCall(t)
	if lead := s.task(t, s.lead); !lead.WaitsForParts() || lead.Parts.Done != 3 {
		t.Errorf("the task waits for its parts: %v, with %d done", lead.WaitsForParts(), lead.Parts.Done)
	}
	alone := func() int { return s.task(t, s.lead).Alone }
	s.goesOnAlone(t, 2)
	must(t, s.PartMerged(t.Context(), export, false))
	if alone() != 2 {
		t.Error("a part that has changed nothing brings the task further")
	}
	must(t, s.LandedIn(t.Context(), imports, "/app", store.LandedCommits{Base: "a1", Tip: "b2"}))
	must(t, s.PartMerged(t.Context(), imports, true))
	if part := s.task(t, imports); alone() != 0 || part.Status != store.TaskStatusDone || part.CommitHashes["/app"] != "b2" {
		t.Errorf("the lead has had %d turns alone, and the part is %s at %v", alone(), part.Status, part.CommitHashes)
	}
	s.wantCall(t, "- import is done.\n- export is done.")
	if err := s.PartMerged(t.Context(), imports, true); !errors.Is(err, store.ErrNotLanding) {
		t.Errorf("a part that is done is merged again: %v", err)
	}
}

// Work that does not fit goes back to its agent, which goes on at once, until it has come back too
// often. Then the lead decides, and what it writes counts as a new beginning.
func TestReturnPart(t *testing.T) {
	t.Parallel()
	s := writers(t)
	s.becomes(t, "import", store.TaskStatusCancelled)
	for n := 1; n <= 2; n++ {
		id := s.toMerge(t, "export")
		must(t, s.ReturnPart(t.Context(), id, "both change a.go", map[string]string{"/app": "c3"}, 2))
		part := s.task(t, id)
		if part.Status != store.TaskStatusWaiting || part.Part.Returns != n || part.BaseCommitHashes["/app"] != "c3" {
			t.Errorf("return %d: the part is %s after %d, on %v", n, part.Status, part.Part.Returns, part.BaseCommitHashes)
		}
		if part.IsAsked(5) != (n < 2) {
			t.Errorf("return %d: the part goes on by itself: %v", n, part.IsAsked(5))
		}
	}
	s.wantCall(t, "- export is blocked, because its work did not fit that of the task several times")

	_, err := s.Post(t.Context(), s.parts["export"], store.Message{From: store.Sender{Kind: store.FromTask, Task: s.lead}, Text: "leave a.go"})
	must(t, err)
	if !s.wakes(t, "export") || s.task(t, s.parts["export"]).Part.Returns != 0 {
		t.Error("the part does not begin again with what its lead has written")
	}
	if given, err := s.GiveMessages(t.Context(), s.parts["export"], 3); err != nil || len(given) != 2 || given[0].Text != "both change a.go" {
		t.Errorf("the agent is given %+v (%v), want also why its work came back", given, err)
	}
	if err := s.ReturnPart(t.Context(), s.parts["export"], "late", nil, 2); !errors.Is(err, store.ErrNotLanding) {
		t.Errorf("a part that works comes back: %v", err)
	}
}

func TestBlockPart(t *testing.T) {
	t.Parallel()
	s := writers(t)
	id := s.toMerge(t, "export")
	must(t, s.BlockPart(t.Context(), id, "the disk is full", map[string]string{"/app": "c3"}))
	if part := s.task(t, id); part.IsAsked(5) || part.Part.Returns != 0 || part.BaseCommitHashes["/app"] != "c3" {
		t.Errorf("the part goes on: %v, after %d returns, on %v", part.IsAsked(5), part.Part.Returns, part.BaseCommitHashes)
	}
	s.wantCall(t, "- export is blocked, because its work cannot be committed or merged")
}

// A review that could not run says nothing about the work, and the lead hears which it was.
func TestEndTurn_OfAPartThatCouldNotBeReviewed(t *testing.T) {
	t.Parallel()
	s := writers(t)
	id := s.parts["export"]
	s.works(t, id)
	run, err := s.BeginHook(t.Context(), id, store.HookRun{Kind: hooks.Review, Moment: hooks.Landing, Of: string(hooks.Review)})
	must(t, err)
	must(t, s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: hooks.Impossible}))
	if next := s.ends(t, id, "done"); next != store.TaskStatusWaiting {
		t.Errorf("the part is %s, want it to wait for its lead", next)
	}
	s.wantCall(t, "- export is blocked, because its review could not run")
}

// A part whose agent has a question or news is not over, whatever its work has passed.
func TestEndPart_WhenItIsNotOver(t *testing.T) {
	t.Parallel()
	s := writers(t)
	for name, tt := range map[string]struct {
		happens func(id uuid.UUID) error
		want    store.TaskStatus
	}{
		"import": {func(id uuid.UUID) error {
			_, err := s.Post(t.Context(), id, store.Message{From: store.Sender{Kind: store.FromTask, Task: s.lead}, Text: "also version 1"})
			return err
		}, store.TaskStatusInProgress},
		"export": {func(id uuid.UUID) error { return s.StopTurn(t.Context(), id) }, store.TaskStatusWaiting},
	} {
		s.works(t, s.parts[name])
		s.answers(t, s.parts[name], "done")
		must(t, tt.happens(s.parts[name]))
		if next, err := s.EndPart(t.Context(), s.parts[name]); err != nil || next != tt.want {
			t.Errorf("%s is %s (%v), want %s", name, next, err, tt.want)
		}
	}
}

// Three failed reviews block a part, and its lead can have it try again as often.
func TestEndHooksFailed_OfAPart(t *testing.T) {
	t.Parallel()
	s := writers(t)
	s.becomes(t, "import", store.TaskStatusCancelled)
	id := s.parts["export"]
	for n, want := range []store.TaskStatus{store.TaskStatusInProgress, store.TaskStatusWaiting} {
		s.works(t, id)
		s.answers(t, id, "done")
		if next, err := s.EndHooksFailed(t.Context(), id, "a.go is wrong", 2); err != nil || next != want {
			t.Errorf("after review %d the part is %s (%v), want %s", n+1, next, err, want)
		}
	}
	s.wantCall(t, "- export is blocked, because its work has failed its review several times")
	_, err := s.Post(t.Context(), id, store.Message{From: store.Sender{Kind: store.FromTask, Task: s.lead}, Text: "a.go is right as it was"})
	must(t, err)
	if !s.wakes(t, "export") || s.task(t, id).HookRounds != 0 {
		t.Errorf("the part has had %d reviews, want it to begin again", s.task(t, id).HookRounds)
	}
}

// The work of a part that is tried again is on the commit of the lead that it was put on.
func TestRetry_OfAPart(t *testing.T) {
	t.Parallel()
	s := writers(t)
	id := s.toMerge(t, "export")
	must(t, s.ReturnPart(t.Context(), id, "both change a.go", map[string]string{"/app": "c3"}, 3))
	for _, again := range []struct {
		fresh bool
		base  string
	}{{false, "c3"}, {true, ""}} {
		s.becomes(t, "export", store.TaskStatusFailed)
		must(t, s.ResetTaskForRetry(t.Context(), id, "do export", again.fresh))
		if got := s.task(t, id); got.BaseCommitHashes["/app"] != again.base || got.Part.Returns != 0 {
			t.Errorf("from the beginning: %v: its work is on %v after %d returns, want %q and none", again.fresh, got.BaseCommitHashes, got.Part.Returns, again.base)
		}
	}
}
