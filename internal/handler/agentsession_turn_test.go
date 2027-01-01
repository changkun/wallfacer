// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/whiteboard"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// scriptedTurn is what the agent does on one launch.
type scriptedTurn struct {
	stdout    string
	exitCode  int
	launchErr error
	onLaunch  func() // edits the agent makes while it runs
}

// scriptedAgent is an execution backend that plays one scripted turn per
// launch and records what each is asked.
type scriptedAgent struct {
	executor.Backend
	mu    sync.Mutex
	turns []scriptedTurn
	asked []executor.Spec
}

func (a *scriptedAgent) Launch(_ context.Context, s executor.Spec) (executor.Handle, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, s)
	if len(a.turns) == 0 {
		return nil, errors.New("no scripted turn left")
	}
	turn := a.turns[0]
	a.turns = a.turns[1:]
	if turn.onLaunch != nil {
		turn.onLaunch()
	}
	if turn.launchErr != nil {
		return nil, turn.launchErr
	}
	return &errorSessionHandle{output: turn.stdout, code: turn.exitCode}, nil
}

// launches returns what was asked so far.
func (a *scriptedAgent) launches() []executor.Spec {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.asked)
}

// agentReply is the output of a successful turn.
func agentReply(sessionID, text string) string {
	line, _ := json.Marshal(map[string]any{
		"type": "result", "result": text, "session_id": sessionID,
		"stop_reason": "end_turn", "is_error": false,
	}, jsonopt.Write)
	return string(line) + "\n"
}

// agentSays is an assistant message in the middle of a turn's output.
func agentSays(text string) string {
	line, _ := json.Marshal(map[string]any{
		"type":    "assistant",
		"message": map[string]any{"content": []map[string]any{{"type": "text", "text": text}}},
	}, jsonopt.Write)
	return string(line) + "\n"
}

const staleSessionReply = `{"type":"result","subtype":"error","is_error":true,"session_id":"gone","result":"No conversation found with session ID gone"}` + "\n"

// turnFixture is a handler whose agent session is driven by a scripted agent.
type turnFixture struct {
	h       *Board
	store   *store.Store
	session *agentsession.Runtime
	agent   *scriptedAgent
	runner  *runnertest.MockRunner

	configDir string
	dir       string // storage directory of the agent sessions
}

// beginTurn makes the session busy with a turn of the given thread.
func beginTurn(t *testing.T, p *agentsession.Runtime, threadID string) *agentsession.Turn {
	t.Helper()
	turn, ok := p.Begin(threadID)
	if !ok {
		t.Fatal("the session is busy")
	}
	return turn
}

func newTurnFixture(t *testing.T, workspaces []string, turns ...scriptedTurn) *turnFixture {
	t.Helper()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return newTurnFixtureWithStore(t, s, workspaces, turns...)
}

func newTurnFixtureWithStore(t *testing.T, s *store.Store, workspaces []string, turns ...scriptedTurn) *turnFixture {
	t.Helper()
	agent := &scriptedAgent{turns: turns}
	runner := &runnertest.MockRunner{Backend: agent, On: runnertest.Ready()}
	configDir := t.TempDir()
	f := turnFixtureOf(newHandler(t, s, runner, configDir, workspaces, nil), agent, runner, configDir)
	firstChat(t, f.session)
	return f
}

func turnFixtureOf(b *Board, agent *scriptedAgent, runner *runnertest.MockRunner, configDir string) *turnFixture {
	return &turnFixture{
		h: b, store: b.Store, session: b.Chats, agent: agent, runner: runner,
		configDir: configDir, dir: filepath.Join(configDir, "agent-sessions", workspacetest.DataKey),
	}
}

// thread returns the active thread's id and conversation store.
func (f *turnFixture) thread(t *testing.T) (string, *agentsession.ConversationStore) {
	t.Helper()
	return f.session.Sessions().ActiveID(), activeThreadStore(t, f.session)
}

// messagesPath is the message log of the active thread.
func (f *turnFixture) messagesPath() string {
	return filepath.Join(f.dir, "threads", f.session.Sessions().ActiveID(), "messages.jsonl")
}

// withSpecs gives a folder its own folder for specs. Without one they are in the app.
func withSpecs(t *testing.T, folder string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(folder, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return folder
}

// send posts one message and waits for the turn to end.
func (f *turnFixture) send(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	rec := callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", string(raw))
	testwait.For(t, func() bool {
		return f.session.BusyThreadID() == "" && f.session.LogReader("") == nil
	})
	return rec
}

// sendAccepted is send for a message the server must accept.
func (f *turnFixture) sendAccepted(t *testing.T, body map[string]any) {
	t.Helper()
	wantResponse(t, f.send(t, body), http.StatusAccepted, `"accepted"`)
}

func (f *turnFixture) messages(t *testing.T) []agentsession.Message {
	t.Helper()
	_, cs := f.thread(t)
	msgs, err := cs.Messages()
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

func (f *turnFixture) resumeInfo(t *testing.T) agentsession.ResumeInfo {
	t.Helper()
	_, cs := f.thread(t)
	info, err := cs.LoadSession()
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// TestAgentTurn_ReplyCommitsSpecsAndResumes runs two turns in a git workspace.
// The specs the agent wrote become one planning commit that names the thread,
// the reply carries that round, and the next turn resumes the same session.
func TestAgentTurn_ReplyCommitsSpecsAndResumes(t *testing.T) {
	t.Parallel()
	ws := withSpecs(t, initGitTestRepo(t))
	f := newTurnFixture(t, []string{ws},
		scriptedTurn{
			stdout:   agentReply("s1", "Wrote the login spec."),
			onLaunch: func() { writeFanoutSpec(t, ws, "local/login.md", "drafted", "Login.", nil, nil) },
		},
		scriptedTurn{stdout: agentReply("s1", "Nothing more to change.")},
	)
	f.runner.GenerateAgentSessionTitleFn = func(context.Context, runner.Job, string) (string, error) { return "Login work", nil }
	threadID, _ := f.thread(t)

	f.sendAccepted(t, map[string]any{"message": "write a login spec"})
	f.sendAccepted(t, map[string]any{"message": "anything else?"})

	msgs := f.messages(t)
	if len(msgs) != 4 {
		t.Fatalf("stored %d messages, want 4: %+v", len(msgs), msgs)
	}
	if msgs[1].Role != "assistant" || msgs[1].Content != "Wrote the login spec." || msgs[1].PlanRound != 1 {
		t.Errorf("first reply = %+v, want the reply with plan round 1", msgs[1])
	}
	if msgs[3].PlanRound != 0 {
		t.Errorf("second reply has plan round %d, want 0: that turn wrote no spec", msgs[3].PlanRound)
	}

	head := gitHeadMessage(t, ws)
	for _, line := range []string{"Plan-Round: 1", "Plan-Thread: " + threadID} {
		if !strings.Contains(head, line) {
			t.Errorf("planning commit lacks %q:\n%s", line, head)
		}
	}
	f.untilNamed(t, threadID, "Login work")

	cmds := f.agent.launches()
	if len(cmds) != 2 {
		t.Fatalf("agent launched %d times, want 2", len(cmds))
	}
	if id := cmds[0].SessionID; id != "" {
		t.Errorf("first turn resumed %q, want a fresh session", id)
	}
	if id := cmds[1].SessionID; id != "s1" {
		t.Errorf("second turn resumed %q, want s1", id)
	}
}

// TestAgentTurn_CondensesTheArchive writes down the ideas of an archived spec, deletes its
// file and takes it out of the spec that depended on it. That is one commit, which makes no
// other spec stale, and Undo brings all of it back.
func TestAgentTurn_CondensesTheArchive(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	const old, ideas = "specs/.archive/local/old.md", "specs/ideas.md"
	writeFanoutSpec(t, ws, ".archive/local/old.md", "archived", "An idea.", nil, nil)
	writeFanoutSpec(t, ws, "local/api.md", "complete", "The API.", []string{"specs/local/old.md"}, []string{"internal/api/"})
	writeFanoutSpec(t, ws, "local/client.md", "complete", "The client.", []string{"specs/local/api.md"}, []string{"internal/api/client/"})
	gitRun(t, ws, "add", "specs")
	gitRun(t, ws, "commit", "-q", "-m", "specs")
	before := testrepo.Tip(t, ws, "HEAD")

	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentReply("s1", "Condensed one spec."),
		onLaunch: func() {
			writeFanoutSpec(t, ws, "ideas.md", "vague", "An idea.", nil, nil)
			writeFanoutSpec(t, ws, "local/api.md", "complete", "The API.", nil, []string{"internal/api/"})
			if err := os.Remove(filepath.Join(ws, filepath.FromSlash(old))); err != nil {
				t.Error(err)
			}
		},
	})
	f.sendAccepted(t, map[string]any{"message": "/condense"})

	if asked := f.agent.launches()[0].Prompt; !strings.Contains(asked, "specs/.archive/") || !strings.Contains(asked, ideas) {
		t.Errorf("the agent was asked: %s", asked)
	}
	if changed, want := gitRun(t, ws, "diff", "--no-renames", "--name-only", strings.TrimSpace(before), "HEAD"), []string{old, ideas, "specs/local/api.md"}; !slices.Equal(strings.Fields(changed), want) {
		t.Errorf("the commit changes %q, want %q", strings.Fields(changed), want)
	}
	if got := readStatus(t, ws, "specs/local/client.md"); got != spec.StatusComplete {
		t.Errorf("a spec that nothing was said about is %s, want complete", got)
	}

	wantResponse(t, f.undo(t), http.StatusOK, "")
	if left := gitRun(t, ws, "diff", "--no-renames", "--name-only", strings.TrimSpace(before), "HEAD"); strings.TrimSpace(left) != "" {
		t.Errorf("after the undo these files differ: %s", left)
	}
}

// TestAgentTurn_SpecsArePushed checks who gets the specs of a chat: others where
// the work of the workspace is pushed, and nobody where it stays here or goes
// through pull requests, as chosen or by a rule. A turn that wrote none pushes nothing.
func TestAgentTurn_SpecsArePushed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		land shipchoice.Land
		rule rules.Land
		want int
	}{{land: shipchoice.LandHere, want: 1}, {land: shipchoice.LandPush, want: 2}, {land: shipchoice.LandPull, want: 1}, {land: shipchoice.LandPush, rule: rules.ByPull, want: 1}} {
		t.Run(string(tc.land)+string(tc.rule), func(t *testing.T) {
			t.Parallel()
			ws := withSpecs(t, initGitTestRepo(t))
			origin := onGitHub(t, ws)
			f := newTurnFixture(t, []string{ws},
				scriptedTurn{
					stdout:   agentReply("s1", "Wrote the login spec."),
					onLaunch: func() { writeFanoutSpec(t, ws, "local/login.md", "drafted", "Login.", nil, nil) },
				},
				scriptedTurn{stdout: agentReply("s1", "Nothing more to change.")},
			)
			landsBy(t, f.h, tc.land)
			book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} })
			if err == nil {
				_, err = book.Take("computer", rules.Given{Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}, Land: tc.rule}})
			}
			if err != nil {
				t.Fatal(err)
			}
			f.h.SetRules(book)
			f.sendAccepted(t, map[string]any{"message": "write a login spec"})
			gitRun(t, ws, "commit", "-q", "--allow-empty", "-m", "of the person")
			f.sendAccepted(t, map[string]any{"message": "anything else?"})
			if got := gitRun(t, origin, "rev-list", "--count", "--all"); got != fmt.Sprint(tc.want) {
				t.Errorf("the remote has %s commits, want %d", got, tc.want)
			}
		})
	}
}

// onGitHub gives a repository a remote that has all of it, and returns where that is.
func onGitHub(t *testing.T, ws string) (origin string) {
	t.Helper()
	origin = testrepo.Publish(t, ws)
	testrepo.Behind(t, ws, "git@github.com:acme/tally.git", origin, testrepo.Write)
	return origin
}

// landsBy chooses how the work of the workspace lands.
func landsBy(t *testing.T, b *Board, land shipchoice.Land) {
	t.Helper()
	if _, err := b.Workspaces.Update(b.ID(), func(w *workspace.Workspace) error {
		w.Shipping = shipchoice.Shipping{Land: land, Release: shipchoice.ReleaseNone}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestAgentTurn_CommitFailureKeepsTheReply holds the repository's index locked
// during the turn. The planning commit fails, and the reply is still stored,
// without a plan round.
func TestAgentTurn_CommitFailureKeepsTheReply(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentReply("s1", "Done."),
		onLaunch: func() {
			writeFanoutSpec(t, ws, "local/a.md", "drafted", "A.", nil, nil)
			lockGitIndex(t, ws)
		},
	})
	f.sendAccepted(t, map[string]any{"message": "write a spec"})

	msgs := f.messages(t)
	if len(msgs) != 2 || msgs[1].Content != "Done." || msgs[1].PlanRound != 0 {
		t.Fatalf("messages = %+v, want the reply with no plan round", msgs)
	}
}

// TestAgentTurn_FocusedSpecPinsTheThread sends a message about one spec. The
// prompt names the spec, the thread stays pinned to it, and a later message
// about a task is refused.
func TestAgentTurn_FocusedSpecPinsTheThread(t *testing.T) {
	t.Parallel()
	const focused = "specs/local/login.md"
	ws := t.TempDir()
	writeTestSpec(t, ws, focused, testSpecDrafted)
	f := newTurnFixture(t, []string{ws},
		scriptedTurn{stdout: agentReply("s1", "ok")},
		scriptedTurn{stdout: agentReply("s2", "ok")},
	)
	f.sendAccepted(t, map[string]any{"message": "tighten the scope", "focused_spec": focused})
	if got := f.resumeInfo(t); got.FocusedSpec != focused || got.SessionID != "s1" {
		t.Errorf("session = %+v, want s1 pinned to %s", got, focused)
	}

	f.sendAccepted(t, map[string]any{"message": "and the title"})
	if got := f.resumeInfo(t); got.FocusedSpec != focused || got.SessionID != "s2" {
		t.Errorf("session after a message without a focus = %+v, want s2 still pinned to %s", got, focused)
	}

	prompt := f.agent.launches()[0].Prompt
	if !strings.HasSuffix(prompt, "[Focused spec: "+focused+"]\n\ntighten the scope") {
		t.Errorf("prompt does not end with the focused spec and the message:\n%s", prompt)
	}

	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
	if err != nil {
		t.Fatal(err)
	}
	rec := f.send(t, map[string]any{"message": "now the task", "focused_task": task.ID.String()})
	wantResponse(t, rec, http.StatusConflict, "chat_about_specs")
}

// TestAgentTurn_KnowsAllFolders names the folders of the workspace to the agent of a chat once,
// also when the chat is about a task, and lets a sandbox write into those that it does not work
// in. In a workspace with one folder there is nothing to say.
func TestAgentTurn_KnowsAllFolders(t *testing.T) {
	t.Parallel()
	app, lib := t.TempDir(), t.TempDir()
	const says = "The workspace has these folders"
	for _, about := range []string{"specs", "a task"} {
		f := newTurnFixture(t, []string{app, lib}, scriptedTurn{stdout: agentReply("s1", "Two.")}, scriptedTurn{stdout: agentReply("s1", "Yes.")})
		message := map[string]any{"message": "What is here?"}
		if about == "a task" {
			message["focused_task"] = seedTask(t, f.store, "backlog")
		}
		f.sendAccepted(t, message)
		f.sendAccepted(t, map[string]any{"message": "Sure?"})
		asked := f.agent.launches()
		if !strings.Contains(asked[0].Prompt, says) || !strings.Contains(asked[0].Prompt, "- "+app+"\n- "+lib+"\n") || strings.Contains(asked[1].Prompt, says) {
			t.Errorf("in a chat about %s the agent is told\n%s\nand then\n%s", about, asked[0].Prompt, asked[1].Prompt)
		}
		if writes := slices.Contains(asked[0].Writable, lib); writes != (about == "specs") {
			t.Errorf("in a chat about %s the agent writes into %v", about, asked[0].Writable)
		}
	}
	f := newTurnFixture(t, []string{app}, scriptedTurn{stdout: agentReply("s1", "One.")})
	f.sendAccepted(t, map[string]any{"message": "What is here?"})
	if prompt := f.agent.launches()[0].Prompt; strings.Contains(prompt, says) {
		t.Errorf("with one folder the agent is told\n%s", prompt)
	}
}

// TestAgentTurn_WritesAPage tells the agent of a chat once where a page for the person goes, and
// gives it with every message a folder that is there and that a sandbox lets it write into.
func TestAgentTurn_WritesAPage(t *testing.T) {
	t.Parallel()
	var f *turnFixture
	write := func() {
		if err := os.WriteFile(filepath.Join(f.h.Pages().Dir(), "Release plan.html"), nil, 0o644); err != nil {
			t.Error(err)
		}
	}
	f = newTurnFixture(t, []string{withSpecs(t, t.TempDir())},
		scriptedTurn{stdout: agentReply("s1", "It is there."), onLaunch: write},
		scriptedTurn{stdout: agentReply("s1", "Shorter now.")},
	)
	f.sendAccepted(t, map[string]any{"message": "Make a web page that shows the plan"})
	f.sendAccepted(t, map[string]any{"message": "shorter"})

	for i, asked := range f.agent.launches() {
		if told := strings.Count(asked.Prompt, f.h.Pages().Tell()); told != 1-i {
			t.Errorf("message %d says %d times where pages go: %q", i+1, told, asked.Prompt)
		}
		if !slices.Equal(asked.Writable, []string{f.h.Pages().Dir(), f.drawings().Dir()}) {
			t.Errorf("message %d may be answered with files in %v, want those of the pages and the drawings", i+1, asked.Writable)
		}
	}
	if paths, _ := listPages(t, f.h); len(paths) != 1 {
		t.Errorf("the workspace has the pages %v, want the one of the agent", paths)
	}
}

// drawings are those that the agent of the only chat gets.
func (f *turnFixture) drawings() *whiteboard.Copy {
	return f.h.Drawings().CopyFor(f.session.Sessions().ActiveID())
}

func (f *turnFixture) agentDraws(t *testing.T, scene string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.drawings().Dir(), whiteboard.First, "drawing.excalidraw"), []byte(scene), 0o644); err != nil {
		t.Error(err)
	}
}

// TestAgentTurn_ChangesADrawing tells the agent of a chat once where the drawings are, and gives
// the console what it wrote there. The person has drawn in the same drawing during the second
// message: both are there then, and the chat names the one of the person.
func TestAgentTurn_ChangesADrawing(t *testing.T) {
	t.Parallel()
	const queue, larger, person = `{"elements":[{"id":"queue"}]}`, `{"elements":[{"id":"queue","width":300}]}`, `{"elements":[{"id":"queue"},{"id":"mine"}]}`
	var f *turnFixture
	f = newTurnFixture(t, []string{withSpecs(t, t.TempDir())},
		scriptedTurn{stdout: agentReply("s1", "There is a queue now."), onLaunch: func() { f.agentDraws(t, queue) }},
		scriptedTurn{stdout: agentReply("s1", "It is larger."), onLaunch: func() {
			f.agentDraws(t, larger)
			wantResponse(t, saveDrawing(t, f.h, whiteboard.First, person, ""), http.StatusOK, "")
		}},
		scriptedTurn{stdout: agentReply("s1", "Done."), onLaunch: func() { f.agentDraws(t, "{") }},
	)
	f.sendAccepted(t, map[string]any{"message": "Draw a queue"})
	if got := getDrawing(t, f.h, whiteboard.First).Body.String(); got != queue {
		t.Errorf("the drawing is %q, want what the agent drew", got)
	}
	f.sendAccepted(t, map[string]any{"message": "larger"})
	if got := getDrawing(t, f.h, whiteboard.First).Body.String(); got != larger {
		t.Errorf("the drawing is %q, want what the agent drew", got)
	}
	all, err := f.h.Drawings().List()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(d whiteboard.Drawing) bool { return d.Name == "Drawing 1 2" })
	if i < 0 || getDrawing(t, f.h, all[i].ID).Body.String() != person {
		t.Errorf("the drawings are %+v, want one with what the person drew", all)
	}
	f.sendAccepted(t, map[string]any{"message": "and red"})
	if got := getDrawing(t, f.h, whiteboard.First).Body.String(); got != larger {
		t.Errorf("the drawing is %q after the agent has broken it", got)
	}

	for i, asked := range f.agent.launches() {
		if told := strings.Count(asked.Prompt, f.drawings().Tell()); told != max(0, 1-i) {
			t.Errorf("message %d says %d times where drawings are: %q", i+1, told, asked.Prompt)
		}
	}
	var notes []string
	for _, m := range f.messages(t) {
		if m.Role == "system" {
			notes = append(notes, m.Content)
		}
	}
	if want := []string{"Your changes to “Drawing 1” are in “Drawing 1 2”.", "The agent's change to “Drawing 1” cannot be opened. The drawing is as it was."}; !slices.Equal(notes, want) {
		t.Errorf("the chat has the notes %q, want %q", notes, want)
	}
}

// TestAgentTurn_CreateCommandScaffoldsTheSpec expands /create on the server:
// the spec file exists before the agent runs, and the agent is told which file
// to fill rather than given the scaffolding directive.
func TestAgentTurn_CreateCommandScaffoldsTheSpec(t *testing.T) {
	t.Parallel()
	ws := withSpecs(t, t.TempDir())
	const created = "specs/default/login-flow.md"
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentReply("s1", "Drafted."),
		onLaunch: func() {
			if _, err := os.Stat(filepath.Join(ws, created)); err != nil {
				t.Errorf("the spec does not exist when the agent starts: %v", err)
			}
		},
	})
	f.sendAccepted(t, map[string]any{"message": "/create Login Flow"})

	prompt := f.agent.launches()[0].Prompt
	if !strings.Contains(prompt, "[Focused spec: "+created+"]") {
		t.Errorf("prompt does not name the scaffolded spec:\n%s", prompt)
	}
	if strings.Contains(prompt, "/spec-new specs/") {
		t.Errorf("prompt still carries the directive the server handled:\n%s", prompt)
	}
	if got := f.resumeInfo(t).FocusedSpec; got != created {
		t.Errorf("session focuses %q, want %q", got, created)
	}

	rec := f.send(t, map[string]any{"message": "/create"})
	wantResponse(t, rec, http.StatusBadRequest, "chat_spec_without_title")
	if n := len(f.agent.launches()); n != 1 {
		t.Errorf("agent launched %d times, want 1: a refused command starts no turn", n)
	}
}

// TestAgentTurn_CreatesWhereTheSpecsAre puts a new spec to the open ones of the workspace,
// which are in its second folder here, and gives the agent, which works in the first, the
// whole path. So does the spec that the agent asks for.
func TestAgentTurn_CreatesWhereTheSpecsAre(t *testing.T) {
	t.Parallel()
	app, server := t.TempDir(), t.TempDir()
	writeFanoutSpec(t, app, "ui/menu.md", "complete", "A menu.", nil, nil)
	writeFanoutSpec(t, server, "api/users.md", "drafted", "Users.", nil, nil)
	f := newTurnFixture(t, []string{app, server}, scriptedTurn{
		stdout: agentSays("/spec-new specs/api/login-flow/tokens.md title=\"Tokens\"\nOf the login.") + agentReply("s1", "Drafted."),
	})
	f.sendAccepted(t, map[string]any{"message": "/create Login Flow"})

	created := filepath.Join(server, "specs", "api", "login-flow.md")
	if prompt := f.agent.launches()[0].Prompt; !strings.Contains(prompt, "[Focused spec: "+created+"]") {
		t.Errorf("the agent is not told where %s is:\n%s", created, prompt)
	}
	for _, path := range []string{created, filepath.Join(server, "specs", "api", "login-flow", "tokens.md")} {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
	if got := f.resumeInfo(t).FocusedSpec; got != "specs/api/login-flow.md" {
		t.Errorf("the chat is about %q", got)
	}
	var made []string
	for _, m := range f.messages(t) {
		for _, n := range m.NewSpecs {
			made = append(made, m.Role+": "+filepath.Join(n.Folder, n.Path))
		}
	}
	if want := []string{"user: " + created, "assistant: " + filepath.Join(server, "specs", "api", "login-flow", "tokens.md")}; !slices.Equal(made, want) {
		t.Errorf("the chat names the new specs %q, want %q", made, want)
	}
}

// TestAgentTurn_CreateWhileAnotherSpecIsOpen makes the chat one about the new spec, though the
// message comes from the page of another, which is archived here: the new one can be written.
func TestAgentTurn_CreateWhileAnotherSpecIsOpen(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeFanoutSpec(t, ws, ".archive/web/menu.md", "archived", "A menu.", nil, nil)
	f := newTurnFixture(t, []string{ws}, scriptedTurn{stdout: agentReply("s1", "A menu.")}, scriptedTurn{stdout: agentReply("s1", "Drafted.")})
	f.sendAccepted(t, map[string]any{"message": "What is this?", "focused_spec": "specs/web/menu.md"})
	f.sendAccepted(t, map[string]any{"message": "/create Login Flow", "focused_spec": "specs/web/menu.md"})

	const created = "specs/web/login-flow.md"
	if prompt := f.agent.launches()[1].Prompt; !strings.Contains(prompt, "[Focused spec: "+created+"]") || strings.Contains(prompt, "read-only") {
		t.Errorf("the agent is asked\n%s", prompt)
	}
	if got := f.resumeInfo(t).FocusedSpec; got != created {
		t.Errorf("the chat goes on about %q, want %q", got, created)
	}
	for _, m := range f.messages(t)[2:] {
		if m.FocusedSpec != created {
			t.Errorf("the %s message is about %q, want %q", m.Role, m.FocusedSpec, created)
		}
	}
}

// TestAgentTurn_NamesTheSpecWhereItIs gives the agent a path at which the spec can be read,
// also when it is archived or in another folder than the one it works in.
func TestAgentTurn_NamesTheSpecWhereItIs(t *testing.T) {
	t.Parallel()
	app, server := t.TempDir(), t.TempDir()
	writeFanoutSpec(t, app, "ui/menu.md", "drafted", "A menu.", nil, nil)
	writeFanoutSpec(t, app, ".archive/ui/old.md", "archived", "An old menu.", nil, nil)
	writeFanoutSpec(t, server, "api/users.md", "drafted", "Users.", nil, nil)
	for spec, want := range map[string]string{
		"specs/ui/menu.md":   "specs/ui/menu.md",
		"specs/ui/old.md":    "specs/.archive/ui/old.md",
		"specs/api/users.md": filepath.Join(server, "specs", "api", "users.md"),
	} {
		for _, message := range []string{"/summarize", "What is it?"} {
			f := newTurnFixture(t, []string{app, server}, scriptedTurn{stdout: agentReply("s1", "Fine.")})
			f.sendAccepted(t, map[string]any{"message": message, "focused_spec": spec})
			if prompt := f.agent.launches()[0].Prompt; !strings.Contains(prompt, " "+want) {
				t.Errorf("%s about %s does not name %s:\n%s", message, spec, want, prompt)
			}
		}
	}
}

// TestAgentTurn_NoNewSpecInATaskChat refuses to create a spec from a chat about a
// task. The chat stays about the task and takes the next message.
func TestAgentTurn_NoNewSpecInATaskChat(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	f := newTurnFixture(t, []string{ws}, scriptedTurn{stdout: agentReply("s1", "Fine.")}, scriptedTurn{stdout: agentReply("s1", "Fine.")})
	id := seedTask(t, f.store, store.TaskStatusBacklog)
	f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": id})
	wantResponse(t, f.send(t, map[string]any{"message": "/create Login", "focused_task": id}), http.StatusConflict, "chat_about_task")
	if _, err := os.Stat(filepath.Join(ws, "specs")); err == nil {
		t.Error("the refused command created a spec")
	}
	f.sendAccepted(t, map[string]any{"message": "go on", "focused_task": id})
}

// TestAgentTurn_CommandAfterASpace sends commands with a space before them. The
// agent is told once which spec is in focus.
func TestAgentTurn_CommandAfterASpace(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{stdout: agentReply("s1", "ok")},
		scriptedTurn{stdout: agentReply("s1", "ok")})
	f.sendAccepted(t, map[string]any{"message": " /create Dark mode"})
	f.sendAccepted(t, map[string]any{"message": " /summarize", "focused_spec": "specs/local/dark-mode.md"})
	for i, want := range []int{1, 0} {
		prompt := f.agent.launches()[i].Prompt
		if got := strings.Count(prompt, "[Focused spec: "); got != want {
			t.Errorf("prompt %d names the focused spec %d times in front, want %d:\n%s", i+1, got, want, prompt)
		}
	}
}

// TestAgentTurn_DirectivesInTheReply has the agent ask for two specs. The valid
// one is created; the other is reported in the thread as a system message.
func TestAgentTurn_DirectivesInTheReply(t *testing.T) {
	t.Parallel()
	ws := withSpecs(t, t.TempDir())
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentSays("Creating both.\n/spec-new specs/local/cache.md title=\"Cache\"\nCache reads.") +
			agentSays("/spec-new notes/cache.md") +
			agentReply("s1", "Created."),
	})
	f.sendAccepted(t, map[string]any{"message": "split it"})

	s, err := spec.ParseFile(filepath.Join(ws, "specs", "local", "cache.md"))
	if err != nil {
		t.Fatalf("the requested spec was not created: %v", err)
	}
	if s.Title != "Cache" || !strings.Contains(s.Body, "Cache reads.") {
		t.Errorf("spec title %q, body %q; want the title and body of the directive", s.Title, s.Body)
	}
	msgs := f.messages(t)
	if len(msgs) != 3 {
		t.Fatalf("stored %d messages, want user, system and assistant: %+v", len(msgs), msgs)
	}
	if msgs[1].Role != "system" || !strings.HasPrefix(msgs[1].Content, "Couldn't create notes/cache.md: ") {
		t.Errorf("second message = %+v, want the failed directive", msgs[1])
	}
	if msgs[2].Role != "assistant" || msgs[2].Content != "Created." {
		t.Errorf("third message = %+v, want the reply", msgs[2])
	}
}

// TestAgentTurn_NewSpecsOfAProject has a chat of a project write specs. They belong to the
// project, but one below a spec of another project stays with that.
func TestAgentTurn_NewSpecsOfAProject(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeSpecFile(t, ws, "local/old.md", "Old")
	writeSpecFile(t, ws, "local/login.md", "Login")
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout: agentSays("/spec-new specs/local/cache.md title=\"Cache\"\nCache reads.") + agentReply("s1", "Created."),
		onLaunch: func() {
			writeSpecFile(t, ws, "local/cache/keys.md", "Keys")
			writeSpecFile(t, ws, "local/login/links.md", "Links")
			writeSpecFile(t, ws, "local/old.md", "Old and changed")
		},
	})
	projects := f.store.Projects()
	reports, err := projects.Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	login, err := projects.Create("Login", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := projects.TakeSpecs(login.ID, []project.Spec{{Folder: ws, Path: "specs/local/login.md"}}); err != nil {
		t.Fatal(err)
	}
	chat, _ := f.thread(t)
	if err := f.session.Sessions().MoveToProject(chat, reports.ID); err != nil {
		t.Fatal(err)
	}
	f.sendAccepted(t, map[string]any{"message": "split it"})
	all, err := projects.List()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"specs/local/cache.md": reports.ID, "specs/local/cache/keys.md": reports.ID, "specs/local/login/links.md": login.ID, "specs/local/old.md": project.First,
	} {
		if got, _ := project.OfSpec(all, project.Spec{Folder: ws, Path: path}); got != want {
			t.Errorf("%s is in %q, want %q", path, got, want)
		}
	}
}

// TestAgentTurn_Model checks what answers a message: the model that was chosen for it, or
// the one of the settings. An agent of another program does not know the conversation, so it
// is told of it.
func TestAgentTurn_Model(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{stdout: agentReply("s1", "Cookies are simpler.")}, scriptedTurn{stdout: agentReply("s1", "Yes.")},
		scriptedTurn{stdout: agentReply("s2", "No.")}, scriptedTurn{stdout: agentReply("s2", "Yes.")})
	f.runner.On.Default = "opus"
	for i, want := range []struct {
		chosen, on, session string
		told                bool
	}{
		{"", "claude opus", "", false},
		{"sonnet", "claude sonnet", "s1", false},
		{"gpt-5", "codex gpt-5", "", true},
		{"openai", "codex ", "s2", false},
	} {
		f.sendAccepted(t, map[string]any{"message": "can it be done?", "model": want.chosen})
		asked := f.agent.launches()[i]
		if on := string(asked.Harness) + " " + asked.Model; on != want.on || asked.SessionID != want.session {
			t.Errorf("%q ran on %q with the session %q, want %q with %q", want.chosen, on, asked.SessionID, want.on, want.session)
		}
		if told := strings.Contains(asked.Prompt, "Cookies are simpler."); told != want.told {
			t.Errorf("%q was told of the conversation: %v, want %v", want.chosen, told, want.told)
		}
	}
}

// TestAgentTurn_AChosenProgram has a program answer that was chosen, although one is there that
// comes before it. The next message goes on with its session.
func TestAgentTurn_AChosenProgram(t *testing.T) {
	t.Parallel()
	printed, err := os.ReadFile(filepath.Join("..", "harness", "testdata", "pi", "headless-run.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: string(printed)}, scriptedTurn{stdout: string(printed)})
	f.runner.On.Binaries = runnertest.Programs(harness.Claude, harness.OpenCode, harness.Pi)
	for i, chosen := range []string{"pi:openrouter/kimi-k3", "pi:"} {
		f.sendAccepted(t, map[string]any{"message": "what is here?", "model": chosen})
		asked := f.agent.launches()[i]
		if _, model, _ := strings.Cut(chosen, ":"); asked.Harness != harness.Pi || asked.Model != model {
			t.Errorf("%q ran on %s with %q", chosen, asked.Harness, asked.Model)
		}
		if goesOn := asked.SessionID != ""; goesOn != (i > 0) {
			t.Errorf("message %d has the session %q", i, asked.SessionID)
		}
	}
}

// TestAgentTurn_EveryProgram has each program answer, with a recording of what it prints. The
// chat then knows the answer, what the agent did, the session to go on with and what it has
// used.
func TestAgentTurn_EveryProgram(t *testing.T) {
	t.Parallel()
	for id, recording := range map[harness.ID]string{
		harness.Claude:   "headless-run.ndjson",
		harness.Codex:    "headless-run.ndjson",
		harness.Grok:     "headless-run.ndjson",
		harness.OpenCode: "tool-calls.jsonl",
		harness.Pi:       "headless-run.ndjson",
	} {
		t.Run(string(id), func(t *testing.T) {
			t.Parallel()
			printed, err := os.ReadFile(filepath.Join("..", "harness", "testdata", string(id), recording))
			if err != nil {
				t.Fatal(err)
			}
			f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: string(printed)}, scriptedTurn{stdout: string(printed)})
			f.runner.On.Binaries = runnertest.Programs(id)
			f.sendAccepted(t, map[string]any{"message": "what is here?"})
			f.sendAccepted(t, map[string]any{"message": "and now?"})

			want := harness.Listen(id, io.Discard)
			if _, err := want.Write(printed); err != nil {
				t.Fatal(err)
			}
			want.End()
			reply := f.messages(t)[1]
			if want.Words() == "" || reply.Content != want.Words() {
				t.Errorf("reply = %q, want %q", reply.Content, want.Words())
			}
			did := map[harness.EventKind]int{}
			for e := range harness.ReadEvents([]byte(reply.Events)) {
				did[e.Kind]++
			}
			if did[harness.KindToolCallEnd] == 0 || did[harness.KindAssistantText] == 0 || did[harness.KindResult] == 0 {
				t.Errorf("the chat knows of the events %v, want a tool, words and a result", did)
			}
			if asked := f.agent.launches()[1]; asked.Harness != id || want.SessionID == "" || asked.SessionID != want.SessionID {
				t.Errorf("the next message went to %s with the session %q, want %s with %q", asked.Harness, asked.SessionID, id, want.SessionID)
			}
			used, err := store.ReadAgentSessionUsage(f.configDir, workspacetest.DataKey, time.Time{})
			if err != nil || len(used) != 2 {
				t.Fatalf("%d records of use, %v, want one for each reply", len(used), err)
			}
			for i, got := range used {
				got.Timestamp = time.Time{}
				if want := (store.TurnUsageRecord{
					InputTokens: want.Usage.InputTokens, OutputTokens: want.Usage.OutputTokens,
					CacheReadInputTokens: want.Usage.CacheReadTokens, CacheCreationTokens: want.Usage.CacheCreationTokens,
					CostUSD: want.Usage.CostUSD, StopReason: want.StopReason, Sandbox: id, SubAgent: store.SandboxActivityAgentSession,
				}); got != want || got.OutputTokens == 0 {
					t.Errorf("use of reply %d = %+v, want %+v", i+1, got, want)
				}
			}
		})
	}
}

// TestAgentTurn_UseThatCannotBeStored answers although the file with the use of the workspace
// cannot be written, and TestAgentTurn_FailureIsNotUse books nothing for a reply that failed.
func TestAgentTurn_UseThatCannotBeStored(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "Yes.")})
	replaceWithDir(t, store.AgentSessionUsagePath(f.configDir, workspacetest.DataKey))
	f.sendAccepted(t, map[string]any{"message": "can it be done?"})
	if msgs := f.messages(t); len(msgs) != 2 || msgs[1].Content != "Yes." {
		t.Errorf("messages = %+v, want the reply", msgs)
	}
}

// TestAgentTurn_CountsForTheMonth of the person under the rules of their organization.
func TestAgentTurn_CountsForTheMonth(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	testrepo.AtHost(t, ws, "git@github.com:acme/tally.git", false)
	const reply = `{"type":"result","result":"Yes.","session_id":"s1","total_cost_usd":0.25,"usage":{"input_tokens":3,"output_tokens":4,"cache_read_input_tokens":5}}`
	f := newTurnFixture(t, []string{ws}, scriptedTurn{stdout: reply}, scriptedTurn{stdout: strings.Replace(reply, "0.25", "0", 1)})
	book, err := rules.Open(t.TempDir(), func() []string { return []string{"computer"} })
	if err == nil {
		_, err = book.Take("computer", rules.Given{ID: "acme", Rules: rules.Rules{Repositories: []string{"github.com/acme/*"}}})
	}
	if err != nil {
		t.Fatal(err)
	}
	f.h.SetRules(book)
	for range 2 {
		f.sendAccepted(t, map[string]any{"message": "can it be done?"})
	}
	if got := book.Report("computer", "").Spent; len(got) != 1 || got[0].USD != 0.25 || got[0].Tokens != 24 || got[0].Unpriced != 12 {
		t.Errorf("the month has %+v", got)
	}
}

func TestAgentTurn_FailureIsNotUse(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{
		stdout: `{"type":"result","is_error":true,"result":"boom","session_id":"s1","total_cost_usd":0.001}`,
	})
	f.sendAccepted(t, map[string]any{"message": "can it be done?"})
	used, err := store.ReadAgentSessionUsage(f.configDir, workspacetest.DataKey, time.Time{})
	if err != nil || len(used) != 0 {
		t.Errorf("%d records of use, %v, want none", len(used), err)
	}
}

// A message that waited since the version before says which harness is to answer it.
func TestAgentTurn_AMessageOfAnEarlierVersion(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "Yes.")})
	id, _ := f.thread(t)
	waits := `[{"id":"m1","thread":"` + id + `","text":"go on","harness":"codex","sent":"2026-12-01T10:00:00Z"}]`
	if err := os.WriteFile(filepath.Join(f.dir, "waiting.json"), []byte(waits), 0o600); err != nil {
		t.Fatal(err)
	}
	// The next start of the server reads it.
	next := turnFixtureOf(newHandler(t, f.store, f.runner, f.configDir, f.h.Folders(), nil), f.agent, f.runner, f.configDir)
	testwait.For(t, func() bool { return len(next.messages(t)) == 2 })
	if asked := f.agent.launches(); len(asked) != 1 || asked[0].Harness != harness.Codex {
		t.Errorf("asked %+v, want codex once", asked)
	}
}

// TestAgentTurn_SaysOnlyWhatIsNew sends several messages to one chat. An agent that goes on with
// its session has all that it was told: it gets the message, and what is different by now.
func TestAgentTurn_SaysOnlyWhatIsNew(t *testing.T) {
	t.Parallel()
	const chat, specs = "You are the agent of a chat", "Relevant specs already exist"
	ok := scriptedTurn{stdout: agentReply("s1", "ok")}
	shortened := scriptedTurn{stdout: `{"type":"system","subtype":"compact_boundary","session_id":"s1"}` + "\n" + agentReply("s1", "ok")}
	failed := scriptedTurn{stdout: `{"type":"result","result":"no","session_id":"s1","is_error":true}` + "\n"}
	folder := t.TempDir()
	steps := []struct {
		name, message string
		before        func(f *turnFixture)
		turn          scriptedTurn
		has           []string // nothing else than the message when there is none
		hasNot        []string
	}{
		{name: "the first message", message: "hello", turn: ok, has: []string{chat, "clean slate"}},
		{name: "the next", message: "and then?", turn: ok},
		{name: "one that a program could take for its command", message: "/etc/hosts is wrong", turn: ok, has: []string{"The message:"}, hasNot: []string{chat}},
		{name: "after the first spec", message: "a", turn: failed, has: []string{specs}, hasNot: []string{chat}, before: func(*turnFixture) {
			spectest.Write(t, folder, "specs/local/live.md", spectest.Validated)
		}},
		{name: "after a message that failed", message: "b", turn: ok, has: []string{specs}, hasNot: []string{chat}},
		{name: "after it was said", message: "c", turn: shortened},
		{name: "after the program shortened the conversation", message: "d", turn: ok, has: []string{chat, specs}},
		{name: "an agent of another program", message: "e", turn: ok, has: []string{chat, specs, "User: and then?"}, before: func(f *turnFixture) {
			_, cs := f.thread(t)
			info := f.resumeInfo(t)
			info.Harness = harness.Codex
			if err := cs.SaveSession(info); err != nil {
				t.Fatal(err)
			}
		}},
	}
	var turns []scriptedTurn
	for _, step := range steps {
		turns = append(turns, step.turn)
	}
	f := newTurnFixture(t, []string{folder}, turns...)
	for i, step := range steps {
		if step.before != nil {
			step.before(f)
		}
		f.sendAccepted(t, map[string]any{"message": step.message})
		prompt := f.agent.launches()[i].Prompt
		if !strings.HasSuffix(prompt, step.message) || len(step.has) == 0 && prompt != step.message {
			t.Errorf("%s: the agent is told %q", step.name, prompt)
		}
		for _, want := range step.has {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s: the agent is not told %q in %q", step.name, want, prompt)
			}
		}
		for _, not := range step.hasNot {
			if strings.Contains(prompt, not) {
				t.Errorf("%s: the agent is told %q again", step.name, not)
			}
		}
	}
}

// TestAgentTurn_TaskModeRewritesTheTaskPrompt pins a thread to a task. The
// agent sees the refinement instructions and the prompt once and may not edit files, and each reply
// replaces the task's prompt and is recorded as one round.
func TestAgentTurn_TaskModeRewritesTheTaskPrompt(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{stdout: agentReply("s1", markedPrompt("  Better prompt.  "))},
		scriptedTurn{stdout: agentReply("s1", "Done.\n"+markedPrompt("Best prompt."))},
	)
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "rough idea"})
	if err != nil {
		t.Fatal(err)
	}
	threadID, _ := f.thread(t)
	f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": task.ID.String()})
	// The thread stays pinned, so the second message needs no focused task.
	f.sendAccepted(t, map[string]any{"message": "once more"})

	asked := f.agent.launches()
	for i, cmd := range asked {
		if cmd.Permission != harness.PermissionReadOnly || len(cmd.Writable) != 0 || strings.Contains(cmd.Prompt, f.h.Pages().Dir()) {
			t.Errorf("turn %d may edit files", i+1)
		}
	}
	for _, want := range []string{"the prompt of a task on their board", "<task-prompt>", "rough idea", `"backlog"`} {
		if !strings.Contains(asked[0].Prompt, want) {
			t.Errorf("the agent is not told %q:\n%s", want, asked[0].Prompt)
		}
	}
	if got := asked[1].Prompt; got != "once more" { // it has written the prompt that the task has now
		t.Errorf("then it is told %q", got)
	}

	got, err := f.store.GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Prompt != "Best prompt." {
		t.Errorf("task prompt = %q, want the last one that a reply marked", got.Prompt)
	}
	want := []store.PromptRoundData{
		{ThreadID: threadID, Round: 1, PrevPrompt: "rough idea", NewPrompt: "Better prompt."},
		{ThreadID: threadID, Round: 2, PrevPrompt: "Better prompt.", NewPrompt: "Best prompt."},
	}
	if rounds := recordedRounds(t, f.store, task.ID); !slices.Equal(rounds, want) {
		t.Errorf("recorded rounds = %+v, want %+v", rounds, want)
	}
	msgs := f.messages(t)
	if msgs[1].PlanRound != 1 || msgs[3].PlanRound != 2 {
		t.Errorf("replies carry rounds %d and %d, want 1 and 2", msgs[1].PlanRound, msgs[3].PlanRound)
	}
	if msgs[3].Content != "Done.\n\nBest prompt." {
		t.Errorf("the chat shows %q, want the reply without the marks", msgs[3].Content)
	}
	if got := f.resumeInfo(t).FocusedTask; got != task.ID.String() {
		t.Errorf("session focuses task %q, want %s", got, task.ID)
	}
}

// recordedRounds returns the prompt rounds recorded for a task, in order.
func recordedRounds(t *testing.T, s *store.Store, id uuid.UUID) []store.PromptRoundData {
	t.Helper()
	events, err := s.GetEvents(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	var rounds []store.PromptRoundData
	for _, ev := range events {
		if ev.EventType != store.EventTypePromptRound {
			continue
		}
		var data store.PromptRoundData
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		rounds = append(rounds, data)
	}
	return rounds
}

// markedPrompt is a reply that changes the prompt of the task.
func markedPrompt(prompt string) string {
	return "<task-prompt>\n" + prompt + "\n</task-prompt>"
}

// TestAgentTurn_AnswerLeavesTheTaskPrompt has the agent ask back in a chat about
// a task. The prompt of the task stays, there is no round to undo, and the agent
// was told how to change the prompt also with a template of the user's own.
func TestAgentTurn_AnswerLeavesTheTaskPrompt(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "Which database do you use?")})
	id := seedTask(t, f.store, store.TaskStatusBacklog)
	f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": id})

	if task, _ := f.store.GetTask(t.Context(), uuid.MustParse(id)); task.Prompt != "seed" {
		t.Errorf("task prompt = %q, want it unchanged", task.Prompt)
	}
	if msgs := f.messages(t); len(msgs) != 2 || msgs[1].Content != "Which database do you use?" || msgs[1].PlanRound != 0 {
		t.Errorf("messages = %+v, want the question without a round", msgs)
	}
	if prompt := f.agent.launches()[0].Prompt; !strings.Contains(prompt, agentsession.TaskPromptRules) {
		t.Errorf("the agent was not told how to change the prompt:\n%s", prompt)
	}
}

// TestAgentTurn_TaskThatCannotChange sends messages to a chat about a task whose
// prompt is fixed. They are refused with the reason and leave no trace.
func TestAgentTurn_TaskThatCannotChange(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	started := seedTask(t, f.store, store.TaskStatusInProgress)
	rec := f.send(t, map[string]any{"message": "refine it", "focused_task": started})
	wantResponse(t, rec, http.StatusConflict, "chat_task_started")

	_, cs := f.thread(t)
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: uuid.NewString()}); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, f.send(t, map[string]any{"message": "refine it"}), http.StatusConflict, "chat_task_gone")

	if msgs := f.messages(t); len(msgs) != 0 {
		t.Errorf("messages = %+v, want none", msgs)
	}
	if n := len(f.agent.launches()); n != 0 {
		t.Errorf("agent launched %d times, want 0", n)
	}
}

// TestAgentTurn_TaskThatStartsMeanwhile starts, or removes, the task while the
// agent rewrites its prompt. The chat keeps the reply and says that the task
// did not get it.
func TestAgentTurn_TaskThatStartsMeanwhile(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(s *store.Store, id uuid.UUID) error
		reason string
	}{
		"started": {func(s *store.Store, id uuid.UUID) error {
			return s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress)
		}, "The text of this task can no longer be changed, because the task has already started. Create a new task instead."},
		"deleted": {func(s *store.Store, id uuid.UUID) error {
			return s.DeleteTask(t.Context(), id, "")
		}, "The task of this chat no longer exists. Start a new chat."},
	} {
		t.Run(name, func(t *testing.T) {
			var f *turnFixture
			var id string
			f = newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{
				stdout: agentReply("s1", markedPrompt("new")),
				onLaunch: func() {
					if err := tc.change(f.store, uuid.MustParse(id)); err != nil {
						t.Error(err)
					}
				},
			})
			id = seedTask(t, f.store, store.TaskStatusBacklog)
			f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": id})

			msgs := f.messages(t)
			if len(msgs) != 3 || msgs[1].Content != "new" || msgs[1].PlanRound != 0 ||
				msgs[2].Role != "system" || msgs[2].Content != tc.reason {
				t.Errorf("messages = %+v, want the reply without a round and why the task kept its prompt", msgs)
			}
			if task, err := f.store.GetTask(t.Context(), uuid.MustParse(id)); err == nil && task.Prompt != "seed" {
				t.Errorf("task prompt = %q, want it unchanged", task.Prompt)
			}
		})
	}
}

// failOnPromptRoundBackend refuses to persist prompt_round events.
type failOnPromptRoundBackend struct{ store.StorageBackend }

func (b failOnPromptRoundBackend) SaveEvent(id uuid.UUID, seq int, ev store.TaskEvent) error {
	if ev.EventType == store.EventTypePromptRound {
		return errors.New("injected event failure")
	}
	return b.StorageBackend.SaveEvent(id, seq, ev)
}

// TestAgentTurn_PromptKeptWithoutItsEvent keeps the new prompt when the event
// that records the round cannot be written.
func TestAgentTurn_PromptKeptWithoutItsEvent(t *testing.T) {
	t.Parallel()
	fs, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewStore(t, failOnPromptRoundBackend{fs})
	if err != nil {
		t.Fatal(err)
	}
	f := newTurnFixtureWithStore(t, s, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", markedPrompt("new"))})
	id := seedTask(t, s, store.TaskStatusBacklog)
	f.sendAccepted(t, map[string]any{"message": "refine it", "focused_task": id})
	if task, _ := s.GetTask(t.Context(), uuid.MustParse(id)); task.Prompt != "new" {
		t.Errorf("prompt = %q, want the reply", task.Prompt)
	}
	if msgs := f.messages(t); len(msgs) != 2 || msgs[1].PlanRound != 1 {
		t.Errorf("messages = %+v, want the reply with round 1", msgs)
	}
}

// TestAgentTurn_StaleSessionIsRetried lets the harness refuse to resume. The
// server drops the session and tries once more with the conversation so far in
// the prompt; what the retry does is what the user sees.
func TestAgentTurn_StaleSessionIsRetried(t *testing.T) {
	t.Parallel()
	const focused = "specs/local/login.md"
	cases := []struct {
		name        string
		retry       scriptedTurn
		wantReply   string
		wantSession string
	}{
		{"the retry answers", scriptedTurn{stdout: agentReply("s2", "Recovered.")}, "Recovered.", "s2"},
		{"the retry cannot start", scriptedTurn{launchErr: errors.New("binary missing")}, "The agent could not start. Settings › Models shows what is missing.", ""},
		{"the retry exits early", scriptedTurn{exitCode: 3}, "The agent stopped before finishing its reply. Check its account in Settings › Models.", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: staleSessionReply, exitCode: 1}, tc.retry)
			_, cs := f.thread(t)
			if err := cs.AppendMessage(agentsession.Message{Role: "assistant", Content: "We chose cookies."}); err != nil {
				t.Fatal(err)
			}
			if err := cs.SaveSession(agentsession.ResumeInfo{SessionID: "gone", Harness: harness.Claude, FocusedSpec: focused}); err != nil {
				t.Fatal(err)
			}
			f.sendAccepted(t, map[string]any{"message": "go on"})

			cmds := f.agent.launches()
			if len(cmds) != 2 {
				t.Fatalf("agent launched %d times, want 2", len(cmds))
			}
			if id := cmds[0].SessionID; id != "gone" {
				t.Errorf("first launch resumed %q, want the stored session", id)
			}
			if id := cmds[1].SessionID; id != "" {
				t.Errorf("retry resumed %q, want a fresh session", id)
			}
			prompt := cmds[1].Prompt
			instructions, said := strings.Index(prompt, "You are the agent of a chat"), strings.Index(prompt, "Assistant: We chose cookies.")
			if instructions != 0 || said < 0 || !strings.HasSuffix(prompt, "go on") {
				t.Errorf("the retry has not the instructions, the conversation so far and the message:\n%s", prompt)
			}

			msgs := f.messages(t)
			if last := msgs[len(msgs)-1]; last.Role != "assistant" || last.Content != tc.wantReply {
				t.Errorf("last message = %+v, want %q", last, tc.wantReply)
			}
			if got := f.resumeInfo(t); got.SessionID != tc.wantSession || got.FocusedSpec != focused {
				t.Errorf("session = %+v, want id %q still pinned to %s", got, tc.wantSession, focused)
			}
		})
	}
}

// TestAgentTurn_RetryKeepsTheRestrictions lets the harness refuse to resume in a
// thread that refines a task. The second try may not edit files either, and
// can change the prompt of the task.
func TestAgentTurn_RetryKeepsTheRestrictions(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{stdout: staleSessionReply, exitCode: 1},
		scriptedTurn{stdout: agentReply("s2", markedPrompt("Better prompt."))})
	id := seedTask(t, f.store, store.TaskStatusBacklog)
	_, cs := f.thread(t)
	if err := cs.SaveSession(agentsession.ResumeInfo{SessionID: "gone", Harness: harness.Claude, FocusedTask: id}); err != nil {
		t.Fatal(err)
	}
	f.sendAccepted(t, map[string]any{"message": "refine it"})

	cmds := f.agent.launches()
	if len(cmds) != 2 {
		t.Fatalf("agent launched %d times, want 2", len(cmds))
	}
	for i, cmd := range cmds {
		if cmd.Permission != harness.PermissionReadOnly {
			t.Errorf("launch %d may edit files", i+1)
		}
	}
	if task, _ := f.store.GetTask(t.Context(), uuid.MustParse(id)); task.Prompt != "Better prompt." {
		t.Errorf("task prompt = %q, want the reply of the second try", task.Prompt)
	}
	if got := f.resumeInfo(t); got.SessionID != "s2" || got.FocusedTask != id {
		t.Errorf("session = %+v, want s2 still pinned to the task", got)
	}
}

// TestAgentTurn_MessagesSentTogether posts messages at the same moment. The
// agent answers one after the other, and each of them once.
func TestAgentTurn_MessagesSentTogether(t *testing.T) {
	t.Parallel()
	const n = 8
	answered := make(chan struct{})
	turns := slices.Repeat([]scriptedTurn{{stdout: agentReply("s1", "ok"), onLaunch: func() { <-answered }}}, n)
	f := newTurnFixture(t, []string{t.TempDir()}, turns...)
	start := make(chan struct{})
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hi"}`).Code
		})
	}
	close(start)
	wg.Wait()
	close(answered)
	testwait.For(t, func() bool { return len(f.messages(t)) == 2*n })

	if want := slices.Repeat([]int{http.StatusAccepted}, n); !slices.Equal(codes, want) {
		t.Errorf("answers = %v, want %v", codes, want)
	}
	seen := map[string]bool{}
	for i, m := range f.messages(t) {
		if want := []string{"user", "assistant"}[i%2]; m.Role != want {
			t.Errorf("message %d is of the %s, want the %s", i, m.Role, want)
		}
		if m.Role == "user" && seen[m.ID] {
			t.Errorf("message %s was answered twice", m.ID)
		}
		seen[m.ID] = true
	}
	if got := len(f.agent.launches()); got != n {
		t.Errorf("agent launched %d times, want %d", got, n)
	}
}

// TestAgentTurn_StaysInItsWorkspace opens another workspace while the agent
// answers. The specs, the prompt, the reply and the usage of the turn belong to
// the workspace the message was sent in.
func TestAgentTurn_StaysInItsWorkspace(t *testing.T) {
	t.Parallel()
	for _, taskMode := range []bool{false, true} {
		reply := "Done."
		if taskMode {
			reply = markedPrompt("Done.")
		}
		t.Run(map[bool]string{false: "specs", true: "task"}[taskMode], func(t *testing.T) {
			first, second := withSpecs(t, t.TempDir()), t.TempDir()
			configDir := t.TempDir()
			wsMgr := workspacetest.Manager(t, configDir)
			own, err := wsMgr.Create("", []string{first}, "")
			if err != nil {
				t.Fatal(err)
			}
			other, err := wsMgr.Create("", []string{second}, "")
			if err != nil {
				t.Fatal(err)
			}
			agent := &scriptedAgent{}
			runner := &runnertest.MockRunner{Backend: agent, On: runnertest.Ready()}
			h := NewHandler(core.New(wsMgr, computer.New(), runner, configDir, nil))
			agent.turns = []scriptedTurn{{
				stdout:   agentSays("/spec-new specs/local/flow.md title=\"Flow\"\nBody.") + agentReply("s1", reply),
				onLaunch: func() { openTestBoard(t, h, other.ID) },
			}}
			f := turnFixtureOf(openTestBoard(t, h, own.ID), agent, runner, configDir)
			firstChat(t, f.session)
			_, conversation := f.thread(t)
			body := map[string]any{"message": "write it"}
			id := seedTask(t, f.store, store.TaskStatusBacklog)
			if taskMode {
				body["focused_task"] = id
			}
			f.sendAccepted(t, body)
			testwait.For(t, func() bool { return len(f.h.PendingBackground()) == 0 })

			if taskMode {
				if task, _ := f.store.GetTask(t.Context(), uuid.MustParse(id)); task.Prompt != "Done." {
					t.Errorf("task prompt = %q, want the reply", task.Prompt)
				}
			} else if _, err := os.Stat(filepath.Join(first, "specs/local/flow.md")); err != nil {
				t.Errorf("the spec is not in the workspace of the message: %v", err)
			}
			if entries, err := os.ReadDir(second); err != nil || len(entries) != 0 {
				t.Errorf("the other workspace has %v (err %v), want nothing", entries, err)
			}
			if msgs, err := conversation.Messages(); err != nil || len(msgs) != 2 {
				t.Errorf("messages = %+v (err %v), want the message and its reply", msgs, err)
			}
			for group, want := range map[string]int{own.DataKey: 1, other.DataKey: 0} {
				if recs, err := store.ReadAgentSessionUsage(configDir, group, time.Time{}); err != nil || len(recs) != want {
					t.Errorf("usage records of %q = %d (err %v), want %d", group, len(recs), err, want)
				}
			}
		})
	}
}

// TestAgentTurn_PanicFreesTheSession recovers from a panic in the backend, so
// the next message is accepted instead of finding the agent busy forever.
func TestAgentTurn_PanicFreesTheSession(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{onLaunch: func() { panic("backend bug") }},
		scriptedTurn{stdout: agentReply("s1", "Back.")},
	)
	f.sendAccepted(t, map[string]any{"message": "one"})
	f.sendAccepted(t, map[string]any{"message": "two"})
	msgs := f.messages(t)
	if last := msgs[len(msgs)-1]; last.Content != "Back." {
		t.Errorf("last message = %+v, want the reply of the second turn", last)
	}
}

// TestAgentTurn_RefusedMessages lists the messages that start no turn.
func TestAgentTurn_RefusedMessages(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	delete(f.runner.On.Binaries, harness.Grok)
	f.runner.On.Binaries[harness.Pi] = "/nowhere/pi"
	cases := []struct {
		name, body string
		code       int
		text       string
	}{
		{"the body is not JSON", "{", http.StatusBadRequest, "invalid_body"},
		{"the task id is not a UUID", `{"message":"hi","focused_task":"7"}`, http.StatusBadRequest, "invalid_id"},
		{"nothing here runs the model", `{"message":"hi","model":"grok"}`, http.StatusBadRequest, "chat_model_unusable"},
		{"the program that was chosen is missing", `{"message":"hi","model":"pi:groq/kimi-k2"}`, http.StatusBadRequest, "chat_model_unusable"},
		{"the command lacks its title", `{"message":"/create"}`, http.StatusBadRequest, "chat_spec_without_title"},
		{"the thread does not exist", `{"message":"hi","thread":"nope"}`, http.StatusNotFound, "chat_not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", tc.body), tc.code, tc.text)
		})
	}
	if msgs := f.messages(t); len(msgs) != 0 {
		t.Errorf("refused messages were stored: %+v", msgs)
	}
	if n := len(f.agent.launches()); n != 0 {
		t.Errorf("agent launched %d times, want 0", n)
	}

	history := newStaticWorkspaceHandler(t, nil)
	rec := callRoute(t, history.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hi"}`)
	wantResponse(t, rec, http.StatusServiceUnavailable, "no_workspace")
}

// The agent at latere.ai gets no chat and no task of an organization. Without a choice it is not
// taken either, because its program would not know whose the workspace is.
func TestAgentTurn_NotAtLatereForAnOrganization(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "Hello.")})
	f.runner.On = harness.Computer{Binaries: harness.Binaries{harness.Topos: f.runner.On.Binaries[harness.Claude]}, Hosted: harness.Hosted{Ready: true}}
	f.runner.OfOrganization = []string{f.h.ID()}
	for _, body := range []string{`{"message":"hi"}`, `{"message":"hi","model":"latere/quick"}`} {
		wantResponse(t, callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", body), http.StatusConflict, "model_personal_only")
	}
	task := callRoute(t, f.h.CreateTask, http.MethodPost, "/api/tasks", `{"prompt":"go","model":"latere/quick"}`)
	wantResponse(t, task, http.StatusConflict, "model_personal_only")
	if n := len(f.agent.launches()); n != 0 {
		t.Errorf("agent launched %d times, want 0", n)
	}
	f.runner.OfOrganization = nil
	f.sendAccepted(t, map[string]any{"message": "hi", "model": "latere/quick"})
	if n := len(f.agent.launches()); n == 0 {
		t.Error("in a workspace of the person it answers nothing")
	}
}

// TestAgentTurn_FirstChat writes in a workspace that has no chat. A refused message leaves it
// so, and the first one that is taken makes the chat it stands in.
func TestAgentTurn_FirstChat(t *testing.T) {
	t.Parallel()
	agent := &scriptedAgent{turns: []scriptedTurn{{stdout: agentReply("s1", "Hello.")}}}
	runner := &runnertest.MockRunner{Backend: agent, On: runnertest.Ready()}
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	configDir := t.TempDir()
	f := turnFixtureOf(newHandler(t, s, runner, configDir, []string{t.TempDir()}, nil), agent, runner, configDir)
	chats := f.session.Sessions()

	wantResponse(t, callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/x", `{"message":" "}`), http.StatusBadRequest, "chat_message_empty")
	if all := chats.List(true); len(all) != 0 {
		t.Fatalf("chats before the first message = %+v, want none", all)
	}
	f.sendAccepted(t, map[string]any{"message": "hi"})
	all := chats.List(true)
	if len(all) != 1 || chats.ActiveID() != all[0].ID {
		t.Fatalf("chats = %+v with %q active, want the one of the message", all, chats.ActiveID())
	}
	if messages := f.messages(t); len(messages) != 2 || messages[0].Content != "hi" {
		t.Errorf("messages = %+v, want the first one and its answer", messages)
	}
}

// TestAgentTurn_UnusableMessageLog puts a directory where the message log
// belongs. Reading, sending and clearing each report a server error, and no
// turn starts for a message that was not stored.
func TestAgentTurn_UnusableMessageLog(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	replaceWithDir(t, f.messagesPath())

	wantResponse(t, callRoute(t, f.h.GetAgentMessages, http.MethodGet, "/api/agent/messages", ""), http.StatusInternalServerError, "chat_unreadable")
	wantResponse(t, callRoute(t, f.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hi"}`),
		http.StatusInternalServerError, "chat_not_saved")
	wantResponse(t, callRoute(t, f.h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages", ""), http.StatusInternalServerError, "chat_not_saved")
	if n := len(f.agent.launches()); n != 0 {
		t.Errorf("agent launched %d times, want 0", n)
	}
}

// TestAgentTurn_FailureThatCannotBeStored ends the turn normally when the
// message log breaks while the agent runs.
func TestAgentTurn_FailureThatCannotBeStored(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	log := f.messagesPath()
	f.agent.turns = []scriptedTurn{{
		launchErr: errors.New("binary missing"),
		onLaunch:  func() { replaceWithDir(t, log) },
	}}
	f.sendAccepted(t, map[string]any{"message": "hi"})
	if f.session.BusyThreadID() != "" {
		t.Error("the session is still busy")
	}
}

// TestAgentTurn_MessagesAreFoundByATime refuses what is not a time.
func TestAgentTurn_MessagesAreFoundByATime(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	for _, wrong := range []string{"before=yesterday", "from=yesterday"} {
		rec := callRoute(t, f.h.GetAgentMessages, http.MethodGet, "/api/agent/messages?"+wrong, "")
		wantResponse(t, rec, http.StatusBadRequest, "chat_time_invalid")
	}
}

// TestAgentTurn_StoppedReply stops the agent in the middle of its answer. What
// had arrived is kept, and the conversation says that the reply was stopped
// instead of blaming the agent.
func TestAgentTurn_StoppedReply(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	for name, stop := range map[string]func(){
		"by an interrupt":        func() { f.session.Interrupt("") },
		"with the whole session": f.session.Stop,
	} {
		for _, said := range []string{"First I read the", ""} {
			_, cs := f.thread(t)
			if err := cs.Clear(); err != nil {
				t.Fatal(err)
			}
			out := ""
			want := []string{"user", "system"}
			if said != "" {
				out, want = agentSays(said), []string{"user", "assistant", "system"}
			}
			f.agent.turns = []scriptedTurn{{stdout: out, exitCode: -1, onLaunch: stop}}
			f.sendAccepted(t, map[string]any{"message": "explain the store"})
			testwait.For(t, func() bool { return len(f.messages(t)) == len(want) })

			msgs := f.messages(t)
			var roles []string
			for _, m := range msgs {
				roles = append(roles, m.Role)
			}
			if !slices.Equal(roles, want) || msgs[len(msgs)-1].Content != "The reply was stopped before it was complete." || (said != "" && msgs[1].Content != said) {
				t.Errorf("stopped %s after %q: messages = %+v", name, said, msgs)
			}
		}
	}
}

// TestAgentTurn_InterruptIsScopedToTheThread refuses to stop another thread's
// turn and stops the named thread's own.
func TestAgentTurn_InterruptIsScopedToTheThread(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	defer beginTurn(t, f.session, "t1").End()

	rec := callRoute(t, f.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread=t2", "")
	wantResponse(t, rec, http.StatusConflict, "chat_not_running")
	if f.session.BusyThreadID() == "" {
		t.Fatal("the other thread's turn was stopped")
	}
	rec = callRoute(t, f.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread=t1", "")
	wantResponse(t, rec, http.StatusOK, "interrupted")
	if f.session.BusyThreadID() != "" {
		t.Error("the thread's own turn still runs")
	}
}

// TestAgentTurn_StreamWithoutATurn covers the two ways the live stream ends
// without output: the client leaves while the server waits for a turn, and the
// connection cannot stream.
func TestAgentTurn_StreamWithoutATurn(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	rec := httptest.NewRecorder()
	f.h.StreamAgentMessages(rec, httptest.NewRequest(http.MethodGet, "/api/agent/messages/stream", nil).WithContext(ctx))
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("wrote %q with headers %v to a client that left", rec.Body.String(), rec.Header())
	}

	defer beginTurn(t, f.session, "").End()
	w := newNonFlushingWriter()
	f.h.StreamAgentMessages(w, httptest.NewRequest(http.MethodGet, "/api/agent/messages/stream", nil))
	if w.code != http.StatusInternalServerError || !strings.Contains(w.Body(), "streaming_unsupported") {
		t.Errorf("response = %d %q, want 500 streaming_unsupported", w.code, w.Body())
	}
}

// TestAgentTurn_TitleThatCannotBeUsed keeps the default thread name when the
// title model fails or answers with blanks.
func TestAgentTurn_TitleThatCannotBeUsed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		title string
		err   error
	}{{"", errors.New("model unavailable")}, {"", nil}, {"   ", nil}} {
		f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "ok")})
		f.runner.GenerateAgentSessionTitleFn = func(context.Context, runner.Job, string) (string, error) { return tc.title, tc.err }
		f.sendAccepted(t, map[string]any{"message": "refactor auth"})
		testwait.For(t, func() bool { return len(f.h.PendingBackground()) == 0 })
		if meta, _ := f.session.Sessions().Meta(f.session.Sessions().ActiveID()); meta.Name != "Chat 1" {
			t.Errorf("title %q with error %v renamed the thread to %q", tc.title, tc.err, meta.Name)
		}
	}
}

// untilNamed waits until a chat has a name.
func (f *turnFixture) untilNamed(t *testing.T, id, name string) {
	t.Helper()
	testwait.For(t, func() bool {
		meta, err := f.session.Sessions().Meta(id)
		return err == nil && meta.Name == name
	})
}

// An agent writes the title of a chat, which can take longer than the answer. The answer is
// over without it, and the next message can be sent.
func TestAgentTurn_NobodyWaitsForTheTitle(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()},
		scriptedTurn{stdout: agentReply("s1", "Hey!")}, scriptedTurn{stdout: agentReply("s1", "Sure.")})
	titled := make(chan string)
	f.runner.GenerateAgentSessionTitleFn = func(_ context.Context, _ runner.Job, message string) (string, error) {
		return <-titled + " " + message, nil
	}
	id, _ := f.thread(t)
	f.sendAccepted(t, map[string]any{"message": "hey"})
	f.sendAccepted(t, map[string]any{"message": "help me"})
	if got := f.messages(t); len(got) != 4 || got[3].Content != "Sure." {
		t.Errorf("messages = %+v, want both answered before there is a title", got)
	}
	// Both messages asked for one. The first that comes stays.
	titled <- "About"
	testwait.For(t, func() bool {
		meta, err := f.session.Sessions().Meta(id)
		return err == nil && strings.HasPrefix(meta.Name, "About ")
	})
	titled <- "Later"
	testwait.For(t, func() bool { return len(f.h.PendingBackground()) == 0 })
	if meta, _ := f.session.Sessions().Meta(id); !strings.HasPrefix(meta.Name, "About ") {
		t.Errorf("the chat is called %q, want the name that it had", meta.Name)
	}
}

// A chat that somebody has named keeps the name, and no agent is asked for another one.
func TestAgentTurn_TitlesOnlyWhatHasNoName(t *testing.T) {
	t.Parallel()
	f := newTurnFixture(t, []string{t.TempDir()}, scriptedTurn{stdout: agentReply("s1", "ok")})
	f.runner.GenerateAgentSessionTitleFn = func(context.Context, runner.Job, string) (string, error) {
		t.Error("an agent was asked for a title")
		return "", nil
	}
	id, _ := f.thread(t)
	if err := f.session.Sessions().Rename(id, "Mine"); err != nil {
		t.Fatal(err)
	}
	f.sendAccepted(t, map[string]any{"message": "refactor auth"})
	testwait.For(t, func() bool { return len(f.h.PendingBackground()) == 0 })
	f.untilNamed(t, id, "Mine")
}
