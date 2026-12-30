// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// twoChats is a server on which agents are at work in the chats A and B, in a repository with the
// specs that were there before.
type twoChats struct {
	*waitingChats
	a, b     string
	inA, inB *slowAnswer
}

// askBoth sends a message to each of two chats and returns once both agents work on it.
func askBoth(t *testing.T, before map[string]string) *twoChats {
	t.Helper()
	c := newWaitingChatsOf(t, nil)
	c.folder = spectest.Repo(t)
	for file, text := range before {
		spectest.Write(t, c.folder, file, text)
	}
	if len(before) == 0 {
		withSpecs(t, c.folder)
	} else {
		spectest.Git(t, c.folder, "add", "specs")
		spectest.Git(t, c.folder, "commit", "-q", "-m", "specs")
	}
	c.start()
	two := &twoChats{waitingChats: c, a: c.chat("A", agentsession.ResumeInfo{}), b: c.chat("B", agentsession.ResumeInfo{})}
	two.ask("write in A", "write in B")
	return two
}

// ask sends a message to each chat.
func (c *twoChats) ask(inA, inB string) {
	c.t.Helper()
	c.send(c.a, inA, "accepted")
	c.inA = c.asked(inA)
	c.send(c.b, inB, "accepted")
	c.inB = c.asked(inB)
}

// writes has an agent write a file with the tool for that.
func (c *twoChats) writes(agent *slowAnswer, file, text string) {
	c.t.Helper()
	spectest.Write(c.t, c.folder, file, text)
	agent.uses("Write", map[string]any{"file_path": filepath.Join(c.folder, file), "content": text})
}

// ends has the agent of a chat finish, and returns once the chat is free.
func (c *twoChats) ends(chat string, agent *slowAnswer) {
	c.t.Helper()
	agent.say("Done.")
	c.over(chat)
}

func (c *twoChats) over(chat string) {
	c.t.Helper()
	waittest.For(c.t, testwait.Limit, func() bool { return !c.session.IsBusy(chat) })
}

// rounds returns the files of each round of a chat, the first round first.
func (c *twoChats) rounds(chat string) [][]string {
	c.t.Helper()
	var all [][]string
	for _, sha := range strings.Fields(spectest.Git(c.t, c.folder, "log", "--reverse", "--format=%H", "--grep=^Plan-Thread: "+chat)) {
		all = append(all, strings.Fields(spectest.Git(c.t, c.folder, "show", "--no-renames", "--name-only", "--format=", sha)))
	}
	return all
}

func (c *twoChats) hasRounds(chat string, want ...[]string) {
	c.t.Helper()
	if got := c.rounds(chat); !slices.EqualFunc(got, want, slices.Equal) {
		c.t.Errorf("the rounds of the chat have the files %q, want %q", got, want)
	}
}

func (c *twoChats) uncommitted(want string) {
	c.t.Helper()
	if got := spectest.Git(c.t, c.folder, "status", "--porcelain", "--no-renames", "--untracked-files=all"); got != want {
		c.t.Errorf("not committed is %q, want %q", got, want)
	}
}

func (c *twoChats) undo(chat string) {
	c.t.Helper()
	wantResponse(c.t, callRoute(c.t, c.h.UndoPlanningRound, http.MethodPost, "/api/agent/undo?thread="+chat, ""), http.StatusOK, "")
}

func (c *twoChats) there(files ...string) {
	c.t.Helper()
	var got []string
	for _, file := range strings.Fields(spectest.Git(c.t, c.folder, "ls-files", "--", "specs")) {
		if _, err := os.Stat(filepath.Join(c.folder, file)); err == nil {
			got = append(got, file)
		}
	}
	if !slices.Equal(got, files) {
		c.t.Errorf("the specs are %q, want %q", got, files)
	}
}

const loginSpec, cartSpec, listSpec = "specs/local/login.md", "specs/local/cart.md", "specs/local/list.md"

// TestRounds_EachChatHasItsOwn has the agents of two chats write at the same time. Each spec is
// in the round of the chat whose steps name it, and one that a script wrote in that of the one
// that ends last. Undoing the round of one chat leaves that of the other.
func TestRounds_EachChatHasItsOwn(t *testing.T) {
	t.Parallel()
	c := askBoth(t, nil)
	c.writes(c.inA, loginSpec, "Login.\n")
	c.writes(c.inB, cartSpec, "Cart.\n")
	spectest.Write(t, c.folder, listSpec, "By a script.\n")

	c.ends(c.a, c.inA)
	c.hasRounds(c.a, []string{loginSpec})
	c.uncommitted("?? " + cartSpec + "\n?? " + listSpec)
	c.ends(c.b, c.inB)
	c.hasRounds(c.b, []string{cartSpec, listSpec})
	c.uncommitted("")
	for chat, want := range map[string]int{c.a: 1, c.b: 2} {
		if got := c.lastRound(chat); got != want {
			t.Errorf("the answer has round %d, want %d", got, want)
		}
	}

	c.undo(c.a)
	c.there(cartSpec, listSpec)
	c.undo(c.b)
	c.there()
}

// lastRound returns the round that the last answer in a chat names.
func (c *twoChats) lastRound(chat string) int {
	c.t.Helper()
	conversation, err := c.session.Sessions().Store(chat)
	if err != nil {
		c.t.Fatal(err)
	}
	messages, err := conversation.Messages()
	if err != nil {
		c.t.Fatal(err)
	}
	round := 0
	for _, m := range messages {
		if m.Role == "assistant" {
			round = m.PlanRound
		}
	}
	return round
}

// TestRounds_TheSameFile has two agents write in one file. What is there when a chat ends is in
// its round, and what the other one adds later in that of the other.
func TestRounds_TheSameFile(t *testing.T) {
	t.Parallel()
	c := askBoth(t, nil)
	c.writes(c.inB, loginSpec, "Of B.\n")
	c.writes(c.inA, loginSpec, "Of B.\nOf A.\n")
	c.ends(c.a, c.inA)
	c.hasRounds(c.a, []string{loginSpec})
	c.writes(c.inB, loginSpec, "Of B.\nOf A.\nMore of B.\n")
	c.ends(c.b, c.inB)
	c.hasRounds(c.b, []string{loginSpec})
	c.uncommitted("")
}

// TestRounds_ACommandNamesTheFile has an agent delete a spec with a command. The other one says
// nothing of it, so it is no change of the one that ends last.
func TestRounds_ACommandNamesTheFile(t *testing.T) {
	t.Parallel()
	c := askBoth(t, map[string]string{loginSpec: "Login.\n", cartSpec: "Cart.\n"})
	if err := os.Remove(filepath.Join(c.folder, loginSpec)); err != nil {
		t.Fatal(err)
	}
	c.inA.uses("Bash", map[string]any{"command": "cd specs/local && rm login.md"})
	c.ends(c.a, c.inA)
	c.hasRounds(c.a, []string{loginSpec})
	c.ends(c.b, c.inB)
	c.hasRounds(c.b)
}

// TestRounds_AStoppedAnswer leaves what the agent wrote in the repository without a commit, and
// the round of the other chat does not have it either.
func TestRounds_AStoppedAnswer(t *testing.T) {
	t.Parallel()
	c := askBoth(t, nil)
	c.writes(c.inA, loginSpec, "Half of it.\n")
	c.writes(c.inB, cartSpec, "Cart.\n")
	wantResponse(t, callRoute(t, c.h.InterruptAgentMessage, http.MethodPost, "/api/agent/messages/interrupt?thread="+c.a, ""), http.StatusOK, "")
	c.over(c.a)
	c.ends(c.b, c.inB)
	c.hasRounds(c.a)
	c.hasRounds(c.b, []string{cartSpec})
	c.uncommitted("?? " + loginSpec)
}

// TestRounds_AVagueSpecIsDrafted makes a spec drafted when the chat ends whose agent has written
// it, while the one of the other chat is still being written.
func TestRounds_AVagueSpecIsDrafted(t *testing.T) {
	t.Parallel()
	vague := func(text string) string {
		return "---\ntitle: T\nstatus: vague\ncreated: 2026-01-01\nupdated: 2026-01-01\n---\n\n" + text
	}
	c := askBoth(t, map[string]string{loginSpec: vague(""), cartSpec: vague("")})
	c.writes(c.inA, loginSpec, vague("A person signs in with a link.\n"))
	c.writes(c.inB, cartSpec, vague("A person buys some things.\n"))
	c.ends(c.a, c.inA)
	if a, b := readStatus(t, c.folder, loginSpec), readStatus(t, c.folder, cartSpec); a != spec.StatusDrafted || b != spec.StatusVague {
		t.Errorf("the specs are %s and %s after the first chat, want drafted and vague", a, b)
	}
	c.ends(c.b, c.inB)
	if got := readStatus(t, c.folder, cartSpec); got != spec.StatusDrafted {
		t.Errorf("the spec of the second chat is %s", got)
	}
	c.hasRounds(c.a, []string{loginSpec})
	c.hasRounds(c.b, []string{cartSpec})
	c.uncommitted("")
}

// TestRounds_NewSpecsOfTwoProjects gives each project the specs that its chat has written.
func TestRounds_NewSpecsOfTwoProjects(t *testing.T) {
	t.Parallel()
	c := askBoth(t, nil)
	c.ends(c.a, c.inA)
	c.ends(c.b, c.inB)
	want := map[string]string{}
	for file, chat := range map[string]string{loginSpec: c.a, cartSpec: c.b} {
		p, err := c.store.Projects().Create("Of "+file, "")
		if err == nil {
			err = c.session.Sessions().MoveToProject(chat, p.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		want[file] = p.ID
	}
	c.ask("the login", "the cart")
	for agent, file := range map[*slowAnswer]string{c.inA: loginSpec, c.inB: cartSpec} {
		c.writes(agent, file, "---\ntitle: T\nstatus: drafted\ncreated: 2026-01-01\nupdated: 2026-01-01\n---\n\nText.\n")
	}
	c.ends(c.a, c.inA)
	if got := c.h.projectOfSpec(c.folder, cartSpec); got != project.First {
		t.Errorf("the spec that is being written is in the project %q", got)
	}
	c.ends(c.b, c.inB)
	for file, id := range want {
		if got := c.h.projectOfSpec(c.folder, file); got != id {
			t.Errorf("%s is in the project %q, want %q", file, got, id)
		}
	}
}

// TestRounds_RowsOfNewSpecs has two chats begin a spec each in a project with a roadmap. The
// round of each has the row of its own spec, so undoing the last one leaves the other's.
func TestRounds_RowsOfNewSpecs(t *testing.T) {
	t.Parallel()
	const roadmap, login, cart = "specs/README.md", "specs/default/login.md", "specs/default/cart.md"
	c := askBoth(t, map[string]string{roadmap: "# Specs\n"})
	c.ends(c.a, c.inA)
	c.ends(c.b, c.inB)
	c.send(c.a, "/create Login", "accepted")
	c.inA = c.asked("login.md")
	c.send(c.b, "/create Cart", "accepted")
	c.inB = c.asked("cart.md")

	rows := func(want ...string) {
		t.Helper()
		committed := spectest.Git(t, c.folder, "show", "HEAD:"+roadmap)
		for name, there := range map[string]bool{"login.md": slices.Contains(want, "login"), "cart.md": slices.Contains(want, "cart")} {
			if strings.Contains(committed, "["+name+"]") != there {
				t.Errorf("the roadmap is committed as\n%s\nwant the rows of %q", committed, want)
			}
		}
	}
	c.ends(c.a, c.inA)
	c.hasRounds(c.a, []string{roadmap, login})
	rows("login")
	c.ends(c.b, c.inB)
	c.hasRounds(c.b, []string{roadmap, cart})
	rows("login", "cart")
	c.uncommitted("")
	c.undo(c.b)
	rows("login")
	c.there(roadmap, login)
}

// TestRounds_OneAfterAnother has the round of one chat committed while the message for that of
// the other is still being written. Each has a number of its own.
func TestRounds_OneAfterAnother(t *testing.T) {
	t.Parallel()
	c := askBoth(t, nil)
	begun, goOn := make(chan struct{}), make(chan struct{})
	c.h.runner.(*runnertest.MockRunner).GenerateCommitMessageFn = func(_ context.Context, data prompts.CommitData) (string, error) {
		if strings.Contains(data.Prompt, "write in A") {
			close(begun)
			<-goOn
		}
		return "", nil
	}
	c.writes(c.inA, loginSpec, "Login.\n")
	c.writes(c.inB, cartSpec, "Cart.\n")
	c.inA.say("Done.")
	<-begun
	c.ends(c.b, c.inB)
	c.hasRounds(c.b, []string{cartSpec})
	close(goOn)
	c.over(c.a)
	c.hasRounds(c.a, []string{loginSpec})
	if a, b := c.lastRound(c.a), c.lastRound(c.b); a != 2 || b != 1 {
		t.Errorf("the rounds have the numbers %d and %d, want 2 and 1", a, b)
	}
}

// TestRounds_UseOfAnswersThatEndTogether counts every answer once for the account of the
// workspace.
func TestRounds_UseOfAnswersThatEndTogether(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	const chats = 12
	var agents []*slowAnswer
	for i := range chats {
		c.send(c.chat("Chat", agentsession.ResumeInfo{}), fmt.Sprintf("question %d.", i), "accepted")
		agents = append(agents, c.asked(fmt.Sprintf("question %d.", i)))
	}
	for _, agent := range agents {
		go agent.say("Done.")
	}
	c.free()
	used, err := store.ReadAgentSessionUsage(c.configDir, c.h.key, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	turns := map[int]bool{}
	for _, record := range used {
		turns[record.Turn] = true
	}
	if len(used) != chats || len(turns) != chats || !turns[1] || !turns[chats] {
		t.Errorf("%d answers have %d records with %d numbers", chats, len(used), len(turns))
	}
}
