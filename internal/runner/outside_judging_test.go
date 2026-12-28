// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"fmt"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// worked lists the steps of a task as "agent outcome", with who caused one after "<".
func (b *bench) worked(task *store.Task) string {
	b.t.Helper()
	var steps []string
	for i, s := range b.task(task).Steps {
		if s.Turn != i+1 || s.Started.IsZero() || s.Ended.Before(s.Started) {
			b.t.Errorf("step %d is %+v", i+1, s)
		}
		line := s.Agent + " " + string(s.Outcome)
		if s.From != "" {
			line += " < " + s.From
		}
		steps = append(steps, line)
	}
	return strings.Join(steps, ", ")
}

const checked = "  - agent_slug: writer\n  - agent_slug: checker\n    back_to: writer\n    at_most: 2\n"

// TestEdge_WorkGoesBack checks an agent that judges the work of another: with FAIL the other
// one goes on in its conversation with what was found, until the work passes or has gone back
// as often as it may. Then its person decides, and nothing lands.
func TestEdge_WorkGoesBack(t *testing.T) {
	t.Parallel()
	bad, good := says("There is no test.\n\nFAIL"), says("There is one now.\n\n**PASS**")
	for name, tc := range map[string]struct {
		verdicts []reply
		worked   string
		result   string
		news     int
	}{
		"passes at once":     {[]reply{good}, "writer done, checker passed", "There is one now.\n\n**PASS**", 0},
		"passes the next":    {[]reply{bad, good}, "writer done, checker not_passed, writer done < checker, checker passed", "There is one now.\n\n**PASS**", 0},
		"says no verdict":    {[]reply{says("Hm."), good}, "writer done, checker not_passed, writer done < checker, checker passed", "There is one now.\n\n**PASS**", 0},
		"does not pass ever": {[]reply{bad, bad, bad}, "writer done, checker not_passed, writer done < checker, checker not_passed, writer done < checker, checker not_passed", "There is no test.\n\nFAIL", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, []rule{
				{Match: oversightPrompt, Replies: []reply{oversightReply}},
				{Match: writer, Replies: []reply{says("wrote it"), says("added one"), says("added another")}},
				{Match: checker, Replies: tc.verdicts},
			}, crewOf(t, checked))
			task := b.run(b.addCrewTask(store.TaskCreateOptions{}))
			if task.Status != store.TaskStatusWaiting || text(task.Result) != tc.result || len(task.Inbox) != tc.news {
				t.Errorf("status %s, result %q, news %+v", task.Status, text(task.Result), task.Inbox)
			}
			if got := b.worked(task); got != tc.worked {
				t.Errorf("worked: %s\nwant:   %s", got, tc.worked)
			}
			ran := b.launchedWith("I am the")
			if !strings.Contains(ran[1], "PASS or FAIL") || strings.Contains(ran[0], "PASS or FAIL") {
				t.Errorf("told %q, want only the checker to be asked for a verdict", ran)
			}
			if len(ran) < 4 {
				return
			}
			for _, want := range []string{"--resume s1", "does not pass"} {
				if !strings.Contains(ran[2], want) {
					t.Errorf("the writer was told %q, want %q in it", ran[2], want)
				}
			}
			if !strings.Contains(ran[3], "added one") || strings.Contains(ran[3], "wrote it") {
				t.Errorf("the checker was told %q, want only what is new", ran[3])
			}
		})
	}
}

// TestEdge_WhatDidNotPassIsTold checks that the agents get the last verdict when the person
// writes to a task whose work did not pass, and that the count begins again.
func TestEdge_WhatDidNotPassIsTold(t *testing.T) {
	t.Parallel()
	bad := says("There is no test.\nFAIL")
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply, oversightReply}},
		{Match: writer, Replies: []reply{says("one"), says("two"), says("three"), says("four"), says("five")}},
		{Match: checker, Replies: []reply{bad, bad, bad, bad, says("fine\nPASS")}},
	}, crewOf(t, checked))
	task := b.run(b.addCrewTask(store.TaskCreateOptions{}))
	if !strings.Contains(b.events(task, store.EventTypeSystem), "goes back no more") {
		t.Errorf("the timeline says %q", b.events(task, store.EventTypeSystem))
	}
	task = b.tell(task, "a small one is enough")
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "fine\nPASS" || len(task.Inbox) != 0 {
		t.Errorf("status %s, result %q, inbox %+v", task.Status, text(task.Result), task.Inbox)
	}
	for _, want := range []string{"There is no test.", "a small one is enough"} {
		if got := b.launchedWith("I am the")[6]; !strings.Contains(got, want) {
			t.Errorf("the writer was told %q, want %q in it", got, want)
		}
	}
}

// TestEdge_ImplementAndCheck checks the workflow of the program with a test in it: the tester
// begins anew each time, and what it finds is the test of the task.
func TestEdge_ImplementAndCheck(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(
		rule{Match: "test verification agent", Replies: []reply{says("It does not build.\n**FAIL**"), says("It works.\n**PASS**")}},
		rule{Match: "do the work", Replies: []reply{says("did it")}},
		rule{Match: "It does not build", Replies: []reply{says("repaired it")}},
	))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{FlowID: "implement-and-check"}))
	if task.Status != store.TaskStatusWaiting || task.LastTestResult != "pass" || text(task.Result) != "It works.\n**PASS**" {
		t.Errorf("status %s, test %q, result %q", task.Status, task.LastTestResult, text(task.Result))
	}
	if got := b.worked(task); got != "impl done, test not_passed, impl done < test, test passed" {
		t.Errorf("worked: %s", got)
	}
	tests := b.launchedWith("test verification agent")
	for i, told := range tests {
		if strings.Contains(told, "--resume") || !strings.Contains(told, []string{"did it", "repaired it"}[i]) {
			t.Errorf("test %d was told %q", i+1, told)
		}
	}
}

// TestEdge_AVerdictIsAboutTheFiles checks that a test in the workflow counts as long as no
// later agent changes the work.
func TestEdge_AVerdictIsAboutTheFiles(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files   map[string]string
		verdict string
	}{
		"only read": {nil, "pass"},
		"changed":   {map[string]string{"new.txt": "later\n"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			later := says("looked at it")
			later.Files = tc.files
			b := newBench(t, []string{runner.NewRepo(t)}, among(
				rule{Match: "test verification agent", Replies: []reply{says("PASS")}},
				rule{Match: checker, Replies: []reply{later}},
				rule{Match: writer, Replies: []reply{says("wrote it")}},
			), crewOf(t, "  - agent_slug: writer\n  - agent_slug: test\n  - agent_slug: checker\n"))
			if task := b.run(b.addCrewTask(store.TaskCreateOptions{})); task.LastTestResult != tc.verdict {
				t.Errorf("test %q, want %q", task.LastTestResult, tc.verdict)
			}
		})
	}
}

// TestEdge_WorkIsHandedOn checks agents that hand work to each other: the first one decides
// who works, gets the answers in its conversation, and says what the work has come to.
func TestEdge_WorkIsHandedOn(t *testing.T) {
	t.Parallel()
	hands := says("I need two eyes.")
	hands.Files = map[string]string{"$WALLFACER_TASK_DIR/outbox/a.md": "to: checker\n\nIs the name right?"}
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: writer, Replies: []reply{hands, writes("One more.", "to: thinker\n\nThink of a better one."), says("It is called Find.")}},
		{Match: checker, Replies: []reply{says("It is not.")}},
		{Match: thinker, Replies: []reply{says("Find.")}},
	}, crewOf(t, "  - agent_slug: writer\n  - agent_slug: checker\n  - agent_slug: thinker\ndynamic: true\n"))
	task := b.run(b.addCrewTask(store.TaskCreateOptions{}))
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "It is called Find." {
		t.Errorf("status %s, result %q", task.Status, text(task.Result))
	}
	if got, want := b.worked(task), "writer done, checker done < writer, writer done < checker, thinker done < writer, writer done < thinker"; got != want {
		t.Errorf("worked: %s\nwant:   %s", got, want)
	}
	told := b.launchedWith("I am the")
	for i, want := range []string{
		"- checker: checker\n- thinker: thinker", "Is the name right?", "It is not.", "Think of a better one.", "Find.",
	} {
		if !strings.Contains(told[i], want) {
			t.Errorf("launch %d is %q, want %q in it", i+1, told[i], want)
		}
	}
	for i, resumes := range []bool{false, false, true, false, true} {
		if strings.Contains(told[i], "--resume") != resumes {
			t.Errorf("launch %d is %q, want it to go on: %t", i+1, told[i], resumes)
		}
		if resumes && strings.Contains(told[i], "To hand on work") {
			t.Errorf("launch %d is %q, and says again how to hand on work", i+1, told[i])
		}
	}
}

// TestEdge_AQuestionIsForTheFirst checks a question of another task to one whose work is done:
// the first agent alone answers, and the work is as it was. When it changes files for the
// answer, the others have their turn too.
func TestEdge_AQuestionIsForTheFirst(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files  map[string]string
		crew   string
		result string
	}{
		"answers":       {nil, "writer checker writer", "good"},
		"changes files": {map[string]string{"new.txt": "x"}, "writer checker writer checker", "better"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, nil, crewOf(t, "  - agent_slug: writer\n  - agent_slug: checker\n"))
			asking := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call Find"})
			answer := says("It is Find.")
			answer.Files = tc.files
			b.follow(among(
				rule{Match: writer, Replies: []reply{says("renamed it"), answer}},
				rule{Match: checker, Replies: []reply{says("good"), says("better")}},
			))
			task := b.run(b.addCrewTask(store.TaskCreateOptions{Prompt: "rename Get"}))
			question := store.Message{Text: "Is it Find now?", Asks: true}
			question.ID[0] = 1
			if err := b.store.Send(t.Context(), asking.ID, task.ID, question); err != nil {
				t.Fatal(err)
			}
			b.carry()
			if got := b.task(task); text(got.Result) != tc.result || b.crew() != tc.crew || got.Status != store.TaskStatusWaiting {
				t.Errorf("status %s, result %q after %q, want %q after %q", got.Status, text(got.Result), b.crew(), tc.result, tc.crew)
			}
			if inbox := b.task(asking).Inbox; len(inbox) != 1 || inbox[0].Text != "It is Find." {
				t.Errorf("the task that asked has %+v", inbox)
			}
		})
	}
}

// TestEdge_AWorkflowThatIsGone checks a task whose workflow was deleted: one agent does the
// work, and the timeline says why.
func TestEdge_AWorkflowThatIsGone(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, crewRules(says("did it")))
	task := b.run(b.addCrewTask(store.TaskCreateOptions{}))
	if said := b.events(task, store.EventTypeSystem); task.Status != store.TaskStatusWaiting || b.worked(task) != "impl done" || !strings.Contains(said, "workflow \\\"crew\\\" does not exist") {
		t.Errorf("status %s, worked %s, timeline %s", task.Status, b.worked(task), said)
	}
}

// TestEdge_AnAgentChangesFilesWhenItAsksTo checks what the agents of a workflow may do: only
// the one that asks to change files gets the right to.
func TestEdge_AnAgentChangesFilesWhenItAsksTo(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, crewRules(says("wrote it"), says("it is good"), says("done")), crewOf(t, inSequence))
	b.run(b.addCrewTask(store.TaskCreateOptions{}))
	for i, reads := range []bool{false, true, true} {
		if told := b.launchedWith("I am the")[i]; strings.Contains(told, "--disallowedTools") != reads {
			t.Errorf("launch %d is %q, want it to read only: %t", i+1, told, reads)
		}
	}
}

// TestEdge_AnAgentThatIsGone checks a task whose workflow names an agent that was deleted: it
// fails and says which one.
func TestEdge_AnAgentThatIsGone(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, crewRules(says("wrote it")), crewOf(t, checked))
	task := b.addCrewTask(store.TaskCreateOptions{})
	remove(t, fmt.Sprintf("%s/checker.yaml", b.AgentsDir()))
	if err := b.ReloadAgents(); err != nil {
		t.Fatal(err)
	}
	if got := b.run(task); got.Status != store.TaskStatusFailed || !strings.Contains(text(got.Result)+b.events(got, store.EventTypeError), "checker") {
		t.Errorf("status %s, result %q, errors %s", got.Status, text(got.Result), b.events(got, store.EventTypeError))
	}
}
