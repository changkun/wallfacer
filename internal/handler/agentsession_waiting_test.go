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

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/executor"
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
	out    *io.PipeReader
	stdout *io.PipeWriter
}

func (a *slowAgent) Launch(_ context.Context, s executor.Spec) (executor.Handle, error) {
	answer := &slowAnswer{prompt: s.Prompt}
	answer.out, answer.stdout = io.Pipe()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, answer)
	return answer, nil
}

// uses has the agent use a tool. The server knows of it when this returns.
func (s *slowAnswer) uses(tool string, input map[string]any) {
	// It fails when the agent was stopped, and nobody reads it then. The second line is read once
	// the first has been passed on.
	_, _ = io.WriteString(s.stdout, agentUses(tool, input))
	_, _ = io.WriteString(s.stdout, "\n")
}

func (s *slowAnswer) end() { _ = s.stdout.Close() } // which never fails

// say ends the answer with a text.
func (s *slowAnswer) say(text string) {
	_, _ = io.WriteString(s.stdout, agentReply("s1", text)) // as in uses
	s.end()
}

func (s *slowAnswer) Stdout() io.ReadCloser { return s.out }
func (s *slowAnswer) Kill() error           { return s.stdout.Close() }

// waitingChats is a server with a slow agent, whose chats outlive a restart.
type waitingChats struct {
	t         *testing.T
	configDir string
	folder    string // of the workspace
	store     *store.Store
	h         *Board
	session   *agentsession.Runtime
	agent     *slowAgent
	joins     func(*Handler) // connects it to a team, before the board opens
}

func newWaitingChats(t *testing.T) *waitingChats {
	t.Helper()
	c := newWaitingChatsOf(t, nil)
	c.start()
	return c
}

// newWaitingChatsOf does not start it yet, so that the folder can be another one.
func newWaitingChatsOf(t *testing.T, joins func(*Handler)) *waitingChats {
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
	h := NewHandler(workspacetest.One(c.t, c.configDir, c.store, c.folder), &runnertest.MockRunner{Backend: c.agent}, c.configDir, nil)
	if c.joins != nil {
		c.joins(h)
	}
	c.h = openTestBoard(c.t, h, workspacetest.ID)
	c.session = c.h.agentSession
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
	return filepath.Join(c.configDir, "agent-sessions", c.h.key, "waiting.json")
}

// free waits until the agent has nothing left to answer.
func (c *waitingChats) free() {
	c.t.Helper()
	waittest.For(c.t, testwait.Limit, func() bool { return isFree(c.session) })
}

// busy returns the chats in which the agent answers, as the list of chats has them.
func (c *waitingChats) busy() []string {
	c.t.Helper()
	return decodeResponse[threadList](c.t, callRoute(c.t, c.h.ListAgentSessions, http.MethodGet, "/api/agent/sessions", "")).BusyThreadIDs
}

func (c *waitingChats) chat(name string, about agentsession.ResumeInfo) string {
	c.t.Helper()
	meta, err := c.session.Sessions().Create(name, "", about)
	if err != nil {
		c.t.Fatal(err)
	}
	return meta.ID
}

func (c *waitingChats) send(chat, text, want string) {
	c.t.Helper()
	rec := callRoute(c.t, c.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", `{"message":"`+text+`","thread":"`+chat+`"}`)
	wantResponse(c.t, rec, http.StatusAccepted, `"`+want+`"`)
}

// asked waits until the agent is asked for something, whatever else it is asked meanwhile, and
// returns the answer for the test to end.
func (c *waitingChats) asked(text string) *slowAnswer {
	c.t.Helper()
	var got *slowAnswer
	waittest.For(c.t, testwait.Limit, func() bool {
		c.agent.mu.Lock()
		defer c.agent.mu.Unlock()
		i := slices.IndexFunc(c.agent.asked, func(a *slowAnswer) bool { return strings.Contains(a.prompt, text) })
		if i >= 0 {
			got = c.agent.asked[i]
		}
		return i >= 0
	})
	return got
}

// answers waits until the agent is asked for the nth time, checks what it is
// asked, and returns the answer for the test to end.
func (c *waitingChats) answers(n int, text string) *slowAnswer {
	c.t.Helper()
	var got *slowAnswer
	waittest.For(c.t, testwait.Limit, func() bool {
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
func (c *waitingChats) waiting(chat string) []waitingMessage {
	c.t.Helper()
	list := decodeResponse[threadList](c.t, callRoute(c.t, c.h.ListAgentSessions, http.MethodGet, "/api/agent/sessions?includeArchived=true", ""))
	i := slices.IndexFunc(list.Threads, func(s threadSummary) bool { return s.ID == chat })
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

// TestWaiting_OnlyForItsOwnChat has the agent answer in two chats at the same time. In each, what
// is sent meanwhile is answered after that, in the order in which it was sent.
func TestWaiting_OnlyForItsOwnChat(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.answers(1, "first")
	c.send(b, "other", "accepted")
	other := c.answers(2, "other")
	c.send(a, "second", "waits")
	c.send(a, "third", "waits")
	if got := c.busy(); !slices.Equal(got, []string{a, b}) {
		t.Errorf("the agent answers in %q, want A and B", got)
	}
	if got := c.texts(a); !slices.Equal(got, []string{"second", "third"}) {
		t.Errorf("%q wait in A", got)
	}
	if got := c.said(a); !slices.Equal(got, []string{"first"}) {
		t.Errorf("A has %q before the agent was asked for more", got)
	}

	c.answers(1, "first").say("One.")
	second := c.answers(3, "second")
	if got := c.texts(a); !slices.Equal(got, []string{"third"}) {
		t.Errorf("%q wait in A although the agent has the second", got)
	}
	second.say("Two.")
	c.answers(4, "third").say("Three.")
	waittest.For(t, testwait.Limit, func() bool { return slices.Equal(c.busy(), []string{b}) })
	other.say("Another.")
	c.free()
	for chat, want := range map[string][2][]string{
		a: {{"first", "second", "third"}, {"One.", "Two.", "Three."}},
		b: {{"other"}, {"Another."}},
	} {
		if asked, said := c.said(chat), c.by("assistant", chat); !slices.Equal(asked, want[0]) || !slices.Equal(said, want[1]) {
			t.Errorf("the chat has %q and %q, want %q", asked, said, want)
		}
	}
}

// TestWaiting_StoppedAnswer has a person who stops an answer get the next one of that chat. The
// answer in another chat goes on.
func TestWaiting_StoppedAnswer(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(b, "other", "accepted")
	other := c.answers(1, "other")
	c.send(a, "first", "accepted")
	c.answers(2, "first")
	c.send(a, "second", "waits")
	rec := callRoute(t, c.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread="+a, "")
	wantResponse(t, rec, http.StatusOK, "interrupted")
	c.answers(3, "second").say("Two.")
	waittest.For(t, testwait.Limit, func() bool { return slices.Equal(c.busy(), []string{b}) })
	other.say("Another.")
	c.free()
	if got := c.by("assistant", b); !slices.Equal(got, []string{"Another."}) || c.by("system", b) != nil {
		t.Errorf("the other chat has the answers %q and says %q", got, c.by("system", b))
	}
	if got := c.by("system", a); len(got) != 1 {
		t.Errorf("the chat says %q, want that the first reply was stopped", got)
	}
}

// The messages that wait are there after a restart and are answered then, in all chats at once
// and each one once: also the one that the agent got just before the server ended, which it may
// still have listed.
func TestWaiting_OverARestart(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a, b := c.chat("A", agentsession.ResumeInfo{}), c.chat("B", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	first := c.answers(1, "first")
	c.send(b, "other", "accepted")
	c.answers(2, "other")
	c.send(b, "last", "waits")
	c.send(a, "second", "waits")
	c.send(a, "third", "waits")
	listed := c.listed()
	before, err := os.ReadFile(listed)
	if err != nil {
		t.Fatal(err)
	}
	first.end()
	c.answers(3, "second")
	c.stop()
	if err := os.WriteFile(listed, before, 0o600); err != nil {
		t.Fatal(err)
	}

	c.start()
	third, last := c.asked("third"), c.asked("last")
	third.end()
	last.end()
	c.free()
	for chat, want := range map[string][]string{a: {"first", "second", "third"}, b: {"other", "last"}} {
		if got := c.said(chat); !slices.Equal(got, want) {
			t.Errorf("the chat has %q, want each message of %q once", got, want)
		}
	}
}

// Every chat whose question was with the agent when the server died says that no reply comes,
// as after a stop by a person: once, however often the server starts. The message that waited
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
	c.send(b, "what is new?", "accepted")
	c.answers(3, "what is new?")
	c.send(b, "and the tests?", "waits")
	c.crash()

	c.start()
	c.answers(1, "and the tests?")
	for _, chat := range []string{a, b} {
		if got := c.by("system", chat); !slices.Equal(got, stopped) || c.waiting(chat) != nil {
			t.Errorf("the chat says %q and has %+v waiting, want that the reply was stopped", got, c.waiting(chat))
		}
	}
	c.crash() // here a message that had waited is with the agent

	for range 2 {
		c.start()
		c.stop()
	}
	for chat, asked := range map[string]int{a: 1, b: 2} {
		if got := c.by("system", chat); len(got) != asked || len(c.said(chat)) != asked {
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

// A message that cannot be answered when its turn comes says why, and holds back what was sent
// after it in the same chat. When it is taken back, the chat goes on.
func TestWaiting_RefusedWhenItsTurnComes(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(a, "/spec-new", "waits") // without a title
	c.send(a, "after it", "waits")

	c.answers(1, "first").end()
	c.free()
	var waiting []waitingMessage
	waittest.For(t, testwait.Limit, func() bool {
		waiting = c.waiting(a)
		return waiting[0].Refused != ""
	})
	if len(waiting) != 2 || waiting[1].Refused != "" {
		t.Fatalf("%+v wait, want the first with the reason", waiting)
	}
	if code := c.takeBack(a, waiting[0].ID); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	c.answers(2, "after it").end()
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
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.send(a, "second", "waits")
	wantResponse(t, callRoute(t, c.h.ClearAgentMessages, http.MethodDelete, "/api/agent/messages?thread="+a, ""), http.StatusOK, "cleared")
	if got := c.waiting(a); got != nil {
		t.Errorf("%+v still waits", got)
	}
}

// TestWaiting_InTheArchive has what waits in an archived chat stay there. It is answered when the
// person brings the chat back.
func TestWaiting_InTheArchive(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	a := c.chat("A", agentsession.ResumeInfo{})
	move := func(to string) {
		t.Helper()
		wantResponse(t, callRoute(t, c.h.PatchAgentSession, http.MethodPatch, "/x", `{"state":"`+to+`"}`, "id", a), http.StatusOK, a)
	}
	c.send(a, "first", "accepted")
	c.send(a, "/spec-new", "waits") // without a title, so it holds back the next one
	c.send(a, "second", "waits")
	c.answers(1, "first").end()
	waittest.For(t, testwait.Limit, func() bool { return c.waiting(a)[0].Refused != "" && isFree(c.session) })
	move("archived")
	if code := c.takeBack(a, c.waiting(a)[0].ID); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	if got := c.texts(a); !slices.Equal(got, []string{"second"}) {
		t.Fatalf("%q wait in the archived chat", got)
	}
	move("visible")
	c.answers(2, "second").end()
}

// TestWaiting_InTheArchiveWithItsTask has a chat put away with its task while the agent answers
// there. What waits is answered when both are back.
func TestWaiting_InTheArchiveWithItsTask(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	task, err := c.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Audit the log"})
	if err != nil {
		t.Fatal(err)
	}
	move := func(to store.TaskStatus) {
		t.Helper()
		change := func(w http.ResponseWriter, r *http.Request) { c.h.UpdateTask(w, r, task.ID) }
		wantResponse(t, callRoute(t, change, http.MethodPatch, "/x", `{"status":"`+string(to)+`"}`), http.StatusOK, "")
	}
	a := c.chat("A", agentsession.ResumeInfo{FocusedTask: task.ID.String()})
	c.send(a, "first", "accepted")
	first := c.answers(1, "first")
	c.send(a, "second", "waits")
	move(store.TaskStatusCancelled)
	first.end()
	c.free()
	if got := c.texts(a); !slices.Equal(got, []string{"second"}) {
		t.Fatalf("%q wait in the archived chat", got)
	}
	move(store.TaskStatusBacklog)
	c.answers(2, "second").end()
}

// A message is answered with the rights that who sent it has when its turn
// comes, also after a restart: here the chat has become one about the task of
// another person.
func TestWaiting_KeepsWhoSentIt(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	task, err := c.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "Audit the log", CreatedBy: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	a := c.chat("A", agentsession.ResumeInfo{})
	c.send(a, "first", "accepted")
	c.answers(1, "first")
	hers := `{"message":"shorten it","thread":"` + a + `","focused_task":"` + task.ID.String() + `"}`
	wantResponse(t, askAs("alice", c.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", hers), http.StatusAccepted, `"waits"`)
	his := `{"message":"what is it about?","thread":"` + a + `"}`
	wantResponse(t, askAs("bob", c.h.SendAgentMessage, http.MethodPost, "/api/agent/messages", his), http.StatusAccepted, `"waits"`)
	c.stop()
	c.start()

	c.answers(1, "shorten it").end()
	waittest.For(t, testwait.Limit, func() bool {
		waiting := c.waiting(a)
		return len(waiting) == 1 && waiting[0].Refused != ""
	})
	if got := c.said(a); !slices.Equal(got, []string{"first", "shorten it"}) {
		t.Errorf("the chat has %q", got)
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
