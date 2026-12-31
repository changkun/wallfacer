// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"
	"latere.ai/x/pkg/relpath"
	accounts "latere.ai/x/sdk-go/account"
	"latere.ai/x/sdk-go/agents"
	"latere.ai/x/sdk-go/latere"
	"latere.ai/x/topos/session"

	"latere.ai/x/wallfacer/internal/atlatere"
	"latere.ai/x/wallfacer/internal/harness"
)

const (
	// hostedAgent is the agent that Latere publishes for everybody.
	hostedAgent = "latere-chat"
	// settles is how long an earlier turn may take to end after it was told to.
	settles = 30 * time.Second
	// tellsToStop is how long latere.ai has to hear that this program ends. Whoever ended it waits
	// for it only a little longer.
	tellsToStop = 4 * time.Second
)

// hosted is a conversation at latere.ai. The agent thinks there, and its tools work in a folder of
// this computer.
type hosted struct {
	agents     *agents.Client
	id         string
	permission harness.Permission
	seen       account
	asks       []agents.ConfirmToolParams // what it has asked for and got no answer to
	waits      string                     // what it waits for on this computer, see [session.SessionMachineWaiting]
}

// runHosted is [run] with the agent at latere.ai, at one of the levels that it has.
func runHosted(ctx context.Context, asked harness.Request, level string, environ []string, tell func(...harness.Event)) harness.Event {
	talk, prompt, err := openHosted(ctx, asked, environ)
	if err != nil {
		return hostedFailed(err)
	}
	tell(harness.Event{Kind: harness.KindSystemInit, SessionID: talk.id, Model: asked.Model})
	how, err := talk.turn(ctx, level, prompt, tell)
	if err != nil {
		talk.interrupt(ctx)
		return talk.seen.with(hostedFailed(err))
	}
	return talk.end(how)
}

// openHosted opens the conversation that goes on, or a new one, and returns what the agent is told
// in it.
func openHosted(ctx context.Context, asked harness.Request, environ []string) (*hosted, string, error) {
	lookup := func(name string) string { return valueOf(environ, name) }
	who, err := atlatere.SignIn(lookup)
	if err != nil {
		return nil, "", err
	}
	folder := cmp.Or(asked.Room, asked.Cwd)
	if folder, err = filepath.EvalSymlinks(folder); err != nil {
		return nil, "", fmt.Errorf("open the folder of the work: %w", err)
	}
	computer, err := atlatere.Connected(ctx, lookup, folder)
	if err != nil {
		return nil, "", err
	}
	if err := computer.Shares(folder, may(asked.Permission, "write")); err != nil {
		return nil, "", err
	}
	config, err := latere.NewConfig(
		latere.WithBaseURL(cmp.Or(lookup("LATERE_AGENTS_URL"), latere.DefaultBaseURL)),
		latere.WithHTTPClient(otel.HTTPClient()),
		latere.WithMaxRetries(retries.MaxAttempts), latere.WithBackoff(retries.Base, retries.Max),
		latere.WithTokenSource(latere.TokenSourceFunc(func(ctx context.Context) (latere.Token, error) {
			token, err := who.Actor(ctx, latere.DefaultAudience)
			return latere.Token{Value: token}, err
		})),
	)
	if err != nil {
		return nil, "", err
	}
	talk := &hosted{agents: agents.New(config), id: asked.SessionID, permission: asked.Permission}
	if talk.id != "" {
		return talk, cmp.Or(asked.Prompt, "Continue."), talk.resume(ctx, folder)
	}
	// Whoever has none of this agent gets a copy of it, and everybody the version of now.
	if _, err := accounts.New(config).ApplyManagedAgent(ctx, hostedAgent, &accounts.ApplyManagedAgentParams{TimeZone: timeZone(environ)}); err != nil {
		return nil, "", err
	}
	made, err := talk.agents.CreateSession(ctx, &agents.CreateSessionParams{
		Agent: hostedAgent, Machine: &agents.Machine{Kind: agents.MachineDevice, Environment: computer.ID, Workdir: folder},
	})
	if err != nil {
		return nil, "", err
	}
	talk.id = made.ID
	return talk, circumstances(asked, folder, environ) + "\n\n" + asked.Prompt, nil
}

// resume opens a conversation that was there before. One that this program has left while the
// agent worked is stopped first: nobody would see what the agent does.
func (t *hosted) resume(ctx context.Context, folder string) error {
	s, err := t.agents.GetSession(ctx, t.id)
	switch {
	case errors.Is(err, latere.ErrNotFound):
		return errLost
	case err != nil:
		return err
	case s.Status == agents.StatusEnded, s.Machine == nil, s.Machine.Workdir != folder:
		return errLost // it cannot go on, or not here
	case s.Status != agents.StatusRunning:
		return nil
	}
	ctx, end := context.WithTimeout(ctx, settles)
	defer end()
	if _, err := t.agents.Interrupt(ctx, t.id); err != nil && !errors.Is(err, latere.ErrConflict) {
		return err
	}
	_, err = t.follow(ctx, s.LastSeq+1, func(session.Event, *session.SessionStatus) (bool, error) { return true, nil })
	return err
}

// turn tells the agent something and returns how its work on that has ended.
func (t *hosted) turn(ctx context.Context, level, prompt string, tell func(...harness.Event)) (session.SessionStatus, error) {
	// On a computer each change waits for an approval anyway. Elsewhere it is asked for, so that
	// the agent does nothing with a connected service that nobody has allowed.
	change := &agents.UpdateSessionParams{Model: &agents.ModelChange{Name: "tier/" + level}, Policy: agents.PolicyConfirm}
	if _, err := t.agents.UpdateSession(ctx, t.id, change); err != nil {
		return session.SessionStatus{}, err
	}
	said, err := t.agents.SendMessage(ctx, t.id, &agents.SendMessageParams{Content: []agents.ContentBlock{agents.Text(prompt)}})
	if err != nil {
		return session.SessionStatus{}, err
	}
	return t.follow(ctx, said.Seq+1, func(e session.Event, rests *session.SessionStatus) (bool, error) {
		t.seen.entries = append(t.seen.entries, e)
		if events := t.seen.read(e); e.Subagent == "" || e.Type != session.TypeAgentMessage {
			tell(events...) // what a helper says is for the agent, which says itself what came of it
		}
		t.note(e)
		if rests == nil || rests.StopReason != session.StopToolConfirmation {
			return true, nil
		}
		return false, t.answer(ctx)
	})
}

// follow reads the conversation from an entry on until the agent rests, and returns why it does.
// take gets each entry, with the state in the ones that say that the agent rests, and says whether
// it is over then.
func (t *hosted) follow(ctx context.Context, from int64, take func(session.Event, *session.SessionStatus) (over bool, err error)) (session.SessionStatus, error) {
	for item, err := range t.agents.StreamEvents(ctx, t.id, &agents.StreamEventsParams{FromSeq: from}) {
		if err != nil {
			return session.SessionStatus{}, err
		}
		if item.Event == nil {
			continue
		}
		var e session.Event
		if err := session.Unmarshal(item.Event.RawJSON(), &e); err != nil {
			return session.SessionStatus{}, fmt.Errorf("read the conversation: %w", err)
		}
		var rests *session.SessionStatus
		if e.Type == session.TypeSessionStatus && e.Subagent == "" {
			var s session.SessionStatus
			if err := e.Decode(&s); err != nil {
				return s, fmt.Errorf("read the conversation: %w", err)
			}
			if s.Status != session.StatusRunning {
				rests = &s
			}
		}
		if over, err := take(e, rests); err != nil {
			return session.SessionStatus{}, err
		} else if over && rests != nil {
			return *rests, nil
		}
	}
	return session.SessionStatus{}, cmp.Or(ctx.Err(), errors.New("latere.ai has ended the conversation"))
}

// note keeps what the agent asks for and what it waits for.
func (t *hosted) note(e session.Event) {
	switch e.Type {
	case session.TypeAgentToolUse:
		var use session.AgentToolUse
		if e.Decode(&use) == nil && use.Verdict == string(agents.VerdictAsk) {
			ask := agents.ConfirmToolParams{ToolUseID: use.ToolUseID, Decision: agents.DecisionAllow}
			if _, ours := toolNames[use.Name]; !ours || !may(t.permission, use.Name) {
				ask.Decision, ask.Note = agents.DecisionDeny, "This is not allowed here. Go on without it, and do not try it in another way."
			}
			t.asks = append(t.asks, ask)
		}
	case session.TypeApprovalRequested:
		var asked session.ApprovalRequested
		if e.Decode(&asked) == nil && asked.Verdict == string(agents.VerdictAsk) {
			t.asks = append(t.asks, agents.ConfirmToolParams{
				ApprovalID: asked.ApprovalID, Decision: agents.DecisionDeny, Note: "Nobody is here to allow it. Go on without it.",
			})
		}
	case session.TypeMachineWaiting:
		var waits session.SessionMachineWaiting
		if e.Decode(&waits) == nil {
			t.waits = waits.Reason
		}
	}
}

// answer decides about all that the agent has asked for. What the person has decided meanwhile, at
// latere.ai, stays.
func (t *hosted) answer(ctx context.Context) error {
	for _, ask := range t.asks {
		if _, err := t.agents.ConfirmTool(ctx, t.id, &ask); err != nil && !errors.Is(err, latere.ErrConflict) {
			return err
		}
	}
	t.asks = nil
	return nil
}

// interrupt has the agent stop when nobody here listens to it any more. An agent that rests
// already refuses, and one that is not reached goes on until it rests by itself.
func (t *hosted) interrupt(ctx context.Context) {
	ctx, end := context.WithTimeout(context.WithoutCancel(ctx), tellsToStop)
	defer end()
	_, _ = t.agents.Interrupt(ctx, t.id)
}

// circumstances says where the agent is. It was made for chats at latere.ai, and works on a
// computer of its own there.
func circumstances(asked harness.Request, folder string, environ []string) string {
	lines := []string{
		"The folder of this work is " + asked.Cwd + ". It is on the computer of the person who asks, not on one of yours. The files that you read and write are there, and so are the commands that you run.",
		"",
		"- Read AGENTS.md in that folder first, or CLAUDE.md if there is no AGENTS.md, and follow it.",
		"- Nobody answers while you work. Decide what is open, and name it in your answer.",
	}
	if may(asked.Permission, "write") {
		lines = append(lines, "- You can write in "+folder+" and nowhere else. If you are to write a file in another place, put its content into your answer.")
	} else {
		lines = append(lines, "- Only read. Do not change a file, and do not run a command.")
	}
	if asked.Room != "" {
		lines = append(lines, "- Git cannot write there. Do not commit: leave your changes in the files, and Wallfacer commits them.")
	}
	for _, variable := range environ {
		name, value, _ := strings.Cut(variable, "=")
		if !strings.HasPrefix(name, "WALLFACER_") || !filepath.IsAbs(value) {
			continue
		}
		if in, err := relpath.Contains(folder, value); err == nil && in {
			lines = append(lines, "- $"+name+" is "+value+". Your commands do not have this variable.")
		}
	}
	return strings.Join(lines, "\n")
}

// timeZone returns the name of the time zone of this computer, and nothing when it has none. The
// agent has something that it does at night.
func timeZone(environ []string) string {
	name := valueOf(environ, "TZ")
	if name == "" {
		file, err := os.Readlink("/etc/localtime")
		if err != nil {
			return ""
		}
		_, name, _ = strings.Cut(file, "zoneinfo/")
	}
	if _, err := time.LoadLocation(name); err != nil {
		return ""
	}
	return name
}
