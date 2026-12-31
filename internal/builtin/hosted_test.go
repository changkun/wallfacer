// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	topos "latere.ai/x/topos/harness"
	"latere.ai/x/topos/session"

	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/harness"
)

// hostedPlace is a computer that is connected to latere.ai, with a task in one of its folders.
type hostedPlace struct {
	*place
	platform   *platform
	service    *lateretest.Service
	connection *atlateretest.Connection
	file       string // of the sign-in
}

func hostedAt(t *testing.T, turns ...[]step) *hostedPlace {
	t.Helper()
	p, service, home := servePlatform(t, turns...), lateretest.NewService(t), t.TempDir()
	service.ActFor("api.latere.ai")
	worktrees := must(filepath.EvalSymlinks(t.TempDir()))
	room := filepath.Join(worktrees, "task-1")
	for _, folder := range []string{filepath.Join(room, "repo"), filepath.Join(room, ".task")} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a := &hostedPlace{platform: p, service: service, connection: atlateretest.Connect(t, worktrees), file: filepath.Join(home, "auth-token.json")}
	service.SaveSignIn(a.file, "latere-cli")
	a.place = &place{t: t, request: harness.Request{
		Prompt: "Do the work.", Cwd: filepath.Join(room, "repo"), Room: room, Sessions: t.TempDir(), Model: "latere/thorough", Permission: harness.PermissionFull,
	}, environ: []string{
		"HOME=" + home, "USERPROFILE=" + home, "TZ=Europe/Berlin", "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_STATE_HOME=" + a.connection.State,
		"LATERE_AUTH_TOKEN_FILE=" + a.file, "AUTH_URL=" + service.URL, "LATERE_AGENTS_URL=" + p.URL,
		"WALLFACER_TASK_DIR=" + filepath.Join(room, ".task"), "WALLFACER_SERVER=/etc",
	}}
	return a
}

// talk returns the only conversation at the platform.
func (a *hostedPlace) talk() (id string, t *talk) {
	a.t.Helper()
	a.platform.with(func() {
		if len(a.platform.talks) != 1 {
			a.t.Fatalf("there are %d conversations, want 1", len(a.platform.talks))
		}
		for only, its := range a.platform.talks {
			id, t = only, its
		}
	})
	return id, t
}

// told returns what the agent was told, one text for each message.
func (t *talk) told() []string {
	var all []string
	for _, e := range t.log {
		var said session.UserMessage
		if e.Type == session.TypeUserMessage && e.Decode(&said) == nil {
			all = append(all, textOf(said.Content))
		}
	}
	return all
}

// The agent at latere.ai works in the folder of the task. What it asks for is allowed when it is a
// tool on this computer, and a second prompt goes on in the same conversation.
func TestHosted(t *testing.T) {
	t.Parallel()
	a := hostedAt(t, []step{
		costs(100, 10, 2500), says("I look first."), uses("t1", "read", "allow"), helperSays("A helper."),
		uses("t2", "edit", "ask"), uses("t3", "gmail_send", "ask"), asksFor("a1"), pauses,
		uses("t4", "bash", "ask"), pauses,
		costs(200, 20, 2500), says("All is done."),
	})
	out, told, code := a.run()
	if code != 0 || out.Failed || out.Answer != "All is done." || out.StopReason != "end_turn" || out.Model != "latere/thorough" {
		t.Fatalf("ended with %d: %+v", code, out)
	}
	if want := []string{
		"system_init", "assistant I look first.", `tool_start Read{"path":"a.txt"}`, `tool_start Edit{"path":"a.txt"}`, `tool_start gmail_send{"path":"a.txt"}`,
		`tool_start Bash{"path":"a.txt"}`, "assistant All is done.", "result All is done.",
	}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	if want := (harness.Usage{InputTokens: 300, OutputTokens: 30, CostUSD: 0.005}); out.Usage != want || out.SoFar != want {
		t.Errorf("used %+v, and on the way %+v, want %+v", out.Usage, out.SoFar, want)
	}
	id, talk := a.talk()
	if id != out.SessionID || talk.attended || talk.model != "tier/thorough" || talk.policy != "confirm" || a.platform.zone != "Europe/Berlin" {
		t.Errorf("the conversation %s of %s is %+v, and the agent was made for the zone %q", id, out.SessionID, talk, a.platform.zone)
	}
	if talk.machine.Kind != "device" || talk.machine.Environment != atlateretest.Device || talk.machine.Workdir != a.request.Room {
		t.Errorf("it works on %+v", talk.machine)
	}
	if want := []string{"t2 allow", "t3 deny", "a1 deny", "t4 allow"}; !slices.Equal(talk.decisions, want) {
		t.Errorf("decided %q, want %q", talk.decisions, want)
	}
	first := talk.told()[0]
	for _, part := range []string{"The folder of this work is " + a.request.Cwd, "AGENTS.md", "Do not commit", "$WALLFACER_TASK_DIR is " + filepath.Join(a.request.Room, ".task")} {
		if !strings.Contains(first, part) {
			t.Errorf("the agent is not told %q: %s", part, first)
		}
	}
	if !strings.HasSuffix(first, "\n\nDo the work.") || strings.Contains(first, "WALLFACER_SERVER") || strings.Contains(first, "XDG") {
		t.Errorf("the agent is told: %s", first)
	}

	a.request.SessionID, a.request.Prompt, a.request.Model = out.SessionID, "And now?", "latere/quick"
	again, _, code := a.run()
	if code != 0 || again.Answer != "Done." || again.SessionID != out.SessionID || again.Usage != (harness.Usage{}) {
		t.Errorf("the next prompt gives %+v", again)
	}
	if _, talk := a.talk(); talk.told()[1] != "And now?" || talk.model != "tier/quick" {
		t.Errorf("it is told %q at %s", talk.told(), talk.model)
	}
}

// An agent that is only to read is allowed nothing, and is told so.
func TestHosted_ReadsOnly(t *testing.T) {
	t.Parallel()
	a := hostedAt(t, []step{uses("t1", "edit", "ask"), uses("t2", "bash", "ask"), pauses, says("PASS")})
	a.connection.Share(atlateretest.Folder{Path: a.request.Room})
	a.request.Permission = harness.PermissionReadOnly
	if out, _, _ := a.run(); out.Failed || out.Answer != "PASS" {
		t.Errorf("ended with %+v", out)
	}
	if _, talk := a.talk(); !slices.Equal(talk.decisions, []string{"t1 deny", "t2 deny"}) || !strings.Contains(talk.told()[0], "Only read.") {
		t.Errorf("decided %q, told %q", talk.decisions, talk.told())
	}
}

// A chat works in a folder of the person, in which git can write.
func TestHosted_InAFolderOfThePerson(t *testing.T) {
	t.Parallel()
	a := hostedAt(t)
	a.request.Room = ""
	if out, _, _ := a.run(); out.Failed {
		t.Fatalf("ended with %+v", out)
	}
	if _, talk := a.talk(); talk.machine.Workdir != a.request.Cwd || strings.Contains(talk.told()[0], "Do not commit") || strings.Contains(talk.told()[0], "WALLFACER_TASK_DIR") {
		t.Errorf("in %s it is told %s", talk.machine.Workdir, talk.told()[0])
	}
}

// A connection that breaks costs nothing: each entry is told once.
func TestHosted_BrokenStream(t *testing.T) {
	t.Parallel()
	a := hostedAt(t, []step{costs(1, 1, 1), says("One."), uses("t1", "edit", "ask"), pauses, costs(1, 1, 1), says("Two.")})
	a.platform.with(func() { a.platform.drops = 9 })
	out, told, _ := a.run()
	if out.Failed || out.Answer != "Two." || out.Usage.InputTokens != 2 {
		t.Errorf("ended with %+v", out)
	}
	if got := strings.Count(strings.Join(told, "\n"), "assistant"); got != 2 {
		t.Errorf("told %q", told)
	}
}

// Wallfacer ends an agent with a signal, and the one at latere.ai stops as well. When it was
// killed, the next prompt stops what it was doing.
func TestHosted_Stops(t *testing.T) {
	t.Parallel()
	a := hostedAt(t, []step{says("I begin."), works}, []step{says("I begin again."), works}, []step{says("Told to go on.")})
	h, _ := harness.Lookup(harness.BuiltIn())
	begin := func(ctx context.Context) (over <-chan int) {
		command, err := h.Launch(a.request)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan int, 1)
		go func() { done <- Main(ctx, command.Input, io.Discard, io.Discard, a.environ) }()
		return done
	}
	of := func(is func(*talk) bool) {
		a.platform.until(func() bool {
			for _, t := range a.platform.talks {
				return is(t)
			}
			return false
		})
	}
	begun := func(n int) func(*talk) bool {
		return func(t *talk) bool { return len(t.told()) == n && t.log[len(t.log)-1].Type == session.TypeAgentMessage }
	}

	ctx, stop := context.WithCancel(t.Context())
	over := begin(ctx)
	of(begun(1))
	stop()
	if code := <-over; code == 0 {
		t.Error("work that was stopped is a result")
	}
	id, talk := a.talk()
	if talk.status != session.StatusIdle {
		t.Errorf("the agent is %s after it was stopped", talk.status)
	}

	// The second time nobody can tell it to stop.
	a.request.SessionID, a.request.Prompt = id, ""
	ctx, stop = context.WithCancel(t.Context())
	defer stop()
	over = begin(ctx)
	of(begun(2))
	a.platform.with(func() { a.platform.refuses["POST events"] = refusal{http.StatusForbidden, "forbidden", "No."} })
	stop()
	<-over
	a.platform.with(func() { clear(a.platform.refuses) })
	if talk.status != session.StatusRunning {
		t.Fatalf("the agent is %s, want one that still works", talk.status)
	}
	if out, _, _ := a.run(); out.Failed || out.Answer != "Told to go on." {
		t.Errorf("ended with %+v", out)
	}
	if told := talk.told(); told[2] != "Continue." {
		t.Errorf("it is told %q", told[2])
	}
}

// Work that has not come to its end is no result, and the person reads what they can do.
func TestHosted_NotDone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		does   []step
		change func(*hostedPlace)
		reason harness.Reason
		says   string
	}{
		"the credit": {does: []step{rests(session.StopBudget)}, reason: harness.ReasonLimit, says: "The credit at latere.ai is used up. Add credit there."},
		"the credit for a request": {
			does: []step{fails("budget_exhausted", "The budget is spent.")}, reason: harness.ReasonLimit, says: "The credit at latere.ai is used up. Add credit there.",
		},
		"a busy model": {does: []step{fails(topos.CodeModelBusy, "Busy.")}, reason: harness.ReasonLimit, says: "The agent of latere.ai is overloaded or does not answer."},
		"an error": {
			does: []step{fails("internal", "Something broke.")}, says: "The agent stopped before it was done. The provider says: “Something broke.”",
		},
		"a computer that is gone": {
			does: []step{waitsForComputer(session.MachineOffline)}, says: "This computer has lost its connection to latere.ai. Connect it, then try again.",
		},
		"a computer that asks": {
			does: []step{waitsForComputer(session.MachineApproval)},
			says: "This computer has not allowed the agent of latere.ai. Allow it where latere devices connect runs, then try again.",
		},
		"a computer that refuses": {
			does: []step{fails("machine_refused", "Refused.")},
			says: "This computer has not allowed the agent of latere.ai. Allow it where latere devices connect runs, then try again.",
		},
		"stopped by the person": {does: []step{rests(session.StopInterrupted)}, says: "The agent was stopped at latere.ai."},
		"too much refused":      {does: []step{rests(session.StopDenials)}, says: "The agent stopped, because it was not allowed to do what it tried."},
		"too old":               {does: []step{ends(session.StopExpired)}, says: "The agent stopped before it was done."},
		"nobody is signed in": {change: func(a *hostedPlace) {
			if err := os.Remove(a.file); err != nil {
				a.t.Fatal(err)
			}
		}, reason: harness.ReasonNoKey, says: "Nobody is signed in at Latere. Sign in in Settings › Models."},
		"a sign-in for an organization": {change: func(a *hostedPlace) {
			a.service.SignInFor("org-1")
			a.service.SaveSignIn(a.file, "latere-cli")
		}, says: "The agent of latere.ai works for a personal account only. Sign out of the organization, then sign in again."},
		"a sign-in without agents":    {change: func(a *hostedPlace) { a.service.ActFor() }, says: "This sign-in does not include the agent of latere.ai. Sign out, then sign in again."},
		"a computer that is offline":  {change: func(a *hostedPlace) { a.connection.Is("offline") }, says: "This computer cannot reach latere.ai at the moment."},
		"a folder that is not shared": {change: func(a *hostedPlace) { a.connection.Share() }, says: "is not shared with latere.ai."},
		"a folder to read":            {change: func(a *hostedPlace) { a.connection.Share(atlateretest.Folder{Path: a.request.Room}) }, says: "can only read"},
		"a folder that is gone":       {change: func(a *hostedPlace) { a.request.Room += "-gone" }, says: "Open the folder of the work"},
		"another agent of the name": {
			change: func(a *hostedPlace) { a.refuses("PUT "+hostedAgent, http.StatusConflict, "agent_name_taken") },
			says:   "This account has an agent of its own with the name latere-chat. Rename it at latere.ai, then try again.",
		},
		"no agents": {
			change: func(a *hostedPlace) { a.refuses("PUT "+hostedAgent, http.StatusForbidden, "agents_not_enabled") }, says: "This account cannot use the agent of latere.ai yet.",
		},
		"a sign-in that is refused": {
			change: func(a *hostedPlace) { a.refuses("POST sessions", http.StatusUnauthorized, "unauthenticated") },
			says:   "The sign-in at Latere was refused. Sign in again in Settings › Models.",
		},
		"a computer that is not taken": {
			change: func(a *hostedPlace) {
				a.refuses("POST sessions", http.StatusUnprocessableEntity, "machine_unavailable")
			},
			says: "The agent of latere.ai could not start. The provider says: “No.”",
		},
		"a service that is down": {
			change: func(a *hostedPlace) { a.refuses("POST sessions", http.StatusServiceUnavailable, "unavailable") }, reason: harness.ReasonLimit,
			says: "The agent of latere.ai is overloaded or does not answer.",
		},
		"nobody there":                {change: func(a *hostedPlace) { a.environ = append(a.environ, "LATERE_AGENTS_URL=http://127.0.0.1:1") }, says: "latere.ai cannot be reached."},
		"a conversation that is gone": {change: func(a *hostedPlace) { a.request.SessionID = "ses_01K0000000000000000000000A" }, reason: harness.ReasonSessionLost, says: "conversation"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := hostedAt(t, tc.does)
			if tc.change != nil {
				tc.change(a)
			}
			out, _, code := a.run()
			if code == 0 || !out.Failed || out.Reason("") != tc.reason || !strings.Contains(out.Answer, tc.says) {
				t.Errorf("ended with %d, for the reason %d: %q; want %q", code, out.Reason(""), out.Answer, tc.says)
			}
		})
	}
}

func (a *hostedPlace) refuses(call string, status int, code string) {
	a.platform.with(func() { a.platform.refuses[call] = refusal{status, code, "No."} })
}

// Some limits are on one answer or on one turn, and Wallfacer has the agent go on after them.
func TestHosted_GoesOn(t *testing.T) {
	t.Parallel()
	for why, want := range map[session.StopReason]string{session.StopOutputLimit: "max_tokens", session.StopTurnLimit: "pause_turn"} {
		if out, _, _ := hostedAt(t, []step{says("So far."), rests(why)}).run(); out.Failed || out.StopReason != want {
			t.Errorf("after %s it ended with %+v, want %s", why, out, want)
		}
	}
}

// A conversation cannot go on once it has ended, in another folder or with the other of the two
// agents. Wallfacer then begins a new one.
func TestHosted_ConversationsThatAreLost(t *testing.T) {
	t.Parallel()
	a := hostedAt(t, []step{says("One.")}, []step{ends(session.StopExpired)})
	first, _, _ := a.run()
	a.request.SessionID = first.SessionID
	lost := func(what string) {
		t.Helper()
		if out, _, _ := a.run(); !out.Failed || out.Reason("") != harness.ReasonSessionLost {
			t.Errorf("%s: ended with %+v", what, out)
		}
	}
	room := a.request.Room
	a.request.Room = ""
	lost("in another folder")
	a.request.Room = room
	a.run()
	lost("after its end")

	a.request.Model, a.environ = "anthropic/claude-opus-5-6", append(a.environ, "ANTHROPIC_API_KEY=k")
	lost("with the agent of Wallfacer")
}
