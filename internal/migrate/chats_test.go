// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/store"
)

// chats returns those of a workspace, as the server reads them.
func (h home) chats(workspace string) (*agentsession.Manager, []agentsession.SessionMeta) {
	h.Helper()
	all, err := agentsession.NewThreadManager(h.path("agent-sessions/" + workspace))
	h.must(err)
	return all, all.List(true)
}

func (h home) messages(chats *agentsession.Manager, id string) ([]agentsession.Message, agentsession.ResumeInfo) {
	h.Helper()
	chat, err := chats.Store(id)
	h.must(err)
	messages, err := chat.Messages()
	h.must(err)
	session, err := chat.LoadSession()
	h.must(err)
	return messages, session
}

const (
	hello      = `{"role":"user","content":"Hello"}` + "\n"
	oldSession = `{"session_id":"s1","focused_spec":"specs/a.md"}`
	listOfOne  = `{"version":1,"threads":[{"id":"c1","name":"Plans"}]}`
)

// The first versions had one chat for each workspace, and its files where the list is now.
func TestTheOnlyChatIsInAList(t *testing.T) {
	h := homeWith(t, map[string]string{"planning/k/messages.jsonl": hello, "planning/k/session.json": oldSession, "planning/none/usage.jsonl": ""}).migrated()
	chats, list := h.chats("k")
	if len(list) != 1 || list[0].Name != "Chat 1" || list[0].Created.IsZero() {
		t.Fatalf("chats = %+v", list)
	}
	messages, session := h.messages(chats, list[0].ID)
	if len(messages) != 1 || messages[0].Content != "Hello" || session.SessionID != "s1" || session.Harness != harness.Claude || session.FocusedSpec != "specs/a.md" {
		t.Errorf("chat = %+v, %+v", messages, session)
	}
	if h.has("planning") || h.has("agent-sessions/k/messages.jsonl") || h.has("agent-sessions/k/session.json") || h.has("agent-sessions/none/threads.json") {
		t.Errorf("files = %v", h.all(false))
	}
}

// Without a list a copy counts for nothing, and with one the files beside it do not.
func TestAnOnlyChatThatWasHalfConverted(t *testing.T) {
	h := homeWith(t, map[string]string{"agent-sessions/k/messages.jsonl": hello, "agent-sessions/k/threads/half/messages.jsonl": "cut"}).migrated()
	chats, list := h.chats("k")
	if len(list) != 1 || list[0].ID == "half" {
		t.Fatalf("chats = %+v", list)
	}
	if messages, _ := h.messages(chats, list[0].ID); len(messages) != 1 {
		t.Errorf("messages = %+v", messages)
	}

	h = homeWith(t, map[string]string{"agent-sessions/k/messages.jsonl": hello, "agent-sessions/k/threads.json": listOfOne}).migrated()
	if _, list := h.chats("k"); len(list) != 1 || list[0].ID != "c1" || h.has("agent-sessions/k/messages.jsonl") {
		t.Errorf("chats = %+v", list)
	}
}

func TestChatsOfBothFoldersAreNotMixed(t *testing.T) {
	h := homeWith(t, map[string]string{"planning/k/messages.jsonl": hello, "agent-sessions/k/threads.json": listOfOne}).migrated()
	if h.has("planning") || !h.has(h.before()+"/planning/k/messages.jsonl") {
		t.Error("the old folder was not kept aside")
	}
	if _, list := h.chats("k"); len(list) != 1 || list[0].ID != "c1" {
		t.Errorf("chats = %+v, want those that were read before", list)
	}
}

// An answer had what its program printed. It has what the agent did now.
func TestAnswersHaveEvents(t *testing.T) {
	const printed = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"a.go"}}]}}
{"type":"result","result":"done","total_cost_usd":0.5}

{"type":"result","subtype":"error","is_error":true,"code":"agent_launch_failed","message":"No start.","detail":"not in PATH","result":"No start."}
`
	chat := "agent-sessions/k/threads/c1/"
	h := homeWith(t, map[string]string{
		"agent-sessions/k/threads.json": listOfOne,
		chat + "messages.jsonl": hello + inJSON(t, map[string]string{"role": "assistant", "content": "done", "raw_output": printed}) + "\n" +
			`{"role":"assistant","content":"both","events":"kept","raw_output":"x"}` + "\n" + `{"raw_output":` + "\n",
		chat + "session.json": `{"session_id":"t1","harness":"codex"}`,
	}).migrated()
	chats, _ := h.chats("k")
	messages, session := h.messages(chats, "c1")
	const want = `{"kind":"system_init"}
{"kind":"tool_start","tool":{"name":"Read","input":{"file_path":"a.go"}}}
{"kind":"result","text":"done","usage":{"cost_usd":0.5}}
{"kind":"error","text":"No start.","code":"agent_launch_failed","detail":"not in PATH"}
`
	if len(messages) != 3 || messages[1].Events != want || messages[2].Events != "kept" {
		t.Errorf("messages = %+v, want the events\n%s", messages, want)
	}
	if session.Harness != harness.Codex {
		t.Errorf("the session is of %q now", session.Harness)
	}
	if file := h.read(chat + "messages.jsonl"); strings.Count(file, "raw_output") != 1 || !strings.HasSuffix(file, `{"raw_output":`+"\n") {
		t.Errorf("file = %s, want only the line that cannot be read to stay", file)
	}
}

func TestCostsOfChatsNameWhatTheyWereFor(t *testing.T) {
	h := homeWith(t, map[string]string{"agent-sessions/k/usage.jsonl": `{"cost_usd":1}` + "\n" + `{"cost_usd":2,"sub_agent":"note"}` + "\n"}).migrated()
	used, err := store.ReadAgentSessionUsage(h.Config, "k", time.Time{})
	if err != nil || len(used) != 2 || used[0].SubAgent != store.SandboxActivityAgentSession || used[1].SubAgent != store.SandboxActivityNote {
		t.Errorf("used = %+v, %v", used, err)
	}
}

// The server would not find a chat that is not converted, so it does not start without it.
func TestAChatThatCannotBeConvertedEndsTheStart(t *testing.T) {
	for _, name := range []string{"messages.jsonl", "threads/c1/messages.jsonl", "threads/c1/session.json", "usage.jsonl"} {
		h := homeWith(t, map[string]string{"agent-sessions/k/note": ""})
		h.must(os.MkdirAll(h.path("agent-sessions/k/"+name), 0o755))
		if err := migrate.Run(h.Place); err == nil || h.has("format.json") {
			t.Errorf("with a folder in place of %s: %v", name, err)
		}
	}
}
