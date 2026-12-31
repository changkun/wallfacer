// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// works has the agent of a part, or of the task when name is empty, begin a turn. It returns the
// messages that it is given.
func (s *split) works(t *testing.T, id uuid.UUID) []store.Message {
	t.Helper()
	must(t, s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
	given, err := s.GiveMessages(t.Context(), id, s.task(t, id).Turns+1)
	must(t, err)
	return given
}

// ends has an agent end its turn with an answer, and returns what follows.
func (s *split) ends(t *testing.T, id uuid.UUID, answer string) store.TaskStatus {
	t.Helper()
	s.answers(t, id, answer)
	next, err := s.EndTurn(t.Context(), id, 5)
	must(t, err)
	return next
}

func (s *split) answers(t *testing.T, id uuid.UUID, answer string) {
	t.Helper()
	must(t, s.UpdateTaskResult(t.Context(), id, answer, "sess", "end_turn", s.task(t, id).Turns+1))
	must(t, s.MessagesRead(t.Context(), id))
}

// passes has the agent of a part end its work with an answer, and returns what follows.
func (s *split) passes(t *testing.T, name string) store.TaskStatus {
	t.Helper()
	s.answers(t, s.parts[name], "found it")
	next, err := s.EndPart(t.Context(), s.parts[name])
	must(t, err)
	return next
}

// done has a part that reads begin and end.
func (s *split) done(t *testing.T, name string) {
	t.Helper()
	s.works(t, s.parts[name])
	if next := s.passes(t, name); next != store.TaskStatusDone {
		t.Fatalf("%s is %s, want a part that reads done with its answer", name, next)
	}
}

func (s *split) fails(t *testing.T, name string) {
	t.Helper()
	s.works(t, s.parts[name])
	must(t, s.UpdateTaskResult(t.Context(), s.parts[name], "no such file", "sess", "", 1))
	s.becomes(t, name, store.TaskStatusFailed)
}

// call returns what the lead hears of its parts, or "" when it is not called.
func (s *split) call(t *testing.T) string {
	t.Helper()
	lead := s.task(t, s.lead)
	i := slices.IndexFunc(lead.Inbox, func(m store.Message) bool { return m.About == store.AboutParts && m.Turn == 0 })
	if called := i >= 0; called != lead.IsAsked(5) && lead.Status == store.TaskStatusWaiting {
		t.Errorf("the lead has news of its parts: %v, and goes on: %v", called, !called)
	}
	if i < 0 {
		return ""
	}
	return lead.Inbox[i].Text
}

func (s *split) wantCall(t *testing.T, want ...string) {
	t.Helper()
	got := s.call(t)
	if len(want) == 0 && got != "" {
		t.Errorf("the lead is called with %q, want it asleep", got)
	}
	for _, text := range want {
		if !strings.Contains(got, text) {
			t.Errorf("the lead hears %q, want %q in it", got, text)
		}
	}
}

// asleep is a split whose lead has ended its turn.
func asleep(t *testing.T) *split {
	t.Helper()
	s := newSplit(t)
	s.works(t, s.lead)
	if next := s.ends(t, s.lead, "split"); next != store.TaskStatusWaiting {
		t.Fatalf("the lead is %s, want it waiting", next)
	}
	return s
}

func TestCall_WhenNoPartGoesOn(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	if !s.task(t, s.lead).WaitsForParts() {
		t.Error("the task does not wait for its parts, which can begin")
	}
	s.done(t, "first")
	s.wantCall(t)
	s.done(t, "second")
	s.wantCall(t)
	s.done(t, "last")
	s.wantCall(t, "- first is done.\n- second is done.\n- last is done.")
	if s.task(t, s.lead).WaitsForParts() {
		t.Error("the task waits for parts that are done")
	}

	was := s.call(t)
	s.open(t)
	if got := s.call(t); got != was {
		t.Errorf("after a restart the lead hears %q, want %q", got, was)
	}
	if given := s.works(t, s.lead); len(given) != 1 || given[0].Text != was {
		t.Errorf("the lead was given %+v, want the news", given)
	}
	s.ends(t, s.lead, "all done")
	s.wantCall(t)
}

// A part that cannot go on calls its lead while others work. What the lead leaves as it is, it
// hears of once more, and then its person has to decide.
func TestCall_ForAPartThatStandsStill(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	s.works(t, s.parts["first"])
	s.fails(t, "second")
	s.wantCall(t, `- second has failed: "no such file"`, "Not begun yet: last waits for first and second.")
	s.works(t, s.lead)
	s.ends(t, s.lead, "I shall see")
	s.wantCall(t) // first works

	s.passes(t, "first")
	s.wantCall(t, "- first is done.")
	s.works(t, s.lead)
	s.ends(t, s.lead, "well")
	s.wantCall(t, "none of them goes on by itself:\n\n- second has failed: \"no such file\"\n- last waits for second.")
	s.works(t, s.lead)
	s.ends(t, s.lead, "I cannot do it")
	s.wantCall(t)
	if lead := s.task(t, s.lead); lead.WaitsForParts() || lead.Parts.Open() != 2 {
		t.Errorf("the task waits for its parts: %v with %d open, want it to wait for its person with 2", lead.WaitsForParts(), lead.Parts.Open())
	}
}

// A failure that passes by itself is no reason to call the lead.
func TestCall_NotForAPartThatIsTriedAgain(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	must(t, s.SetTaskFailureCategory(t.Context(), s.parts["first"], store.FailureCategoryContainerCrash))
	s.becomes(t, "first", store.TaskStatusFailed)
	s.wantCall(t)
	must(t, s.AutoRetryTask(t.Context(), s.parts["first"]))
	if ready := s.ReadyParts(t.Context()); len(ready) != 2 || ready[0].Part.Name != "first" {
		t.Errorf("%d parts can begin, want first again and second", len(ready))
	}
}

// What a lead does in its turn can be an answer to news that it has not read.
func TestCall_IsTakenBackByANewPlan(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	s.works(t, s.lead)
	for _, name := range []string{"first", "second", "last"} {
		s.done(t, name)
	}
	s.wantCall(t, "- last is done.")
	must(t, s.SplitWork(t.Context(), s.lead, store.Split{Add: []store.TaskCreateOptions{{
		Prompt: "more", Kind: store.TaskKindPart, Part: &store.Part{Lead: s.lead, Name: "more", Reads: true},
	}}}))
	s.wantCall(t)
	if next := s.ends(t, s.lead, "one more"); next != store.TaskStatusWaiting {
		t.Errorf("the lead is %s, want it asleep", next)
	}
	s.parts["more"] = s.PartsOf(t.Context(), s.lead)[3].ID
	s.done(t, "more")
	s.wantCall(t, "- first is done.", "- more is done.")
}

// News that an agent was given and has not answered to is told to the next one.
func TestCall_AfterTheLeadHasFailed(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	for _, name := range []string{"first", "second", "last"} {
		s.done(t, name)
	}
	s.works(t, s.lead)
	must(t, s.SetTaskFailureCategory(t.Context(), s.lead, store.FailureCategoryContainerCrash))
	must(t, s.ForceUpdateTaskStatus(t.Context(), s.lead, store.TaskStatusFailed))
	must(t, s.AutoRetryTask(t.Context(), s.lead))
	s.wantCall(t, "- first is done.")
}

// A question of a part calls its lead by itself, and the answer has the part go on.
func TestCall_ByAQuestion(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	first := s.parts["first"]
	s.works(t, first)
	question := uuid.New()
	must(t, s.Send(t.Context(), first, s.lead, store.Message{ID: question, Asks: true, Text: "Which separator?"}))
	if next := s.passes(t, "first"); next != store.TaskStatusWaiting {
		t.Fatalf("the part is %s, want it waiting for the answer", next)
	}
	s.done(t, "second")
	lead := s.task(t, s.lead)
	if !lead.IsAsked(5) || len(lead.Inbox) != 2 || lead.Inbox[0].From.Part != "first" || strings.Contains(lead.Inbox[1].Text, "blocked") {
		t.Errorf("the lead has %+v, want the question of first and that second is done", lead.Inbox)
	}
	s.works(t, s.lead)
	s.ends(t, s.lead, "I shall think about it")
	s.wantCall(t, "- first waits for your answer to its question.\n- last waits for first.")
	s.works(t, s.lead)
	must(t, s.Send(t.Context(), s.lead, first, store.Message{ID: uuid.New(), Answers: question, Text: "A comma."}))
	if part := s.task(t, first); !part.IsAsked(1) || part.Inbox[0].From.Part != "lead" || part.Inbox[0].Aside {
		t.Errorf("the part has %+v, want the answer of its lead, on which it goes on", part.Inbox)
	}
	if next := s.ends(t, s.lead, "answered"); next != store.TaskStatusWaiting {
		t.Errorf("the lead is %s, want it asleep", next)
	}
	s.wantCall(t)
}

// What a lead writes to a part has it go on, as often as it does and also when it has failed. A
// part that has ended says so itself.
func TestSend_BetweenALeadAndAPart(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	first := s.parts["first"]
	s.works(t, first)
	for i, stands := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusWaiting, store.TaskStatusWaiting, store.TaskStatusFailed} {
		must(t, s.MessagesRead(t.Context(), first))
		must(t, s.ForceUpdateTaskStatus(t.Context(), first, stands))
		must(t, s.Send(t.Context(), s.lead, first, store.Message{ID: uuid.New(), Text: "Look again."}))
		woke, err := s.Wake(t.Context(), first, func(part *store.Task) bool { return part.IsAsked(1) })
		if must(t, err); !woke {
			t.Fatalf("the part does not go on after message %d: %+v", i+1, s.task(t, first))
		}
		if given := s.works(t, first); len(given) != 1 || given[0].Aside {
			t.Errorf("the part was given %+v", given)
		}
	}
	must(t, s.Send(t.Context(), first, s.lead, store.Message{ID: uuid.New(), Text: "By the way."}))
	if inbox := s.task(t, s.lead).Inbox; len(inbox) != 1 || inbox[0].Aside {
		t.Errorf("the lead has %+v, want what it can read with its next turn", inbox)
	}
}

// Six calls without a person end in a pause, a part that its lead writes to has none.
func TestCall_HasTheLimitOfTurnsWithoutAPerson(t *testing.T) {
	t.Parallel()
	for name, happens := range map[string]func(s *split) error{
		"a part has failed": func(s *split) error { s.fails(t, "first"); return nil },
		"a part cannot be merged": func(s *split) error {
			_, err := s.Post(t.Context(), s.lead, store.Message{From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutMerge, Text: "commit first"})
			return err
		},
	} {
		s := asleep(t)
		s.goesOnAlone(t, 5)
		must(t, happens(s))
		if lead := s.task(t, s.lead); lead.IsAsked(5) || !lead.IsPaused(5) || !lead.IsAsked(6) {
			t.Errorf("%s: after %d turns the lead goes on: %v, is paused: %v, want a pause", name, lead.Alone, lead.IsAsked(5), lead.IsPaused(5))
		}
	}
}

// goesOnAlone has the lead have some turns that its person has not asked for.
func (s *split) goesOnAlone(t *testing.T, turns int) {
	t.Helper()
	for range turns {
		_, err := s.Post(t.Context(), s.lead, store.Message{From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutRestart, Text: "again"})
		must(t, err)
		woke, err := s.Wake(t.Context(), s.lead, func(task *store.Task) bool { return task.IsAsked(turns) })
		if must(t, err); !woke {
			t.Fatal("the lead does not go on")
		}
		s.works(t, s.lead)
		s.ends(t, s.lead, "looked")
	}
}

// Stop ends the work of all, also while only the parts work. The lead has them go on again.
func TestStopTurn_OfATaskWithParts(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	s.works(t, s.parts["first"])
	must(t, s.StopTurn(t.Context(), s.lead))
	if next := s.ends(t, s.parts["first"], "half"); next != store.TaskStatusWaiting {
		t.Errorf("the part that worked is %s, want it to wait", next)
	}
	if ready := s.ReadyParts(t.Context()); len(ready) != 0 {
		t.Errorf("%d parts can begin, want none after a stop", len(ready))
	}
	lead := s.task(t, s.lead)
	if lead.IsAsked(5) || lead.WaitsForParts() || !lead.IsStopped() {
		t.Error("the task goes on, want it to wait for its person")
	}
	if text := lead.Inbox[0].Text; !strings.Contains(text, "- first was stopped by the person.\n- second was stopped by the person.") {
		t.Errorf("the lead hears %q, want which parts were stopped", text)
	}
	s.works(t, s.lead)
	must(t, s.SplitWork(t.Context(), s.lead, store.Split{Change: []store.PartChange{s.same(t, "first"), s.same(t, "second")}}))
	if first := s.task(t, s.parts["first"]); !first.IsAsked(0) || !s.CanBegin(s.task(t, s.parts["second"])) {
		t.Errorf("the parts that the lead has named do not go on: %+v", first.Inbox)
	}

	must(t, s.CancelTask(t.Context(), s.lead))
	if err := s.StopTurn(t.Context(), s.lead); err == nil {
		t.Error("a task that is over was stopped")
	}
}

// Between the end of the last part and the next turn of its agent a task has none that goes on.
func TestStopTurn_BeforeTheAgentGoesOnAfterItsParts(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	for _, name := range []string{"first", "second"} {
		must(t, s.CancelTask(t.Context(), s.parts[name]))
	}
	if lead := s.task(t, s.lead); lead.Parts.Going != 0 || !lead.IsAsked(5) {
		t.Fatalf("%d parts go on, asked %t, want a task whose agent is called", lead.Parts.Going, lead.IsAsked(5))
	}
	must(t, s.StopTurn(t.Context(), s.lead))
	if lead := s.task(t, s.lead); lead.IsAsked(5) || !lead.IsStopped() {
		t.Error("the task goes on, want it to wait for its person")
	}
	if err := s.StopTurn(t.Context(), s.lead); !errors.Is(err, store.ErrNotWorking) {
		t.Errorf("a second stop: %v", err)
	}
}

// same is a change of a part to what it is.
func (s *split) same(t *testing.T, name string) store.PartChange {
	t.Helper()
	p := s.task(t, s.parts[name])
	return store.PartChange{ID: p.ID, Prompt: p.Prompt, Criteria: p.Criteria, FlowID: p.FlowID, DependsOn: p.DependsOn, Part: *p.Part}
}

func TestSplitWork_ChangesWhatCanChange(t *testing.T) {
	t.Parallel()
	s := newSplit(t)
	s.add(t, "over")
	s.done(t, "over")
	s.works(t, s.lead)
	s.works(t, s.parts["first"])
	s.fails(t, "second")
	change := func(name string) store.PartChange {
		c := s.same(t, name)
		c.Prompt, c.FlowID, c.DependsOn, c.Part.Small = "do "+name+" better", "agent/writer", nil, true
		return c
	}
	split := store.Split{Turn: 2, Why: "It was too much.", Change: []store.PartChange{change("first"), change("second"), change("last"), change("over")}}
	must(t, s.SplitWork(t.Context(), s.lead, split))
	for name, want := range map[string]struct {
		flow  string
		after int
		told  int
	}{
		"first":  {"", 0, 1},             // it works, on what it has begun with
		"second": {"agent/writer", 0, 1}, // it goes on with another agent
		"last":   {"agent/writer", 0, 0}, // nobody has read what it was
	} {
		got := s.task(t, s.parts[name])
		if got.Prompt != "do "+name+" better" || got.FlowID != want.flow || got.Part.Small != (want.flow != "") || len(got.Inbox) != want.told {
			t.Errorf("%s has the agent %q, small: %v, and %d messages with %q", name, got.FlowID, got.Part.Small, len(got.Inbox), got.Prompt)
		}
	}
	if over := s.task(t, s.parts["over"]); over.Prompt != "do over" || over.Status != store.TaskStatusDone {
		t.Errorf("the part that is done is %s with %q now", over.Status, over.Prompt)
	}
	plan := s.task(t, s.lead).Plan
	if len(plan) != 1 || !slices.Equal(plan[0].Changed, []string{"first", "second", "last"}) || plan[0].Why != "It was too much." || plan[0].Turn != 2 {
		t.Errorf("the plan has %+v, want one change of three parts", plan)
	}

	must(t, s.SplitWork(t.Context(), s.lead, store.Split{Change: []store.PartChange{s.same(t, "first"), s.same(t, "last")}}))
	if got := s.task(t, s.lead).Plan; len(got) != 1 {
		t.Errorf("the same again is in the plan as %+v", got[1:])
	}
}

// The lead does not hear of what it has cancelled itself, and hears of what its person has.
func TestSplitWork_Cancels(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	s.works(t, s.lead)
	s.done(t, "first")
	must(t, s.SplitWork(t.Context(), s.lead, store.Split{Cancel: []uuid.UUID{s.parts["second"], s.parts["first"]}}))
	if got := s.task(t, s.lead); !slices.Equal(got.Plan[0].Cancelled, []string{"second"}) || got.Parts.All != 2 {
		t.Errorf("the plan has %+v and %d parts count, want second cancelled and 2", got.Plan, got.Parts.All)
	}
	if got := s.call(t); strings.Contains(got, "second is") || strings.Contains(got, "second was") || !strings.Contains(got, "last waits for second, which was cancelled") {
		t.Errorf("the lead hears %q, want that last waits in vain", got)
	}
	must(t, s.CancelTask(t.Context(), s.parts["last"]))
	s.wantCall(t, "- last was cancelled by the person.")
}

// Work that was accepted before does not land while a part of it is open.
func TestEndTurn_WithOpenParts(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	must(t, s.Accept(t.Context(), s.lead, store.Acceptance{By: store.TriggerUser}))
	must(t, s.ForceUpdateTaskStatus(t.Context(), s.lead, store.TaskStatusInProgress))
	if next, err := s.EndTurn(t.Context(), s.lead, 5); err != nil || next != store.TaskStatusWaiting {
		t.Errorf("the task is %s (%v), want it to wait for its parts", next, err)
	}
}

// Nobody reads what is written to a part that is over.
func TestPost_ToAPartThatIsOver(t *testing.T) {
	t.Parallel()
	s := asleep(t)
	s.done(t, "first")
	if _, err := s.Post(t.Context(), s.parts["first"], store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "more"}); err == nil {
		t.Error("a part that is done took a message")
	}
}
