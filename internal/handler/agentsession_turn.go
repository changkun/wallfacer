// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/whiteboard"
)

// agentStderrLogRunes bounds the stderr excerpt logged when an agent exits
// non-zero: enough to identify a crash or an auth failure, not the whole stream.
const agentStderrLogRunes = 2000

// agentTurn is one accepted message on its way to a stored reply.
type agentTurn struct {
	*agentsession.Turn
	conversation *agentsession.ConversationStore
	threadID     string
	sent         agentsession.Outgoing
	message      string            // what the user typed
	files        []attachment.File // what came with it
	comments     []comments.Asked  // what it asks for at lines of files
	prompt       string            // what the agent is asked, built from message
	instructions agentsession.Instructions
	on           harness.Pick
	focusedSpec  string
	newSpec      *agentsession.NewSpec // the one that the message made
	focusedTask  string                // task named by the message
	pinnedTask   string                // task the thread refines, empty when it plans specs
	specsBefore  []spec.Snapshot
	vagueBefore  map[spec.Place]spec.VagueTexts
	takeNewSpecs func() // gives the project the specs that the turn has written

	// The workspace group the message was sent in. The user may switch to
	// another one while the agent answers.
	store      *store.Store
	threads    *agentsession.Manager
	workspaces []string
	places     []spec.Place // of the specs of the workspace
	pages      page.Folder
	drawings   *whiteboard.Copy
	usageKey   string // storage key of the group, which outlives a change of its folders
	// lands says how the branch of a folder gets to others, as it is chosen now.
	lands   func(ctx context.Context, folder string) shipchoice.Land
	project string // what the agent is told of the project,
	notes   string // of the notes,
	tasks   string // and of the tasks that it has proposed
	steps   string // the commands that Wallfacer has carried out since its last answer

	finishes *finishedSpec // set by the command that finishes a spec
	board    chatDesk      // what the agent changes there
}

// answerMessage does what a message asks for: Wallfacer itself, when it is a command that needs no
// agent, and the agent otherwise.
func (b *Board) answerMessage(ctx context.Context, t agentTurn) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("agent turn panicked", "recover", rec)
		}
	}()
	defer t.End()
	defer t.answered()
	if !b.takeStep(ctx, &t) {
		b.askAgent(ctx, t)
	}
}

// askAgent asks the agent and stores its reply. An agent on another harness
// than the last one is asked with the conversation so far in the prompt, and so
// is one that no longer knows the session, once more.
func (h *Handler) askAgent(ctx context.Context, t agentTurn) {
	defer t.takeDrawings()
	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("agent turn: read the stored session; starting a new one", "thread", t.threadID, "err", err)
	}
	resume := session.KnownTo(t.on.Harness)
	var reply *agentsession.Reply
	switch {
	case resume != "":
		reply = t.goOn(ctx, session)
	case session.SessionID != "":
		reply = t.begin(ctx, t.conversation.BuildHistoryContext())
	default:
		reply = t.begin(ctx, "")
	}
	if resume != "" && !t.Stopped() && reply.Reason(string(reply.Stderr)) == harness.ReasonSessionLost {
		slog.Warn("agent turn: stale session, asking again with the conversation so far", "thread", t.threadID)
		t.saveSession("", nil)
		reply = t.begin(ctx, t.conversation.BuildHistoryContext())
	}
	if t.Stopped() && !reply.Ended {
		t.storeStoppedReply(ctx, reply)
		return
	}
	if reply.Failed {
		t.storeFailure(ctx, reply)
		return
	}
	t.board.told()
	h.bookReply(ctx, t, reply)
	h.storeAgentReply(ctx, t, reply)
}

// takeDrawings gives the person what the agent has drawn, and says in the chat where the
// person finds what they have drawn meanwhile.
func (t agentTurn) takeDrawings() {
	taken, err := t.drawings.Take()
	if err != nil {
		slog.Error("agent turn: a drawing that the agent has changed is not on the whiteboard", "thread", t.threadID, "folder", t.drawings.Dir(), "err", err)
	}
	for _, both := range taken.Beside {
		t.append(t.note(fmt.Sprintf("Your changes to “%s” are in “%s”.", both.Name, both.Saved)))
	}
	for _, name := range taken.Broken {
		t.append(t.note(fmt.Sprintf("The agent's change to “%s” cannot be opened. The drawing is as it was.", name)))
	}
}

// storeStoppedReply keeps what the agent had said when the turn was stopped, and
// says that it was.
func (t agentTurn) storeStoppedReply(ctx context.Context, reply *agentsession.Reply) {
	text := reply.Words()
	if round := t.keepUnfinished(ctx, text); text != "" || round > 0 {
		at := time.Now().UTC()
		t.append(agentsession.Message{
			Role:        "assistant",
			Content:     text,
			Changes:     t.board.changes(ctx, text, at),
			Timestamp:   at,
			FocusedSpec: t.focusedSpec,
			FocusedTask: t.focusedTask,
			Events:      reply.Events(),
			PlanRound:   round,
		})
	}
	t.append(agentsession.Stopped(t.focusedSpec, t.focusedTask))
}

// answered says that nothing more comes of the message.
func (t agentTurn) answered() {
	if err := t.threads.Answered(t.sent.ID); err != nil {
		// The next start finds the reply in the chat and drops the message then.
		slog.Warn("chat: a message that was answered is still listed as being answered", "thread", t.threadID, "err", err)
	}
}

// storeFailure keeps why there is no reply, so that it is still seen when the chat is opened
// again.
func (t agentTurn) storeFailure(ctx context.Context, reply *agentsession.Reply) {
	round := t.keepUnfinished(ctx, reply.Answer)
	t.append(agentsession.Message{
		Role:        "assistant",
		Content:     reply.Answer,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
		Events:      reply.Events(),
		PlanRound:   round,
	})
}

// keepUnfinished makes a round of what an agent that did not come to its end has written in the
// app, and returns its number. The person cannot look at git there and take it back, which is
// how it is in a repository.
func (t agentTurn) keepUnfinished(ctx context.Context, said string) (round int) {
	ctx = context.WithoutCancel(ctx)
	for _, specs := range t.writtenSpecs(ctx) {
		if !specs.Place.Outside() {
			continue
		}
		n, err := specs.Commit(ctx, agentsession.Round{Reply: said, Thread: t.threadID}, nil)
		if err != nil {
			slog.Error("a change to specs in the app cannot be taken back", "folder", specs.Place.Folder, "err", err)
		}
		round = max(round, n)
	}
	return round
}

// begin asks the agent in a new session. What it was told before in another one stands in
// history.
func (t agentTurn) begin(ctx context.Context, history string) *agentsession.Reply {
	return t.ask(ctx, t.instructions.Before(history+t.prompt), agentsession.ResumeInfo{})
}

// goOn asks the agent in the session that it has. It is told what is new, and that comes after
// all that the session has: a model reads the part of a conversation that did not change from
// its cache, for a tenth of the price or less.
func (t agentTurn) goOn(ctx context.Context, session agentsession.ResumeInfo) *agentsession.Reply {
	fresh := t.instructions.Without(session.Told)
	if len(fresh) == 0 && strings.HasPrefix(t.prompt, "/") {
		// A program takes it for a command of its own when nothing stands before it.
		return t.ask(ctx, "The message:\n\n"+t.prompt, session)
	}
	return t.ask(ctx, fresh.Before(t.prompt), session)
}

// ask runs the agent once. A run that fails on its own ends in an error, whether its program
// reported one or not.
func (t agentTurn) ask(ctx context.Context, prompt string, session agentsession.ResumeInfo) *agentsession.Reply {
	asked := harness.Request{Prompt: prompt, Model: t.on.Model, SessionID: session.SessionID, Permission: harness.PermissionFull}
	if t.pinnedTask != "" {
		// The chat is about the prompt of the task, so the agent has no file to edit
		// and no page to write.
		asked.Permission = harness.PermissionReadOnly
	} else {
		asked.Writable = t.writable()
	}
	reply, err := t.Run(ctx, t.on.Harness, asked)
	switch {
	case t.Stopped():
	case errors.Is(err, agentsession.ErrNotStarted):
		slog.Error("agent did not start", "thread", t.threadID, "error", err)
		reply.Fail("agent_launch_failed", "The agent could not start. Settings › Models shows what is missing.", err.Error())
	case err != nil || reply.ExitCode != 0:
		slog.Error("agent exited non-zero", "thread", t.threadID, "code", reply.ExitCode, "error", err,
			"stderr", sanitize.Truncate(string(reply.Stderr), agentStderrLogRunes))
		if !reply.Failed {
			reply.Fail("agent_exit_failed",
				"The agent stopped before finishing its reply. Check its account in Settings › Models.",
				fmt.Sprintf("exit code %d: %v", reply.ExitCode, err))
		}
	}
	if reply.SessionID != "" {
		t.saveSession(reply.SessionID, t.toldBy(reply, session.Told))
	}
	return reply
}

// writable are the folders that the agent writes into beside the one that it works in.
func (t agentTurn) writable() []string {
	var folders []string
	if len(t.workspaces) > 0 {
		folders = slices.Clone(t.workspaces[1:])
	}
	for _, place := range t.places {
		if place.Outside() {
			folders = append(folders, place.Dir)
		}
	}
	for _, own := range []interface {
		Make() error
		Dir() string
	}{t.pages, t.drawings} {
		if err := own.Make(); err != nil {
			slog.Warn("agent turn: the agent may be unable to write a page or a drawing", "thread", t.threadID, "err", err)
			continue
		}
		folders = append(folders, own.Dir())
	}
	return folders
}

// toldBy returns what the session has been told after a reply. One that failed may not have the
// message, and one that was shortened may have lost what came before it.
func (t agentTurn) toldBy(reply *agentsession.Reply, before agentsession.Told) agentsession.Told {
	switch {
	case reply.Shortened:
		return nil
	case !reply.Ended || reply.Failed:
		return before
	}
	return t.instructions.After(before)
}

// knows keeps the agent from being told what it has just written itself.
func (t agentTurn) knows(what agentsession.Instructions) {
	info, err := t.conversation.LoadSession()
	if err == nil && info.Told != nil { // see toldBy
		info.Told = what.After(info.Told)
		err = t.conversation.SaveSession(info)
	}
	if err != nil {
		slog.Warn("agent turn: the agent is told its own prompt again", "thread", t.threadID, "err", err)
	}
}

// saveSession stores the session the next message resumes, or that there is
// none, with what it was told, and keeps what the thread is pinned to. A message about a spec
// moves the pin to it.
func (t agentTurn) saveSession(id string, told agentsession.Told) {
	info, err := t.conversation.LoadSession()
	if err == nil {
		info.SessionID, info.Harness, info.Told = id, t.on.Harness, told
		info.LastActive = time.Now().UTC()
		info.Steps = "" // it was told of them
		if t.focusedSpec != "" {
			info.FocusedSpec = t.focusedSpec
		}
		err = t.conversation.SaveSession(info)
	}
	if err != nil {
		slog.Warn("agent turn: store the session; the next message starts without it", "thread", t.threadID, "err", err)
	}
}

// storeAgentReply applies the reply to the task or the specs the thread is
// about, and adds it to the conversation.
func (h *Handler) storeAgentReply(ctx context.Context, t agentTurn, reply *agentsession.Reply) {
	text := reply.Words()
	t.answerComments(text)
	var round specRound
	var promptErr error
	if t.pinnedTask != "" {
		var prompt string
		if text, prompt = agentsession.SplitTaskPrompt(text); prompt != "" {
			if round.number, promptErr = t.changePrompt(ctx, prompt); promptErr == nil {
				t.knows(aboutTask(ctx, h.runner.Prompts(), t.store, t.pinnedTask))
			}
		}
	} else {
		round = h.applySpecRound(ctx, t, reply.Said, text)
	}
	if text == "" {
		return
	}
	at := time.Now().UTC()
	changes := t.board.changes(ctx, text, at)
	t.append(agentsession.Message{
		Role:        "assistant",
		Content:     text,
		Changes:     changes,
		Timestamp:   at,
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
		Events:      reply.Events(),
		PlanRound:   round.number,
		NewSpecs:    round.made,
	})
	if t.pinnedTask == "" { // else a block can be a part of the prompt
		t.board.doAlone(ctx, changes)
	}
	if promptErr != nil {
		slog.Warn("agent turn: the reply did not become the task's prompt", "task", t.pinnedTask, "err", promptErr)
		t.append(t.note(t.explainKeptPrompt(ctx)))
	}
	if round.finished != "" {
		t.append(t.note(round.finished))
	}
	t.threads.Touch(t.threadID)
}

// answerComments puts what the agent says about comments into their threads. It has finished
// without a word on those of this message that it does not mention. The chat keeps the answer
// as it is.
func (t agentTurn) answerComments(text string) {
	asked, err := t.threads.Asked(t.threadID)
	if err == nil {
		_, said := comments.TakeAnswers(text, asked)
		answers := comments.ByThread(t.comments, nil)
		maps.Copy(answers, said)
		err = t.store.Comments().Answer(answers)
	}
	if err != nil {
		slog.Error("agent turn: keep what the agent says about comments", "thread", t.threadID, "err", err)
	}
}

// explainKeptPrompt says why the task still has the prompt it had when the
// message was sent.
func (t agentTurn) explainKeptPrompt(ctx context.Context) string {
	if refused := promptRefusal(ctx, t.store, t.pinnedTask); refused != nil {
		return refused.failure.Message()
	}
	return failChatPromptNotSaved.Message()
}

// changePrompt gives the task of the chat a new prompt and returns the number of
// the round.
func (t agentTurn) changePrompt(ctx context.Context, prompt string) (int, error) {
	id, err := uuid.Parse(t.pinnedTask)
	if err != nil {
		return 0, err
	}
	return changeTaskPrompt(ctx, t.store, id, t.threadID, prompt)
}

// note is what Wallfacer says about the message.
func (t agentTurn) note(text string) agentsession.Message {
	return agentsession.Note(text, t.focusedSpec, t.focusedTask)
}

func (t agentTurn) append(m agentsession.Message) {
	if err := t.conversation.AppendMessage(m); err != nil {
		slog.Error("agent turn: store a message", "thread", t.threadID, "role", m.Role, "err", err)
	}
}

// A specRound is what a reply did to the specs.
type specRound struct {
	number   int // of its commits, or 0 when no spec changed
	made     []agentsession.NewSpec
	finished string // what the chat says of the spec that the message finishes
}

// applySpecRound creates the specs the reply asks for, completes the one that the message
// finishes, makes vague ones drafted that now have a text, and commits every spec the round
// wrote, one commit per workspace.
func (h *Handler) applySpecRound(ctx context.Context, t agentTurn, said []string, text string) (round specRound) {
	if len(t.workspaces) > 0 {
		var problems []agentsession.Message
		round.made, problems = agentsession.CreateRequestedSpecs(t.places, said, t.focusedSpec, time.Now().UTC())
		for _, m := range problems {
			t.append(m)
		}
	}

	t.takeNewSpecs()

	written := t.writtenSpecs(ctx) // by the agent, so before Wallfacer changes one
	var change spec.Change
	round.finished, change = t.finishSpec()
	changes := t.draftSpecs()
	if t.finishes != nil {
		place := t.finishes.file.Place
		changes[place] = changes[place].And(change)
	}
	for _, specs := range written {
		var generate agentsession.CommitMessageGenerator
		if h.runner != nil {
			generate = func(ctx context.Context, data prompts.CommitData) (string, error) {
				return h.runner.GenerateCommitMessage(ctx, specs.Place.Folder, data)
			}
		}
		what := agentsession.Round{Message: comments.Say(t.message, t.comments), Reply: text, Thread: t.threadID, Change: changes[specs.Place]}
		n, err := specs.Commit(ctx, what, generate)
		if err != nil {
			slog.Warn("planning commit failed", "workspace", specs.Place.Folder, "err", err)
			continue
		}
		round.number = max(round.number, n)
		if folder := specs.Place.Folder; n > 0 && !specs.Place.Outside() && t.lands(ctx, folder) == shipchoice.LandPush {
			pushBranch(ctx, folder)
		}
	}
	return round
}

// draftSpecs makes the vague specs drafted whose text the round has written, and returns the
// change of each place.
func (t agentTurn) draftSpecs() map[spec.Place]spec.Change {
	changes := make(map[spec.Place]spec.Change, len(t.places))
	for _, place := range t.places {
		changes[place] = spec.DraftWritten(place, t.vagueBefore[place])
	}
	return changes
}

// writtenSpecs returns what the agent has written in each folder that git can read.
func (t agentTurn) writtenSpecs(ctx context.Context) []agentsession.WrittenSpecs {
	var all []agentsession.WrittenSpecs
	for _, before := range t.specsBefore {
		written, err := agentsession.SpecsWritten(ctx, before)
		if err != nil {
			slog.Warn("the round's specs will not be committed", "workspace", before.Folder, "err", err)
			continue
		}
		all = append(all, written)
	}
	return all
}

// titleChat names a chat that has no name yet after the message that is answered now. A
// message that is only a command has its name already, and so has one that no agent answers.
func (h *Handler) titleChat(ctx context.Context, t agentTurn) {
	if h.runner == nil || strings.TrimSpace(t.message) == "" {
		return
	}
	meta, err := t.threads.Meta(t.threadID)
	if err != nil || !agentsession.IsDefaultThreadName(meta.Name) {
		return
	}
	title := t.nameByCommand(h.commandRegistry)
	if title == "" {
		title, err = h.runner.GenerateAgentSessionTitle(ctx, t.workspaces, t.message)
	}
	if err == nil {
		err = t.threads.Title(t.threadID, title)
	}
	if err != nil {
		slog.Warn("chat: it keeps the name that it was made with", "thread", t.threadID, "err", err)
	}
}

// nameByCommand returns what a chat is called that begins with a command: the label of the command,
// after the title of the spec that it is about, because the label only says "it". It returns "" when
// the words of the message say more than that.
func (t agentTurn) nameByCommand(commands *agentsession.CommandRegistry) string {
	c, words, is := commands.In(t.message)
	if !is || words != "" && !commands.ByServer(t.message) {
		return ""
	}
	f, found := spec.Find(t.places, t.focusedSpec)
	if !c.OnSpec || !found {
		return c.Label
	}
	s, err := f.Read()
	if err != nil {
		return c.Label // the answer to the command says what is wrong with the spec
	}
	return s.Title + ": " + c.Label
}

// bookReply puts what a reply has used on the account of the workspace. A program that reports
// no use leaves a record without any, which still counts the reply.
func (h *Handler) bookReply(ctx context.Context, t agentTurn, reply *agentsession.Reply) {
	if !reply.Ended {
		return
	}
	h.bookRound(ctx, t.usageKey, t.workspaces, store.TurnUsageRecord{
		Timestamp:            time.Now().UTC(),
		InputTokens:          reply.Usage.InputTokens,
		OutputTokens:         reply.Usage.OutputTokens,
		CacheReadInputTokens: reply.Usage.CacheReadTokens,
		CacheCreationTokens:  reply.Usage.CacheCreationTokens,
		CostUSD:              reply.Usage.CostUSD,
		StopReason:           reply.StopReason,
		Sandbox:              t.on.Harness,
		SubAgent:             store.SandboxActivityAgentSession,
	})
}

// bookRound puts what an agent has used without a task on the account of a workspace, and
// of the organization with rules for its folders. A server without a folder for its settings
// keeps none.
func (h *Handler) bookRound(ctx context.Context, groupKey string, folders []string, round store.TurnUsageRecord) {
	h.spend(ctx, round.Usage(), folders...)
	if groupKey == "" || h.configDir == "" {
		return
	}
	existing, _ := store.ReadAgentSessionUsage(h.configDir, groupKey, time.Time{})
	round.Turn = len(existing) + 1
	if err := store.AppendAgentSessionUsage(h.configDir, groupKey, round); err != nil {
		slog.Warn("agentsession: failed to append round usage", "error", err)
	}
}
