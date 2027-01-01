// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// slowAgent answers a message when the test says so. What it is asked is in the
// order in which it was asked.
type slowAgent struct {
	executor.Backend
	mu    sync.Mutex
	asked []*slowAnswer
}

type slowAnswer struct {
	errorSessionHandle
	prompt string
	said   *strings.Reader // what is left of its output
	over   chan struct{}
	once   sync.Once
}

func (a *slowAgent) Launch(_ context.Context, s executor.Spec) (executor.Handle, error) {
	answer := &slowAnswer{prompt: s.Prompt, said: strings.NewReader(""), over: make(chan struct{})}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, answer)
	return answer, nil
}

func (s *slowAnswer) end() { s.once.Do(func() { close(s.over) }) }

// say ends the answer with a text.
func (s *slowAnswer) say(text string) {
	s.said = strings.NewReader(agentReply("s1", text))
	s.end()
}

func (s *slowAnswer) Stdout() io.ReadCloser { return io.NopCloser(s) }

func (s *slowAnswer) Read(p []byte) (int, error) {
	<-s.over
	return s.said.Read(p)
}

func (s *slowAnswer) Kill() error {
	s.end()
	return nil
}

// waitingChats is a server with a slow agent, whose chats outlive a restart.
type waitingChats struct {
	t         *testing.T
	configDir string
	folder    string // of the workspace
	store     *store.Store
	h         *Board
	session   *agentsession.Runtime
	agent     *slowAgent
	joins     func(*Handler) *core.Team // connects it to a team, before the board opens
	team      *core.Team
}

func newWaitingChats(t *testing.T) *waitingChats {
	t.Helper()
	c := newWaitingChatsOf(t, nil)
	c.start()
	return c
}

// newWaitingChatsOf does not start it yet.
func newWaitingChatsOf(t *testing.T, joins func(*Handler) *core.Team) *waitingChats {
	t.Helper()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &waitingChats{t: t, configDir: t.TempDir(), folder: t.TempDir(), store: s, joins: joins}
}

// start starts the server on what is on disk.
func (c *waitingChats) start() {
	c.agent = &slowAgent{}
	h := NewHandler(core.New(workspacetest.One(c.t, c.configDir, c.store, c.folder), computer.New(), &runnertest.MockRunner{Backend: c.agent}, c.configDir, nil))
	if c.joins != nil {
		c.team = c.joins(h)
	}
	c.h = openTestBoard(c.t, h, workspacetest.ID)
	c.session = c.h.Chats
	c.t.Cleanup(c.stop)
}

// stop ends the server as a shutdown does.
func (c *waitingChats) stop() {
	c.session.Stop()
	c.free()
}

// crash ends the server as a loss of power does: what is on disk stays as it was before.
func (c *waitingChats) crash() {
	c.t.Helper()
	left := c.t.TempDir()
	if err := os.CopyFS(left, os.DirFS(c.configDir)); err != nil {
		c.t.Fatal(err)
	}
	c.stop()
	c.configDir = left
}

// listed is the file with the messages that wait.
func (c *waitingChats) listed() string {
	return filepath.Join(c.configDir, "agent-sessions", workspacetest.DataKey, "waiting.json")
}

// free waits until the agent has nothing left to answer.
func (c *waitingChats) free() {
	c.t.Helper()
	testwait.For(c.t, func() bool { return c.session.BusyThreadID() == "" })
}

func (c *waitingChats) chat(name string, about agentsession.ResumeInfo) string {
	c.t.Helper()
	meta, err := c.session.Sessions().Create(name, "", about)
	if err != nil {
		c.t.Fatal(err)
	}
	testwait.Tick(c.t) // the chats are in the order of their last use
	return meta.ID
}

func (c *waitingChats) send(chat, text, want string) {
	c.t.Helper()
	rec := callRoute(c.t, c.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"`+text+`","thread":"`+chat+`"}`)
	wantResponse(c.t, rec, http.StatusAccepted, `"`+want+`"`)
}

// answers waits until the agent is asked for the nth time, checks what it is
// asked, and returns the answer for the test to end.
func (c *waitingChats) answers(n int, text string) *slowAnswer {
	c.t.Helper()
	var got *slowAnswer
	testwait.For(c.t, func() bool {
		c.agent.mu.Lock()
		defer c.agent.mu.Unlock()
		if len(c.agent.asked) < n {
			return false
		}
		got = c.agent.asked[n-1]
		return true
	})
	if !strings.Contains(got.prompt, text) {
		c.t.Fatalf("question %d to the agent is %q, want %q", n, got.prompt, text)
	}
	return got
}

// waiting returns what the list of chats says about the messages that wait.
func (c *waitingChats) waiting(chat string) []core.WaitingMessage {
	c.t.Helper()
	list := decodeResponse[threadList](c.t, callRoute(c.t, c.h.ListAgentSessions, http.MethodGet, "/api/agent/sessions?includeArchived=true", ""))
	i := slices.IndexFunc(list.Threads, func(s core.ThreadSummary) bool { return s.ID == chat })
	if i < 0 {
		c.t.Fatalf("chat %s is not listed", chat)
	}
	return list.Threads[i].Waiting
}

func (c *waitingChats) texts(chat string) []string {
	c.t.Helper()
	var out []string
	for _, m := range c.waiting(chat) {
		out = append(out, m.Text)
	}
	return out
}

// said returns what the person said in a chat, as its history has it.
func (c *waitingChats) said(chat string) []string {
	c.t.Helper()
	return c.by("user", chat)
}

// by returns what one role said in a chat.
func (c *waitingChats) by(role, chat string) []string {
	c.t.Helper()
	conversation, err := c.session.Sessions().Store(chat)
	if err != nil {
		c.t.Fatal(err)
	}
	messages, err := conversation.Messages()
	if err != nil {
		c.t.Fatal(err)
	}
	var out []string
	for _, m := range messages {
		if m.Role == role {
			out = append(out, m.Content)
		}
	}
	return out
}

func (c *waitingChats) takeBack(chat, id string) int {
	c.t.Helper()
	return callRoute(c.t, c.h.TakeChatMessageBack, http.MethodDelete, "/x", "", "id", chat, "message", id).Code
}

// What is sent while the agent answers is answered after it, in the order in
// which it was sent, whichever chat it is in.
func TestWaiting_InTheOrderOfAllChats(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(b, "second", "waits")
	c.send(a, "third", "waits")
	if got := c.texts(a); !slices.Equal(got, []string{"third"}) {
		t.Errorf("%q wait in A, want the third", got)
	}
	if got := c.said(b); got != nil {
		t.Errorf("the chat has %q before the agent was asked", got)
	}

	c.answers(1, "first").end()
	second := c.answers(2, "second")
	if got := c.waiting(b); got != nil {
		t.Errorf("%+v waits although the agent has it", got)
	}
	second.end()
	c.answers(3, "third").end()
	c.free()
	if got := c.said(a); !slices.Equal(got, []string{"first", "third"}) {
		t.Errorf("A has %q", got)
	}
}

// A person who stops an answer gets the next one.
func TestWaiting_GoesOnAfterAStoppedAnswer(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.answers(1, "first")
	c.send(a, "second", "waits")
	rec := callRoute(t, c.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread="+a, "")
	wantResponse(t, rec, http.StatusOK, "interrupted")
	c.answers(2, "second").end()
}

// The messages that wait are there after a restart and are answered then, each
// one once: also the one that the agent got just before the server ended, which
// it may still have listed.
func TestWaiting_OverARestart(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	first := c.answers(1, "first")
	c.send(a, "second", "waits")
	c.send(a, "third", "waits")
	listed := c.listed()
	before, err := os.ReadFile(listed)
	if err != nil {
		t.Fatal(err)
	}
	first.end()
	c.answers(2, "second")
	c.stop()
	if err := os.WriteFile(listed, before, 0o600); err != nil {
		t.Fatal(err)
	}

	c.start()
	c.answers(1, "third").end()
	c.free()
	if got := c.said(a); !slices.Equal(got, []string{"first", "second", "third"}) {
		t.Errorf("the chat has %q, want each message once", got)
	}
}

// A chat whose question was with the agent when the server died says that no reply comes, as
// after a stop by a person: once, however often the server starts. The message that waited
// behind it is answered.
func TestWaiting_OverACrash(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	stopped := []string{"The reply was stopped before it was complete."}
	a, b, done := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{}), c.chat("C", agentsession.ResumeInfo{})
	c.send(done, "earlier", "accepted")
	c.answers(1, "earlier").say("Done.")
	c.free()
	c.send(a, "why is the build red?", "accepted")
	c.answers(2, "why is the build red?")
	c.send(b, "and the tests?", "waits")
	c.crash()

	c.start()
	c.answers(1, "and the tests?")
	if got := c.by("system", a); !slices.Equal(got, stopped) || c.waiting(a) != nil {
		t.Errorf("the chat says %q and has %+v waiting, want that the reply was stopped", got, c.waiting(a))
	}
	c.crash() // here a message that had waited is with the agent

	for range 2 {
		c.start()
		c.stop()
	}
	for _, chat := range []string{a, b} {
		if got := c.by("system", chat); !slices.Equal(got, stopped) || len(c.said(chat)) != 1 {
			t.Errorf("the chat says %q to %q", got, c.said(chat))
		}
	}
	if got := c.by("system", done); got != nil {
		t.Errorf("the chat that had its answer says %q", got)
	}
}

// A chat that was cleared while the agent answered in it says nothing after a crash, and
// nothing is asked again.
func TestWaiting_ClearedBeforeACrash(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.answers(1, "first")
	wantResponse(t, callRoute(t, c.h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages?thread="+a, ""), http.StatusOK, "cleared")
	c.crash()
	c.start()
	if asked, said := c.said(a), c.by("system", a); asked != nil || said != nil {
		t.Errorf("the chat has %q and says %q, want nothing", asked, said)
	}
}

// A message that cannot be answered when its turn comes says why, and holds back
// what was sent after it in the same chat but not the other chats. When it is
// taken back, the chat goes on.
func TestWaiting_RefusedWhenItsTurnComes(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(b, "/spec-new", "waits") // without a title
	c.send(b, "after it", "waits")
	c.send(a, "good", "waits")

	c.answers(1, "first").end()
	good := c.answers(2, "good")
	waiting := c.waiting(b)
	if len(waiting) != 2 || waiting[0].Refused == "" || waiting[1].Refused != "" {
		t.Fatalf("%+v wait in B, want the first with the reason", waiting)
	}
	good.end()
	c.free()
	if code := c.takeBack(b, waiting[0].ID); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	c.answers(3, "after it").end()
}

// A message can be taken back until the agent has it, and from its own chat only.
func TestWaiting_TakenBack(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(a, "second", "waits")
	c.send(a, "third", "waits")
	waiting := c.waiting(a)
	if code := c.takeBack(b, waiting[0].ID); code != http.StatusConflict {
		t.Errorf("taken back from another chat: %d", code)
	}
	if code := c.takeBack(a, waiting[0].ID); code != http.StatusOK {
		t.Errorf("take back: %d", code)
	}
	c.answers(1, "first").end()
	c.answers(2, "third").end()
	for _, m := range waiting {
		if code := c.takeBack(a, m.ID); code != http.StatusConflict {
			t.Errorf("%q is taken back after it is gone: %d", m.Text, code)
		}
	}
}

// A chat that is cleared has nothing that waits.
func TestWaiting_ClearedWithTheChat(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(b, "second", "waits")
	wantResponse(t, callRoute(t, c.h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages?thread="+b, ""), http.StatusOK, "cleared")
	if got := c.waiting(b); got != nil {
		t.Errorf("%+v still waits", got)
	}
}

// What waits in an archived chat stays there, and is answered when the chat is
// brought back.
func TestWaiting_InTheArchive(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(b, "second", "waits")
	move := func(to string) {
		t.Helper()
		wantResponse(t, callRoute(t, c.h.PatchAgentSession, http.MethodPatch, "/x", `{"state":"`+to+`"}`, "id", b), http.StatusOK, b)
	}
	move("archived")
	c.answers(1, "first").end()
	c.free()
	if got := c.texts(b); !slices.Equal(got, []string{"second"}) {
		t.Fatalf("%q wait in the archived chat", got)
	}
	move("visible")
	c.answers(2, "second").end()
}

// A message is answered in the name of who sent it, also after a restart: what the
// agent changes in a task because of it is theirs in the history of the task.
func TestWaiting_KeepsWhoSentIt(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	task, err := c.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Audit the log"})
	if err != nil {
		t.Fatal(err)
	}
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	c.send(a, "first", "accepted")
	c.answers(1, "first")
	asAlice := func(w http.ResponseWriter, r *http.Request) {
		c.h.SendAgentMessage(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: "alice"})))
	}
	wantResponse(t, callRoute(t, asAlice, http.MethodPost, "/api/agent/messages", `{"message":"shorten it","thread":"`+b+`"}`), http.StatusAccepted, `"waits"`)
	c.stop()
	c.start()

	c.answers(1, "shorten it").say(markedPrompt("Audit."))
	var by string
	testwait.For(t, func() bool {
		events, err := c.store.GetEvents(t.Context(), task.ID)
		i := slices.IndexFunc(events, func(e store.TaskEvent) bool { return e.EventType == store.EventTypePromptRound })
		if err != nil || i < 0 {
			return false
		}
		by = events[i].ActorSub
		return true
	})
	if by != "alice" {
		t.Errorf("the prompt was changed by %q", by)
	}
}

// A list that cannot be read is not taken for an empty one.
func TestWaiting_UnreadableList(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	c.stop()
	listed := c.listed()
	broken := []byte("{")
	if err := os.WriteFile(listed, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	c.start()
	rec := callRoute(t, c.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"hello"}`)
	if rec.Code == http.StatusAccepted {
		t.Error("a message was taken although the ones before it cannot be read")
	}
	if now, err := os.ReadFile(listed); err != nil || !bytes.Equal(now, broken) {
		t.Errorf("the list is %q now (%v)", now, err)
	}
}
