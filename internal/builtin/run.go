// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"latere.ai/x/pkg/llmdialect/ir"
	"latere.ai/x/pkg/llmdialect/lux"
	topos "latere.ai/x/topos/harness"
	"latere.ai/x/topos/harness/tools"
	"latere.ai/x/topos/machine/host"
	"latere.ai/x/topos/models/dialect"
	"latere.ai/x/topos/prompts"
	"latere.ai/x/topos/runner"
	"latere.ai/x/topos/session"
	"latere.ai/x/topos/session/dir"

	"latere.ai/x/wallfacer/internal/harness"
)

// noLimit is the time that a conversation and one answer may take. Wallfacer itself ends an
// agent that is silent for too long, and a chat can go on after months.
const noLimit = 100 * 365 * 24 * time.Hour

// retries is how often a model is asked again that does not answer.
var retries = topos.DefaultRetry

// self is whom the conversations belong to. All of them are of the person at this computer.
var self = session.Sender{Subject: "wallfacer", Name: "Wallfacer", Kind: session.SenderPerson}

// agentID is what Topos wants to know an agent by.
const agentID = "agent_00000000000000000000000000"

// errNotOnWindows is there until the library keeps conversations on Windows: v0.73.0 writes a
// folder through to the disk, which Windows allows only for files.
var errNotOnWindows = errors.New("the built-in agent does not work on Windows yet. Choose a model of another account")

// run works on a prompt, tells what happens, and returns how it has ended.
func run(ctx context.Context, asked harness.Request, environ []string, tell func(...harness.Event)) harness.Event {
	model, err := connect(ctx, asked.Model, environ)
	if err != nil {
		return failed(err)
	}
	if asked.Cwd == "" {
		if asked.Cwd, err = os.Getwd(); err != nil {
			return failed(err)
		}
	}
	store, err := dir.Open(ctx, asked.Sessions)
	if err != nil && runtime.GOOS == "windows" {
		return failed(errNotOnWindows)
	}
	if err != nil {
		return failed(fmt.Errorf("open the conversations: %w", err))
	}
	talk, err := begin(ctx, store, asked)
	if err != nil {
		return failed(err)
	}
	tell(harness.Event{Kind: harness.KindSystemInit, SessionID: talk.ID, Model: model.shown})

	machine, err := open(asked, talk.ID, environ)
	if err != nil {
		return failed(err)
	}
	// It ends what the agent has left running, and lets go of the folder. The work is done then.
	defer func() { _ = machine.Stop(context.WithoutCancel(ctx)) }()
	r, err := runner.New(runner.Options{
		Store: store, ID: fmt.Sprint("wallfacer-", os.Getpid()), Kind: runner.KindLocal,
		Harness: func(context.Context, session.Session) (topos.Config, error) {
			return configure(asked, model, machine)
		},
	})
	if err != nil {
		return failed(err)
	}
	watched := watch(context.WithoutCancel(ctx), store, talk, tell)
	out, driven := r.Drive(ctx, talk.ID)
	account, err := watched.end(context.WithoutCancel(ctx))
	switch {
	case driven != nil:
		return account.with(failed(driven))
	case err != nil:
		return account.with(failed(fmt.Errorf("read the conversation: %w", err)))
	}
	return account.end(out)
}

// begin puts the prompt into the conversation that goes on, or into a new one.
func begin(ctx context.Context, store *dir.Store, asked harness.Request) (session.Session, error) {
	now := time.Now().UTC()
	id := asked.SessionID
	if id == "" {
		tidy(ctx, store, asked.Sessions, now)
		s := session.New(session.AgentRef{ID: agentID, Name: "wallfacer", Version: 1}, self, session.RunnerExternal, session.Machine{Kind: session.MachineHost, Workdir: asked.Cwd}, now)
		s.Writer = &session.Writer{Kind: session.RunnerExternal, Subject: self.Subject, Since: now}
		s.Limits, s.ExpiresAt = session.Limits{TurnTimeout: noLimit.String(), MaxAge: noLimit.String()}, now.Add(noLimit)
		if err := store.Create(ctx, s, nil); err != nil {
			return s, fmt.Errorf("begin a conversation: %w", err)
		}
		id = s.ID
	}
	s, err := store.Get(ctx, id)
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return s, errLost
		}
		return s, fmt.Errorf("open the conversation: %w", err)
	}
	prompt := asked.Prompt
	if prompt == "" {
		prompt = "Continue."
	}
	said, err := session.NewEvent(session.TypeUserMessage, session.UserMessage{
		Sender: self, Content: []lux.Block{{Type: ir.BlockText, Text: prompt}},
	}, now)
	if err != nil {
		return s, err
	}
	batch := []session.Event{said}
	session.Stamp(id, s.LastSeq, batch)
	if _, err := store.Append(ctx, id, s.LastSeq, batch); err != nil {
		return s, fmt.Errorf("add the prompt to the conversation: %w", err)
	}
	s.LastSeq++
	return s, nil
}

// open opens the folder of the work, where the commands run as well.
func open(asked harness.Request, id string, environ []string) (*host.Host, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	machine, err := host.Open(host.Options{
		Workdir: asked.Cwd, Roots: asked.Writable, SpillDir: spillOf(asked.Sessions, id),
		Home: home, DataDir: asked.Sessions, Environ: withoutKeys(environ), ID: id, Owner: id,
	})
	if err != nil {
		return nil, fmt.Errorf("open the folder of the work: %w", err)
	}
	return machine, nil
}

// configure says with what the agent works.
func configure(asked harness.Request, model connection, machine *host.Host) (topos.Config, error) {
	registry := tools.NewRegistry()
	var names []string
	for _, tool := range tools.Builtins() {
		if name := tool.Definition().Name; may(asked.Permission, name) {
			if err := registry.AddBuiltin(tool); err != nil {
				return topos.Config{}, err
			}
			names = append(names, name)
		}
	}
	return topos.Config{
		Model: &dialect.Model{}, Connection: model.Connection, Entry: model.figures,
		Machine: machine, Tools: registry,
		// Nobody is there to answer, as with every other program.
		Policy:      topos.Policy{Mode: topos.ModeConfirm, AlwaysAllow: names},
		Prompt:      prompts.HarnessOptions{Host: true},
		TurnTimeout: noLimit, Retry: retries,
		// Topos would keep each state of the files in the repository of the person. Wallfacer
		// makes the commits of a task itself.
		Checkpoint: func(context.Context, int, string) (*session.CheckpointRef, error) { return nil, nil },
	}, nil
}

// spillOf is the folder for what is too long for a conversation, such as the output of a build.
func spillOf(sessions, id string) string { return filepath.Join(sessions, "spill", id) }

// may reports whether an agent with a permission gets a tool.
func may(p harness.Permission, tool string) bool {
	switch p {
	case harness.PermissionNone:
		return false
	case harness.PermissionLook, harness.PermissionReadOnly:
		return tool == tools.NameRead || tool == tools.NameGrep || tool == tools.NameGlob
	case harness.PermissionEdit:
		return tool != tools.NameBash
	default:
		return true
	}
}
