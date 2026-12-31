// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatMessageEmpty = failure.New(failure.Invalid, "chat_message_empty",
		"Enter a message.")
	failChatTwoSubjects = failure.New(failure.Unprocessable, "chat_two_subjects",
		"Choose either a spec or a task as the context.")
	failChatModel = failure.New(failure.Invalid, "chat_model_unusable",
		"The model of this chat is not connected. Connect it in Settings › Models.")
	failChatAboutTask = failure.New(failure.Conflict, "chat_about_task",
		"This chat is about a task. Start a new chat to work on specs.")
	failChatAboutSpecs = failure.New(failure.Conflict, "chat_about_specs",
		"This chat is about specs. Start a new chat to work on a task.")
	failChatCommandOnSpec = failure.New(failure.Unprocessable, "chat_command_on_spec",
		"This command needs a spec. Attach one, or create one with /create.")
	failChatSpecWithoutTitle = failure.New(failure.Invalid, "chat_spec_without_title",
		"Write what the spec is about after the command.")
	failChatSpecCommand = failure.New(failure.Invalid, "chat_spec_command_invalid",
		"The spec could not be created. Check its path, status and effort.")
)

// MessageToChat is a message for the agent of a chat.
type MessageToChat struct {
	Message     string `json:"message"`
	FocusedSpec string `json:"focused_spec,omitzero"` // what the message is about,
	FocusedTask string `json:"focused_task,omitzero"` // at most one of the two
	Thread      string `json:"thread"`                // else ?thread=, else the active chat
	Model       string `json:"model,omitzero"`        // else the one of the settings
	// Files are the ones that go with it and wait in the workspace, see KeepFile.
	Files []uuid.UUID `json:"files"`
}

// CheckMessage refuses what no chat could answer, now or later. Without an ID it is the message
// that begins the first chat of the workspace.
func (b *Board) CheckMessage(ctx context.Context, chats *agentsession.Manager, id string, req *MessageToChat) (agentsession.Outgoing, *Refusal) {
	switch {
	case strings.TrimSpace(req.Message) == "" && len(req.Files) == 0:
		return agentsession.Outgoing{}, &Refusal{Failure: failChatMessageEmpty}
	case req.FocusedSpec != "" && req.FocusedTask != "":
		return agentsession.Outgoing{}, &Refusal{Failure: failChatTwoSubjects}
	}
	message := agentsession.NewOutgoing(id, req.Message)
	message.Model = strings.TrimSpace(req.Model)
	if _, refused := b.answersOn(message); refused != nil {
		return agentsession.Outgoing{}, refused
	}
	task, refused := b.FindChatTask(ctx, req.FocusedTask)
	if refused != nil {
		return agentsession.Outgoing{}, refused
	}
	if _, err := chats.Meta(id); id != "" && err != nil {
		return agentsession.Outgoing{}, ChatRefusal(err)
	}
	if command, _, is := b.commandRegistry.In(req.Message); is && command.OnSpec && req.FocusedSpec == "" {
		if _, pinned := b.TaskOfChat(id); pinned || task != "" {
			return agentsession.Outgoing{}, &Refusal{Failure: failChatAboutTask}
		}
		return agentsession.Outgoing{}, &Refusal{Failure: failChatCommandOnSpec}
	}
	message.FocusedSpec, message.FocusedTask = req.FocusedSpec, task
	message.Sender = senderOf(ctx)
	if id == "" {
		first, err := chats.Create("", "", agentsession.ResumeInfo{})
		if err != nil {
			return agentsession.Outgoing{}, ChatRefusal(err)
		}
		message.Thread = first.ID
	}
	return message, nil
}

// answersOn returns what the agent that answers a message runs on. Without a choice it
// starts whether or not anything is ready: what is missing then stands in its answer. One that
// may not be used here never starts. A command that needs no agent runs on nothing.
func (b *Board) answersOn(message agentsession.Outgoing) (harness.Pick, *Refusal) {
	if b.commandRegistry.ByServer(message.Text) {
		return harness.Pick{}, nil
	}
	chosen := message.Choice
	computer := b.Runner.Computer(b.id, b.Folders()...)
	on, err := computer.For(chosen, harness.Need{Works: true})
	if err != nil && (!chosen.IsZero() || computer.Allows(on) != nil) {
		return on, &Refusal{Failure: unusable(failChatModel, err), Cause: err}
	}
	return on, nil
}

// SendWithFiles sends a message whose files are in the folder of its chat by then. A
// refused one leaves none there.
func (b *Board) SendWithFiles(ctx context.Context, chats *agentsession.Manager, message agentsession.Outgoing, ids []uuid.UUID) (ChatOutcome, *Refusal) {
	files, refused := b.ChosenFiles(ids, "", nil)
	if refused != nil {
		return "", refused
	}
	conversation, err := chats.Store(message.Thread)
	if err != nil {
		return "", ChatRefusal(err)
	}
	if message.Files, err = conversation.Files().Add(files); err != nil {
		return "", &Refusal{Failure: FailGivenFileNotKept, Cause: err}
	}
	outcome, refused := b.sendOrWait(ctx, chats, message)
	if refused != nil {
		if err := conversation.Files().Remove(message.Files); err != nil {
			slog.Warn("chat: files of a refused message are still there", "thread", message.Thread, "err", err)
		}
	}
	return outcome, refused
}

// sendOrWait has the agent answer a message at once or, when it is busy or the
// chat has others that wait, after those.
func (b *Board) sendOrWait(ctx context.Context, chats *agentsession.Manager, message agentsession.Outgoing) (ChatOutcome, *Refusal) {
	b.Chats.Start()
	if len(chats.Waiting(message.Thread)) == 0 {
		if turn, free := b.Chats.Begin(message.Thread); free {
			refused := b.startTurn(ctx, chats, turn, message)
			if refused != nil {
				b.AnswerNextMessage() // one may have come while this was looked at
			}
			return chatAccepted, refused
		}
	}
	if err := chats.Wait(message); err != nil {
		return "", ChatRefusal(err)
	}
	b.AnswerNextMessage() // the agent may have become free just before
	return chatWaits, nil
}

// AnswerNextMessage has the agent answer the message that has waited longest. It is
// called whenever the agent has become free, and does nothing while it is busy
// or stopped.
//
//nolint:contextcheck // it answers a message that somebody else may have written
func (b *Board) AnswerNextMessage() {
	for b.Chats.IsRunning() {
		chats := b.Chats.Sessions()
		if chats == nil {
			return
		}
		next, waits := chats.Next()
		if !waits {
			return
		}
		turn, free := b.Chats.Begin(next.Thread)
		if !free {
			return // the end of that turn comes here again
		}
		if !chats.Give(next.ID) {
			turn.End()
			continue
		}
		if refused := b.startTurn(contextOf(next.Sender), chats, turn, next); refused != nil {
			slog.Warn("chat: a message that waited cannot be answered", "thread", next.Thread, "reason", refused.Failure.Code(), "err", refused.Cause)
			if err := chats.Refuse(next.ID, refused.Failure.Message()); err != nil {
				slog.Error("chat: store why a message was refused", "thread", next.Thread, "err", err)
				return // it would be tried again at once
			}
		}
	}
}

// answerWaiting has the agent go on with the messages that waited when the
// workspace was closed or the server stopped.
func (b *Board) answerWaiting() {
	chats := b.Chats.Sessions()
	if chats == nil {
		return
	}
	if _, waits := chats.Next(); waits {
		b.Chats.Start()
		b.AnswerNextMessage()
	}
}

// senderOf and contextOf keep who sent a message while it waits, so that it is
// answered in their name.
func senderOf(ctx context.Context) agentsession.Sender {
	who, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return agentsession.Sender{}
	}
	return agentsession.Sender{Sub: who.Sub, Type: string(actorTypeFor(who))}
}

func contextOf(s agentsession.Sender) context.Context {
	ctx := context.Background()
	if s == (agentsession.Sender{}) {
		return ctx
	}
	return stampEventActor(auth.WithIdentity(ctx, &auth.Identity{Sub: s.Sub, Service: s.Type == string(store.ActorService)}))
}

// startTurn stores the message in its chat and has the agent answer it in the
// background. Nothing is stored when it returns a refusal, and the turn is over.
func (b *Board) startTurn(ctx context.Context, chats *agentsession.Manager, turn *agentsession.Turn, message agentsession.Outgoing) *Refusal {
	accepted := false
	defer func() {
		if !accepted {
			turn.End()
		}
	}()
	conversation, err := chats.Store(message.Thread)
	if err != nil {
		return ChatRefusal(err)
	}
	on, refused := b.answersOn(message)
	if refused != nil {
		return refused
	}
	project := b.projectOfChat(ctx, message.Thread)
	t := agentTurn{
		Turn:         turn,
		conversation: conversation,
		threadID:     message.Thread,
		sent:         message,
		message:      message.Text,
		files:        message.Files,
		comments:     message.Comments,
		on:           on,
		focusedSpec:  message.FocusedSpec,
		focusedTask:  message.FocusedTask,
		store:        b.Store,
		threads:      chats,
		workspaces:   b.Folders(),
		places:       b.readySpecPlaces(ctx),
		pages:        b.Pages(),
		drawings:     b.Drawings().CopyFor(message.Thread),
		job:          b.jobAt(atwork.Piece{Kind: atwork.Chat, ID: message.Thread}),
		lands: func(ctx context.Context, folder string) shipchoice.Land {
			return b.LandsFromHere(ctx, folder, b.Record().ShippingFor(folder).Land)
		},
		project:      b.Store.Projects().Tell(project),
		notes:        b.tellOfNotes(project),
		takeNewSpecs: b.newSpecsTo(project),
		tasks:        b.tellOfTasks(ctx, message.Thread),
		board:        b.deskOf(message.Thread, conversation),
		stands:       b.heardNow(ctx, message.Thread),
	}
	prepare := b.prepareTurn
	if t.isNews() {
		prepare = b.prepareNews
	}
	if refused := prepare(ctx, &t); refused != nil {
		return refused
	}

	accepted = true
	// The turn outlives the request, whose context ends with the response.
	turnCtx := context.WithoutCancel(ctx)
	if !t.isNews() {
		// An agent writes the title too, and nobody waits for it: the next message can be sent as
		// soon as this one is answered.
		b.GoBackground("chat-title", func() { b.titleChat(turnCtx, t) })
	}
	b.GoBackground("agent-turn", func() {
		b.answerMessage(turnCtx, t)
		b.sending.Lock()
		b.freeComments(turnCtx) // those that it has not answered
		b.sending.Unlock()
		b.AnswerNextMessage()
	})
	return nil
}

// FindChatTask returns the id of the task that a chat is to be about, or the
// empty string when none is named.
func (b *Board) FindChatTask(ctx context.Context, named string) (string, *Refusal) {
	named = strings.TrimSpace(named)
	if named == "" {
		return "", nil
	}
	id, err := uuid.Parse(named)
	if err != nil {
		return "", &Refusal{Failure: FailInvalidID, Cause: err}
	}
	tasks := b.Store
	if _, ok := tasks.FindTask(ctx, id); !ok {
		return "", &Refusal{Failure: FailTaskNotFound}
	}
	return id.String(), nil
}

// prepareTurn checks that the chat takes the message, builds what the agent is
// asked and stores the message.
func (b *Board) prepareTurn(ctx context.Context, t *agentTurn) *Refusal {
	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("chat: read the stored session; the chat goes on without it", "thread", t.threadID, "err", err)
	}
	switch {
	case session.FocusedTask != "" && t.focusedSpec != "":
		return &Refusal{Failure: failChatAboutTask}
	case session.FocusedSpec != "" && t.focusedTask != "":
		return &Refusal{Failure: failChatAboutSpecs}
	}
	t.pinnedTask = cmp.Or(session.FocusedTask, t.focusedTask)
	t.steps = session.Steps
	if t.pinnedTask != "" {
		if refused := PromptRefusal(ctx, t.store, t.pinnedTask); refused != nil {
			return refused
		}
	}

	message := agentsession.Message{
		ID:          t.sent.ID,
		Role:        "user",
		Content:     t.message,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
		Files:       t.files,
		Comments:    t.comments,
	}
	t.specsBefore = agentsession.SnapshotSpecs(ctx, t.places)
	t.vagueBefore = make(map[spec.Place]spec.VagueTexts, len(t.places))
	for _, place := range t.places {
		t.vagueBefore[place] = spec.ReadVague(place)
	}
	notice, refused := b.buildPrompt(ctx, t)
	if refused != nil {
		return refused
	}
	if t.newSpec != nil {
		message.FocusedSpec, message.NewSpecs = t.newSpec.Path, []agentsession.NewSpec{*t.newSpec}
	}

	// The first message decides what the chat is about, also when the agent
	// fails to answer it.
	if session.FocusedTask == "" && session.FocusedSpec == "" && message.FocusedSpec+message.FocusedTask != "" {
		session.FocusedSpec, session.FocusedTask = message.FocusedSpec, message.FocusedTask
		if err := t.conversation.SaveSession(session); err != nil {
			return &Refusal{Failure: FailChatNotSaved, Cause: err}
		}
	}
	if err := t.conversation.AppendMessage(message); err != nil {
		return &Refusal{Failure: FailChatNotSaved, Cause: err}
	}
	if err := t.threads.Given(t.sent); err != nil {
		// One that waited is found in its chat by the next start. Of another one the chat says
		// nothing when the server ends before the reply is there.
		slog.Warn("chat: the message that the agent has is not listed as being answered", "thread", t.threadID, "err", err)
	}
	t.threads.Written(t.threadID)
	if notice != nil {
		t.append(*notice)
	}
	return nil
}

// buildPrompt turns the message into what the agent is asked. A command that
// names a new spec creates it, and the chat is about that spec from then on. The
// notice is for the chat, when the spec could not be listed.
func (a *App) buildPrompt(ctx context.Context, t *agentTurn) (notice *agentsession.Message, refused *Refusal) {
	t.prompt = t.message
	if expanded, ok := a.commandRegistry.Expand(t.message, t.whereIs(t.focusedSpec), t.places); ok {
		t.prompt = expanded
	}
	if strings.HasPrefix(strings.TrimSpace(t.prompt), "/spec-new") {
		if t.pinnedTask != "" {
			return nil, &Refusal{Failure: failChatAboutTask}
		}
		if notice, refused = t.createNamedSpec(); refused != nil {
			return nil, refused
		}
	} else if t.focusedSpec != "" && !strings.HasPrefix(strings.TrimSpace(t.message), "/") {
		// A command names the spec in its own words.
		t.prompt = specLine(t.whereIs(t.focusedSpec)) + t.prompt
	}

	t.prompt = t.conversation.Files().Tell(comments.Say(t.prompt, t.comments), t.files)
	if len(t.comments) > 0 {
		t.prompt += "\n\n" + comments.HowToAnswer
	}
	if steps := tellOfSteps(t.steps); steps != "" {
		t.prompt = steps + "\n\n" + t.prompt
	}
	t.prompt = t.board.tellNews() + t.prompt
	if t.pinnedTask == "" {
		t.prompt = agentsession.ArchivedSpecGuard(t.places, t.focusedSpec) + t.prompt
	}
	t.instructions = a.instructionsOf(ctx, t)
	return notice, nil
}

// instructionsOf returns what the agent has to know for a message beside the message.
func (a *App) instructionsOf(ctx context.Context, t *agentTurn) agentsession.Instructions {
	about := aboutTask(ctx, a.Runner.Prompts(), t.store, t.pinnedTask)
	if t.pinnedTask == "" {
		about = append(agentsession.AboutSpecs(a.Runner.Prompts(), t.places),
			agentsession.Instruction{About: "pages", Text: t.pages.Tell()},
			agentsession.Instruction{About: "drawings", Text: t.drawings.Tell()},
			t.board.aboutBoard(), t.board.rights(ctx))
	}
	return append(about,
		agentsession.AboutFolders(t.workspaces),
		agentsession.Instruction{About: "project", Text: t.project},
		agentsession.Instruction{About: "notes", Text: t.notes},
		agentsession.Instruction{About: "tasks", Text: t.tasks},
	)
}

// createNamedSpec creates the spec that the prompt asks for in its first line,
// so that the agent finds it.
func (t *agentTurn) createNamedSpec() (notice *agentsession.Message, refused *Refusal) {
	if len(t.workspaces) == 0 {
		return nil, &Refusal{Failure: FailNoWorkspace}
	}
	now := time.Now().UTC()
	rest, made, err := agentsession.CreateNamedSpec(t.prompt, t.places, now)
	switch {
	case err != nil && made.Path != "":
		note := agentsession.Note(agentsession.DirectiveProblem(made.Path, err), made.Path, "")
		notice = &note
	case errors.Is(err, agentsession.ErrSpecWithoutTitle):
		return nil, &Refusal{Failure: failChatSpecWithoutTitle}
	case errors.Is(err, spec.ErrNotWritten):
		return nil, &Refusal{Failure: failSpecNotSaved, Cause: err}
	case err != nil:
		return nil, &Refusal{Failure: failChatSpecCommand, Cause: err}
	}
	t.prompt = specLine(t.whereIs(made.Path)) + rest
	t.newSpec, t.focusedSpec = &made, made.Path
	return notice, nil
}

// whereIs returns the path at which the agent finds a spec. It works in the first folder,
// and an archived spec is not where its name says.
func (t agentTurn) whereIs(path string) string {
	f, found := spec.Find(t.places, path)
	if !found {
		return path
	}
	if rel, err := filepath.Rel(t.workspaces[0], f.Abs); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return f.Abs
}

func specLine(path string) string { return "[Focused spec: " + path + "]\n\n" }
