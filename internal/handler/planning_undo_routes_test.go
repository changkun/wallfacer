// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// undo asks for the last planning round of the active thread to be undone.
func (f *turnFixture) undo(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	return callRoute(t, f.h.UndoPlanningRound, http.MethodPost, "/api/agent/undo", "")
}

// TestUndoRoute_FailureLeavesTheWorkspace undoes a round in a workspace with
// uncommitted work, once when the round no longer reverts and once when git
// refuses the commit. History, specs and the uncommitted work stay as they were.
func TestUndoRoute_FailureLeavesTheWorkspace(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	cases := []struct {
		name  string
		setup func(t *testing.T, ws string)
		code  int
		text  string
	}{
		{"the spec was edited later", func(t *testing.T, ws string) {
			writeTestSpec(t, ws, path, "third version\n")
			runGit(t, ws, "commit", "-am", "edit by hand")
		}, http.StatusConflict, "chat_undo_conflict"},
		{"a hook refuses the commit", rejectCommits, http.StatusInternalServerError, "chat_not_undone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := initGitTestRepo(t)
			f := newTurnFixture(t, []string{ws})
			threadID, _ := f.thread(t)
			writeTestSpec(t, ws, path, "first version\n")
			writeTestSpec(t, ws, "notes.txt", "committed\n")
			runGit(t, ws, "add", ".")
			runGit(t, ws, "commit", "-m", "seed")
			writeTestSpec(t, ws, path, "second version\n")
			seedPlanningCommitWithThread(t, ws, 1, "second", threadID)
			tc.setup(t, ws)
			writeTestSpec(t, ws, "notes.txt", "uncommitted\n")
			head := gitOutput(t, ws, "rev-parse", "HEAD")

			wantResponse(t, f.undo(t), tc.code, tc.text)
			if got := gitOutput(t, ws, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD moved from %s to %s", head, got)
			}
			if got := gitOutput(t, ws, "status", "--porcelain"); got != "M notes.txt" {
				t.Errorf("git status = %q, want only the uncommitted file", got)
			}
			if raw, _ := os.ReadFile(filepath.Join(ws, "notes.txt")); strings.TrimSpace(string(raw)) != "uncommitted" {
				t.Errorf("uncommitted work = %q, want it kept", raw)
			}
			if got := gitOutput(t, ws, "stash", "list"); got != "" {
				t.Errorf("a stash is left behind: %s", got)
			}
		})
	}
}

// TestUndoRoute_KeepsFinishedTasks undoes a round that linked specs to a
// finished task and to one that is not on the board. The links go, and the
// finished task stays finished.
func TestUndoRoute_KeepsFinishedTasks(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	f := newTurnFixture(t, []string{ws})
	threadID, _ := f.thread(t)
	done := seedTask(t, f.store, store.TaskStatusDone)
	links := map[string]string{"specs/local/a.md": done, "specs/local/b.md": uuid.NewString()}
	for path := range links {
		writeTestSpec(t, ws, path, testSpecValidated)
	}
	runGit(t, ws, "add", ".")
	runGit(t, ws, "commit", "-m", "seed")
	for path, id := range links {
		writeTestSpec(t, ws, path, dispatchedAs(id))
	}
	seedPlanningCommitWithThread(t, ws, 1, "dispatch both", threadID)

	rec := f.undo(t)
	wantResponse(t, rec, http.StatusOK, `"round":1`)
	files := decodeResponse[struct {
		Files []string `json:"files_reverted"`
	}](t, rec).Files
	if want := []string{"specs/local/a.md", "specs/local/b.md"}; !slices.Equal(files, want) {
		t.Errorf("files = %v, want %v", files, want)
	}
	for path := range links {
		if s := readSpec(t, ws, path); s.DispatchedTaskID != nil {
			t.Errorf("%s still names task %s", path, *s.DispatchedTaskID)
		}
	}
	task, err := f.store.GetTask(t.Context(), uuid.MustParse(done))
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != store.TaskStatusDone {
		t.Errorf("status of the finished task = %q, want done", task.Status)
	}
}

// TestUndoRoute_TaskThatStarted refuses to rewind the prompt of a task that has
// started since the round.
func TestUndoRoute_TaskThatStarted(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", markedPrompt("Better prompt."))})
	id := seedTask(t, f.store, store.TaskStatusBacklog)
	f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": id})
	taskID := uuid.MustParse(id)
	if err := f.store.ForceUpdateTaskStatus(t.Context(), taskID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, f.undo(t), http.StatusConflict, "chat_task_started")
	task, err := f.store.GetTask(t.Context(), taskID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Prompt != "Better prompt." {
		t.Errorf("prompt = %q, want it unchanged", task.Prompt)
	}
}

// TestAgentTurn_PlanningCommitMessage runs one turn for each source of the
// commit subject: the commit writer, then, when it fails, the first line of
// prose in the reply, then the folder that changed.
func TestAgentTurn_PlanningCommitMessage(t *testing.T) {
	t.Parallel()
	ws := withSpecs(t, initGitTestRepo(t))
	f := newTurnFixture(t, []string{ws})
	unavailable := errors.New("model unavailable")
	for i, tc := range []struct {
		name, written string
		err           error
		reply, want   string
	}{
		{"written", "specs/local(plan): add the login spec\n\nIt covers sessions.", nil, "Done.", "specs/local(plan): add the login spec"},
		{"from the reply", "", unavailable, "```yaml\nstatus: drafted\n```\n\n#\n\nThe login spec now covers logout.", "specs/local(plan): The login spec now covers logout."},
		{"from the folder", "", unavailable, "```yaml\nstatus: drafted\n```", "specs/local(plan): update local"},
	} {
		f.runner.GenerateCommitMessageFn = func(context.Context, runner.Job, prompts.CommitData) (string, error) { return tc.written, tc.err }
		f.agent.turns = []scriptedTurn{{
			stdout:   agentReply("s1", tc.reply),
			onLaunch: func() { writeFanoutSpec(t, ws, "local/login.md", "drafted", tc.name, nil, nil) },
		}}
		f.sendAccepted(t, map[string]any{"message": "go on"})
		if got := lastCommitSubject(t, ws); got != tc.want {
			t.Errorf("%s: subject = %q, want %q", tc.name, got, tc.want)
		}
		msgs := f.messages(t)
		if got := msgs[len(msgs)-1].PlanRound; got != i+1 {
			t.Errorf("%s: round = %d, want %d", tc.name, got, i+1)
		}
	}
}

// TestAgentTurn_CostsOfItsHelpers has two more agents work for a chat: one names it, and one
// writes the message of its commit. The workspace has the costs of all three, and one answer.
func TestAgentTurn_CostsOfItsHelpers(t *testing.T) {
	t.Parallel()
	ws := withSpecs(t, initGitTestRepo(t))
	f := newTurnFixture(t, []string{ws})
	chat, _ := f.thread(t)
	answers := func() int {
		n := 0
		for _, a := range f.runner.AtWork().In(f.h.ID()) {
			if a.Kind == atwork.Chat && a.ID == chat && a.Activity == store.SandboxActivityAgentSession {
				n++
			}
		}
		return n
	}
	f.agent.turns = []scriptedTurn{{
		stdout: agentReply("s1", "Done."),
		onLaunch: func() {
			writeFanoutSpec(t, ws, "local/login.md", "drafted", "Login", nil, nil)
			if n := answers(); n != 1 {
				t.Errorf("while the agent answers, %d are known to answer in the chat", n)
			}
		},
	}}
	work := func(job runner.Job, activity store.SandboxActivity) {
		if job.At != (atwork.Piece{Kind: atwork.Chat, ID: chat, Workspace: f.h.ID()}) {
			t.Errorf("%s is for %+v, want the chat %s", activity, job.At, chat)
		}
		job.Book(store.TurnUsageRecord{Timestamp: time.Now(), SubAgent: activity, CostUSD: 0.25})
	}
	f.runner.GenerateAgentSessionTitleFn = func(_ context.Context, job runner.Job, _ string) (string, error) {
		work(job, store.SandboxActivityTitle)
		return "Login", nil
	}
	f.runner.GenerateCommitMessageFn = func(_ context.Context, job runner.Job, _ prompts.CommitData) (string, error) {
		work(job, store.SandboxActivityCommitMessage)
		return "specs: add the login", nil
	}
	f.sendAccepted(t, map[string]any{"message": "write a spec for the login"})
	testwait.For(t, func() bool { return len(f.h.PendingBackground()) == 0 })
	if n := answers(); n != 0 {
		t.Errorf("after the answer, %d are known to answer in the chat", n)
	}

	spent, err := store.ReadAgentSessionUsage(f.configDir, workspacetest.DataKey, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var by []string
	for _, round := range spent {
		by = append(by, string(round.SubAgent))
	}
	slices.Sort(by)
	if want := []string{"agent-session", "commit_message", "title"}; !slices.Equal(by, want) {
		t.Errorf("booked for %q, want %q", by, want)
	}
	stats := decodeResponse[StatsResponse](t, callRoute(t, f.h.GetStats, http.MethodGet, "/stats", ""))
	if of := stats.AgentSessions[workspacetest.DataKey].Usage; of.Count != 1 || of.CostUSD < 0.5 {
		t.Errorf("the chats have %+v, want one answer with the costs of all", of)
	}
}

// TestAgentTurn_InvalidDirectives has the agent ask for specs that cannot be
// created. Each is reported on its own, and a word it does not know is ignored.
func TestAgentTurn_InvalidDirectives(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeTestSpec(t, ws, "specs/blocked", "a file where the folder belongs")
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: "{broken line\n" +
			agentSays("/spec-new specs/local/a.md status=urgent") +
			agentSays("/spec-new specs/local/b.md effort=huge") +
			agentSays("/spec-new specs/blocked/c.md") +
			agentSays("/spec-new specs/local/d.md draft title=\"Cache rules\"\nCaches expire\n| a | b |\n") +
			agentReply("s1", "Done."),
	})
	f.sendAccepted(t, map[string]any{"message": "split it"})

	var reported []string
	for _, m := range f.messages(t) {
		if m.Role == "system" {
			reported = append(reported, m.Content)
		}
	}
	want := []string{
		`Couldn't create specs/local/a.md: invalid status "urgent" (want one of: vague, drafted, validated, testing, complete, stale, archived)`,
		`Couldn't create specs/local/b.md: invalid effort "huge" (want one of: small, medium, large, xlarge)`,
		"Couldn't create specs/blocked/c.md: the file could not be written",
	}
	if len(reported) != len(want) {
		t.Fatalf("reported %q, want %d failures", reported, len(want))
	}
	for i := range want {
		if reported[i] != want[i] {
			t.Errorf("report %d = %q, want %q", i, reported[i], want[i])
		}
	}
	if s := readSpec(t, ws, "specs/local/d.md"); s.Title != "Cache rules" || s.Status != spec.StatusDrafted || !strings.Contains(s.Body, "Caches expire") {
		t.Errorf("created spec: title %q, status %q, body %q", s.Title, s.Status, s.Body)
	}
	if _, err := os.Stat(filepath.Join(ws, "specs", "local", "a.md")); err == nil {
		t.Error("a spec with an invalid status was created")
	}
}

// TestAgentTurn_SpecIndexThatCannotBeUpdated creates specs, by a command and by
// a directive in the reply, while specs/README.md cannot be written. The specs
// exist, and the chat says that only their rows are missing.
func TestAgentTurn_SpecIndexThatCannotBeUpdated(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	replaceWithDir(t, filepath.Join(ws, "specs", "README.md"))
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentSays("/spec-new specs/local/cache.md") + agentReply("s1", "Done."),
	})
	f.sendAccepted(t, map[string]any{"message": "/create Login flow"})

	var reported []string
	for _, m := range f.messages(t) {
		if m.Role == "system" {
			reported = append(reported, m.Content)
		}
	}
	const problem = ", but specs/README.md could not be updated. Add the spec to that file by hand."
	want := []string{"Created specs/default/login-flow.md" + problem, "Created specs/local/cache.md" + problem}
	if !slices.Equal(reported, want) {
		t.Errorf("reported %q, want %q", reported, want)
	}
	for _, path := range []string{"specs/default/login-flow.md", "specs/local/cache.md"} {
		if _, err := os.Stat(filepath.Join(ws, path)); err != nil {
			t.Error(err)
		}
	}
}
