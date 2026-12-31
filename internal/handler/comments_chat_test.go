// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func (c *waitingChats) threads(serve http.HandlerFunc, method string, body map[string]any, thread ...string) []core.CommentThread {
	c.t.Helper()
	data, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		c.t.Fatal(err)
	}
	rec := callRoute(c.t, serve, method, "/comments", string(data), append([]string{"thread"}, append(thread, "")...)[:2]...)
	wantResponse(c.t, rec, http.StatusOK, "")
	return decodeResponse[core.CommentList](c.t, rec).Threads
}

// comment writes a comment on the title of a spec, and sends it.
func (c *waitingChats) comment(spec, text string) core.CommentThread {
	c.t.Helper()
	threads := c.threads(c.h.BeginComment, http.MethodPost, map[string]any{"path": spec, "from": 6, "to": 6, "lines": "# Cache", "text": text})
	id := threads[len(threads)-1].ID
	return c.pick(c.threads(c.h.SendComments, http.MethodPost, map[string]any{"threads": []string{id}}), id)
}

func (c *waitingChats) pick(threads []core.CommentThread, id string) core.CommentThread {
	c.t.Helper()
	i := slices.IndexFunc(threads, func(t core.CommentThread) bool { return t.ID == id })
	if i < 0 {
		c.t.Fatalf("the comment is not among %+v", threads)
	}
	return threads[i]
}

func (c *waitingChats) now(id string) core.CommentThread {
	c.t.Helper()
	return c.pick(c.threads(c.h.ListComments, http.MethodGet, nil), id)
}

const cacheSpec = "---\ntitle: Cache\nstatus: drafted\n---\n\n# Cache\n\nKeep it small.\n"

// A comment on a spec goes to the chat about it. Its agent answers at the line, and the chat has
// both.
func TestComments_OnASpec(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	spectest.Write(t, c.folder, "specs/cache.md", cacheSpec)
	first := c.comment("specs/cache.md", "Which cache?")
	if first.State != comments.Given || first.Receiver.Kind != "chat" || first.Receiver.Name != "Cache" {
		t.Fatalf("the comment is %+v with %+v", first, first.Receiver)
	}
	asked := c.answers(1, "[Focused spec: specs/cache.md]")
	for _, want := range []string{"**Comment 1** on `specs/cache.md`, line 6, `# Cache`:\n\nWhich cache?", "--- comment 1"} {
		if !strings.Contains(asked.prompt, want) {
			t.Errorf("the agent is asked %q, want %q in it", asked.prompt, want)
		}
	}
	second := c.comment("specs/cache.md", "And how big?")
	if waits := c.waiting(first.Receiver.ID); second.Receiver.ID != first.Receiver.ID || len(waits) != 1 || waits[0].Comments[0].No != 2 {
		t.Fatalf("the second comment is with %+v, and %+v wait", second.Receiver, waits)
	}
	asked.say("The one for files.\n\n--- comment 1\nThe one for files.")
	c.answers(2, "**Comment 2**").say("I have written it down.")
	c.free()
	if got := c.now(first.ID); got.State != comments.Answered || len(got.Said) != 2 || got.Said[1].Text != "The one for files." || !got.Said[1].Agent {
		t.Errorf("after the answer, the first comment is %+v", got)
	}
	if got := c.now(second.ID); got.State != comments.Answered || len(got.Said) != 2 || got.Said[1].Text != "" {
		t.Errorf("without a word on it, the second comment is %+v", got)
	}
	conversation, err := c.session.Sessions().Store(first.Receiver.ID)
	if err != nil {
		t.Fatal(err)
	}
	messages, err := conversation.Messages()
	if err != nil || len(messages) != 4 || !strings.HasPrefix(messages[0].Said(), "**Comment 1**") || messages[0].FocusedSpec != "specs/cache.md" {
		t.Errorf("the chat has %+v (%v)", messages, err)
	}
}

// A chat that is made for a comment belongs to the project of the spec.
func TestComments_OnASpecOfAProject(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	spectest.Write(t, c.folder, "specs/cache/files.md", cacheSpec)
	reports, err := c.store.Projects().Create("Reports", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.store.Projects().TakeSpecs(reports.ID, []project.Spec{{Folder: c.folder, Path: "specs/cache.md"}}); err != nil {
		t.Fatal(err)
	}
	first := c.comment("specs/cache/files.md", "Which cache?")
	c.answers(1, "specs/cache.md").end()
	c.free()
	chats := decodeResponse[threadList](t, callRoute(t, c.h.ListAgentSessions, http.MethodGet, "/x", "")).Threads
	if !slices.ContainsFunc(chats, func(chat core.ThreadSummary) bool {
		return chat.ID == first.Receiver.ID && chat.Project == reports.ID
	}) {
		t.Errorf("the chats are %+v", chats)
	}
}

// Of several chats about a spec the one used last gets the comment, and one in the archive none.
func TestComments_TheChatOfASpec(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	spectest.Write(t, c.folder, "specs/cache.md", cacheSpec)
	about := agentsession.ResumeInfo{FocusedSpec: "specs/cache.md"}
	older, newer := c.chat("Older", about), c.chat("Newer", about)
	c.chat("Another", agentsession.ResumeInfo{FocusedSpec: "specs/other.md"})
	chats := c.session.Sessions()
	threads := c.threads(c.h.BeginComment, http.MethodPost, map[string]any{"path": "specs/cache.md", "from": 6, "to": 6, "lines": "# Cache", "text": "Why?"})
	if got := *threads[0].Receiver; got.ID != newer {
		t.Errorf("the comment goes to %+v", got)
	}
	chats.Written(older)
	if got := *c.now(threads[0].ID).Receiver; got.ID != older {
		t.Errorf("after the older one was used, the comment goes to %+v", got)
	}
	for _, id := range []string{older, newer} {
		if err := chats.Archive(id); err != nil {
			t.Fatal(err)
		}
	}
	if got := *c.now(threads[0].ID).Receiver; got != (core.CommentReceiver{Kind: "chat"}) {
		t.Errorf("without a chat, the comment goes to %+v", got)
	}
}

// A comment whose answer will never come can be sent again: its message was taken back, or the
// agent was stopped or has failed.
func TestComments_WithoutAnAnswer(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	spectest.Write(t, c.folder, "specs/cache.md", cacheSpec)
	stopped := c.comment("specs/cache.md", "Which cache?")
	c.answers(1, "Which cache?")
	taken := c.comment("specs/cache.md", "How big?")
	chat := stopped.Receiver.ID
	if code := c.takeBack(chat, c.waiting(chat)[0].ID); code != http.StatusOK {
		t.Fatalf("take back: %d", code)
	}
	if got := c.now(taken.ID); got.State != comments.Open || got.Sent != 0 {
		t.Errorf("after it was taken back, the comment is %+v", got)
	}
	changed, stop := c.store.WatchComments()
	defer stop()
	wantResponse(t, callRoute(t, c.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread="+chat, ""), http.StatusOK, "interrupted")
	testwait.For(t, func() bool {
		select {
		case <-changed: // nobody has asked for the comments meanwhile
			return true
		default:
			return false
		}
	})
	if got := c.now(stopped.ID); got.State != comments.Open {
		t.Errorf("after the agent was stopped, the comment is %+v", got)
	}
}

// When the message cannot be kept, the comments are not sent and no new chat is left behind.
func TestComments_ToNoChat(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	spectest.Write(t, c.folder, "specs/cache.md", cacheSpec)
	c.send(c.chat("Another", agentsession.ResumeInfo{}), "first", "accepted")
	c.answers(1, "first")
	before := len(c.session.Sessions().List(true))
	threads := c.threads(c.h.BeginComment, http.MethodPost, map[string]any{"path": "specs/cache.md", "from": 6, "to": 6, "lines": "# Cache", "text": "Why?"})
	if err := errors.Join(os.Remove(c.listed()), os.MkdirAll(filepath.Join(c.listed(), "in the way"), 0o755)); err != nil {
		t.Fatal(err)
	}
	rec := callRoute(t, c.h.SendComments, http.MethodPost, "/comments/send", `{"threads":["`+threads[0].ID+`"]}`)
	if rec.Code < 500 {
		t.Fatalf("the answer is %d %s", rec.Code, rec.Body)
	}
	if got := c.now(threads[0].ID); got.State != comments.Open {
		t.Errorf("the comment is %+v", got)
	}
	if now := len(c.session.Sessions().List(true)); now != before {
		t.Errorf("there are %d chats, want %d", now, before)
	}
}
