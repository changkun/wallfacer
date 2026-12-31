// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const stepSpec = "specs/local/dark-mode.md"

// chatAboutSpec is a chat in a repository that has the spec dark-mode.md. Without a turn no
// agent answers in it.
func chatAboutSpec(t *testing.T, status spec.Status, turns ...scriptedTurn) (f *turnFixture, ws string) {
	t.Helper()
	ws = initGitTestRepo(t)
	writeFanoutSpec(t, ws, "local/dark-mode.md", string(status), "Offer a dark mode.", nil, nil)
	commitSpecs(t, ws)
	return newTurnFixture(t, []string{ws}, turns...), ws
}

func commitSpecs(t *testing.T, ws string) {
	t.Helper()
	gitRun(t, ws, "add", "specs")
	gitRun(t, ws, "commit", "-q", "-m", "specs")
}

// command gives a command about dark-mode.md and returns what the chat says last.
func (f *turnFixture) command(t *testing.T, text string) agentsession.Message {
	t.Helper()
	f.sendAccepted(t, map[string]any{"message": text, "focused_spec": stepSpec})
	msgs := f.messages(t)
	return msgs[len(msgs)-1]
}

func (f *turnFixture) wantNoAgent(t *testing.T) {
	t.Helper()
	if asked := f.agent.launches(); len(asked) != 0 {
		t.Errorf("an agent was asked: %s", asked[0].Prompt)
	}
}

func wantNote(t *testing.T, got agentsession.Message, want string) {
	t.Helper()
	if got.Role != "system" || got.Content != want {
		t.Errorf("the chat has a message of %q: %q, want a note: %q", got.Role, got.Content, want)
	}
}

// TestChatStep_EveryCommandIsCarriedOut checks that a command without instructions for an
// agent is one that Wallfacer carries out.
func TestChatStep_EveryCommandIsCarriedOut(t *testing.T) {
	t.Parallel()
	registry := agentsession.NewCommandRegistry()
	for _, c := range registry.Commands() {
		if _, asked := registry.Expand("/"+c.Name, "specs/local/dark-mode.md", nil); !asked && chatSteps[c.Name] == nil {
			t.Errorf("nobody carries out /%s", c.Name)
		}
	}
}

// TestChatStep_Dispatch makes a task of the spec as the button of the plan does: the spec
// names it, that is committed, and it is pushed where the work of the workspace is.
func TestChatStep_Dispatch(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusValidated)
	origin := onGitHub(t, ws)
	landsBy(t, f.h, shipchoice.LandPush)
	said := f.command(t, "/dispatch")

	f.wantNoAgent(t)
	wantNote(t, said, "1 task created.")
	tasks := f.store.ListTasks(t.Context(), true)
	if len(tasks) != 1 || tasks[0].SpecSourcePath != stepSpec || tasks[0].Status != store.TaskStatusBacklog {
		t.Fatalf("the board has %+v, want one task of the spec in the backlog", tasks)
	}
	id := tasks[0].ID.String()
	if len(said.Tasks) != 1 || said.Tasks[0] != id {
		t.Errorf("the chat leads to the tasks %q, want %s", said.Tasks, id)
	}
	if head := gitRun(t, ws, "show", "HEAD:"+stepSpec); !strings.Contains(head, "dispatched_task_id: "+id) {
		t.Errorf("the committed spec does not name its task:\n%s", head)
	}
	testwait.For(t, func() bool {
		return gitRun(t, origin, "rev-list", "--count", "--all") == gitRun(t, ws, "rev-list", "--count", "HEAD")
	})
}

// TestChatStep_DispatchRefused says why there is no task, of the spec itself or of each spec
// below it.
func TestChatStep_DispatchRefused(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusDrafted)
	wantNote(t, f.command(t, "/dispatch"), "This spec is not validated. Validate it first.")

	writeFanoutSpec(t, ws, "local/dark-mode.md", "validated", "Offer a dark mode.", nil, nil)
	writeFanoutSpec(t, ws, "local/dark-mode/colors.md", "stale", "Colors.", nil, nil)
	writeFanoutSpec(t, ws, "local/dark-mode/switch.md", "validated", "A switch.", nil, nil)
	wantNote(t, f.command(t, "/dispatch"), "No task was created.\n“local/dark-mode/colors.md”: This spec is not validated. Validate it first.")

	f.wantNoAgent(t)
	if tasks := f.store.ListTasks(t.Context(), true); len(tasks) != 0 {
		t.Errorf("the board has %d tasks, want none", len(tasks))
	}
}

// TestChatStep_DispatchBeforeAnother says that the task does not wait for a spec that should
// come first, because that has no task.
func TestChatStep_DispatchBeforeAnother(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusValidated)
	writeFanoutSpec(t, ws, "local/themes.md", "validated", "Themes.", nil, nil)
	writeFanoutSpec(t, ws, "local/dark-mode.md", "validated", "Offer a dark mode.", []string{"specs/local/themes.md"}, nil)
	wantNote(t, f.command(t, "/dispatch"), "1 task created. It does not wait for “local/themes.md”, which is not complete and has no task.")
}

// TestChatStep_NamesTheChat calls a new chat after its spec and its command. An agent writes the
// title of any other chat.
func TestChatStep_NamesTheChat(t *testing.T) {
	t.Parallel()
	f, _ := chatAboutSpec(t, spec.StatusVague)
	f.runner.GenerateAgentSessionTitleFn = func(_ context.Context, _ runner.Job, message string) (string, error) {
		t.Errorf("an agent was asked for a title of %q", message)
		return "", nil
	}
	id, _ := f.thread(t)
	f.command(t, "/status drafted")
	f.untilNamed(t, id, "local/dark-mode.md: Change status")
}

// TestChatStep_Status changes the status by the lifecycle, and says what is possible where
// it does not allow the change.
func TestChatStep_Status(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		from     spec.Status
		words    string
		want     spec.Status
		sentence string
	}{
		{spec.StatusVague, "drafted", spec.StatusDrafted, "The spec is drafted now."},
		{spec.StatusDrafted, "Validated", spec.StatusValidated, "The spec is validated now."},
		{spec.StatusValidated, "testing", spec.StatusTesting, "The spec is testing now."},
		{spec.StatusTesting, "complete", spec.StatusComplete, "The spec is complete now."},
		{spec.StatusComplete, "archived", spec.StatusArchived, "The spec is archived now."},
		{spec.StatusArchived, "drafted", spec.StatusDrafted, "The spec is drafted now."},
		{spec.StatusValidated, "complete", spec.StatusValidated, "The spec is validated and can become testing, stale or archived."},
		{spec.StatusArchived, "complete", spec.StatusArchived, "The spec is archived and can become drafted."},
		{spec.StatusStale, "stale", spec.StatusStale, "The spec is already stale."},
		{spec.StatusDrafted, "done", spec.StatusDrafted, "There is no status “done”. The spec is drafted and can become validated, stale or archived."},
		{spec.StatusDrafted, "", spec.StatusDrafted, "Write the status after the command. The spec is drafted and can become validated, stale or archived."},
	} {
		t.Run(string(tc.from)+" "+tc.words, func(t *testing.T) {
			t.Parallel()
			f, ws := chatAboutSpec(t, tc.from)
			before := testrepo.Tip(t, ws, "HEAD")
			wantNote(t, f.command(t, "/status "+tc.words), tc.sentence)
			f.wantNoAgent(t)
			if got := readStatus(t, ws, stepSpec); got != tc.want {
				t.Errorf("the spec is %s, want %s", got, tc.want)
			}
			if committed := testrepo.Tip(t, ws, "HEAD") != before; committed != (tc.from != tc.want) {
				t.Errorf("there is a new commit: %v", committed)
			}
		})
	}
}

// TestChatStep_Validate finds in the spec what `wallfacer spec validate` finds, and nothing
// of the other specs.
func TestChatStep_Validate(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusDrafted)
	writeFanoutSpec(t, ws, "local/other.md", "nonsense", "Another.", nil, nil)
	wantNote(t, f.command(t, "/validate"), "The format is valid. The spec is still drafted. Send /status validated to make it ready to dispatch.")
	f.command(t, "/status validated")
	wantNote(t, f.command(t, "/validate"), "The format is valid.")

	writeFanoutSpec(t, ws, "local/dark-mode.md", "drafted", "Offer a dark mode.", []string{"specs/local/gone.md"}, []string{"src/gone/"})
	wantNote(t, f.command(t, "/validate"),
		"Error: dependency \"specs/local/gone.md\" does not exist\nWarning: affected path \"src/gone/\" does not exist")
	f.wantNoAgent(t)
}

// TestChatStep_NeedsNoModel takes a step although the model that was chosen for the chat
// does not run here.
func TestChatStep_NeedsNoModel(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusDrafted)
	delete(f.runner.On.Binaries, harness.Grok)
	f.sendAccepted(t, map[string]any{"message": "/status validated", "focused_spec": stepSpec, "model": "grok"})
	if got := readStatus(t, ws, stepSpec); got != spec.StatusValidated {
		t.Errorf("the spec is %s, want validated", got)
	}
}

// TestChatStep_TheAgentIsTold has the next message tell the agent, once, what was done
// without it.
func TestChatStep_TheAgentIsTold(t *testing.T) {
	t.Parallel()
	f, _ := chatAboutSpec(t, spec.StatusDrafted, scriptedTurn{stdout: agentReply("s1", "Yes.")}, scriptedTurn{stdout: agentReply("s1", "Yes.")})
	f.command(t, "/validate")
	f.command(t, "/status validated")
	f.command(t, "can it go to the board?")
	f.command(t, "are you sure?")
	for i, want := range []bool{true, false} {
		prompt := f.agent.launches()[i].Prompt
		for _, line := range []string{"- /validate: The format is valid. The spec is still drafted. Send /status validated to make it ready to dispatch.\n", "- /status validated: The spec is validated now.\n"} {
			if strings.Contains(prompt, line) != want {
				t.Errorf("message %d tells the agent %q: %v, want %v:\n%s", i+1, line, !want, want, prompt)
			}
		}
	}
}

const roadmapPath = "specs/README.md"

// writesOutcome is an agent that finds the work of dark-mode.md done.
func writesOutcome(t *testing.T, ws *string) scriptedTurn {
	return scriptedTurn{stdout: agentReply("s1", "It shipped."), onLaunch: func() {
		spectest.Write(t, *ws, stepSpec, spectest.Read(t, *ws, stepSpec)+"\n## Outcome\n\nThere is a dark mode.\n")
	}}
}

// TestChatStep_Wrapup has the agent write what came of the spec. Wallfacer makes it complete
// in the same commit, and says so in the roadmap. Undo takes all of it back, what waited for
// the spec is not stale, and what the user edits in the roadmap stays out of the commit.
func TestChatStep_Wrapup(t *testing.T) {
	t.Parallel()
	for _, from := range []spec.Status{spec.StatusValidated, spec.StatusTesting} {
		t.Run(string(from), func(t *testing.T) {
			t.Parallel()
			const room, edit = "\n## Later\n\nNothing yet.\n\n", "An edit of the user.\n"
			var ws string
			f, ws := chatAboutSpec(t, from, writesOutcome(t, &ws))
			writeFanoutSpec(t, ws, "local/night.md", "validated", "At night by itself.", []string{stepSpec}, nil)
			was, is := roadmapOf(stepSpec, string(from))+room, roadmapOf(stepSpec, "**Complete**")+room
			spectest.Write(t, ws, roadmapPath, was)
			commitSpecs(t, ws)
			before := testrepo.Tip(t, ws, "HEAD")
			spectest.Write(t, ws, roadmapPath, was+edit)

			wantNote(t, f.command(t, "/wrapup"), "The spec is complete now.")
			head := gitRun(t, ws, "show", "HEAD:"+stepSpec)
			if !strings.Contains(head, "status: complete") || !strings.Contains(head, "There is a dark mode.") {
				t.Errorf("the committed spec is:\n%s", head)
			}
			if changed := gitRun(t, ws, "diff", "--name-only", before, "HEAD"); changed != roadmapPath+"\n"+stepSpec {
				t.Errorf("the round changes %q, want the spec and its row", changed)
			}
			if got := gitRun(t, ws, "show", "HEAD:"+roadmapPath); got != strings.TrimSpace(is) {
				t.Errorf("the committed roadmap is:\n%s", got)
			}
			if got := spectest.Read(t, ws, roadmapPath); got != is+edit {
				t.Errorf("the roadmap in the folder is:\n%s", got)
			}
			wantResponse(t, f.undo(t), 200, "")
			if got := readStatus(t, ws, stepSpec); got != from {
				t.Errorf("after the undo the spec is %s, want %s", got, from)
			}
			if got := spectest.Read(t, ws, roadmapPath); got != was+edit {
				t.Errorf("after the undo the roadmap is:\n%s", got)
			}
		})
	}
}

// TestChatStep_WrapupOfUnfinishedWork leaves the status when the agent writes no outcome.
func TestChatStep_WrapupOfUnfinishedWork(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusValidated, scriptedTurn{stdout: agentReply("s1", "The switch is missing.")})
	wantNote(t, f.command(t, "/wrapup"), "The outcome of the spec was not written, so it stays validated.")
	if got := readStatus(t, ws, stepSpec); got != spec.StatusValidated {
		t.Errorf("the spec is %s, want validated", got)
	}
}

// TestChatStep_WrapupRefused pays no agent for a spec that cannot be finished.
func TestChatStep_WrapupRefused(t *testing.T) {
	t.Parallel()
	f, ws := chatAboutSpec(t, spec.StatusDrafted)
	wantNote(t, f.command(t, "/wrapup"), "The spec is drafted and can become validated, stale or archived.")

	f.command(t, "/status validated")
	f.command(t, "/dispatch")
	wantNote(t, f.command(t, "/wrapup"), "A task of this spec is still open. Finish or cancel it first.")

	writeFanoutSpec(t, ws, "local/dark-mode.md", "validated", "Offer a dark mode.", nil, nil)
	writeFanoutSpec(t, ws, "local/dark-mode/colors.md", "validated", "Colors.", nil, nil)
	wantNote(t, f.command(t, "/wrapup"), "A spec below this one is not complete yet. Finish or archive it first.")
	f.wantNoAgent(t)
}

// TestChatStep_CondenseNothing pays no agent when no spec is archived, as in a repository
// without specs.
func TestChatStep_CondenseNothing(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{initGitTestRepo(t)})
	f.sendAccepted(t, map[string]any{"message": "/condense"})
	msgs := f.messages(t)
	wantNote(t, msgs[len(msgs)-1], "There are no archived specs.")
	f.wantNoAgent(t)
}
