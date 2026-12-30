// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failChatMessageEmpty = newFailure(http.StatusBadRequest, "chat_message_empty",
		"Enter a message.")
	failChatTwoSubjects = newFailure(http.StatusUnprocessableEntity, "chat_two_subjects",
		"Choose either a spec or a task as the context.")
	failChatModel = newFailure(http.StatusBadRequest, "chat_model_unusable",
		"The model of this chat is not connected. Connect it in Settings › Models.")
	failChatAboutTask = newFailure(http.StatusConflict, "chat_about_task",
		"This chat is about a task. Start a new chat to work on specs.")
	failChatAboutSpecs = newFailure(http.StatusConflict, "chat_about_specs",
		"This chat is about specs. Start a new chat to work on a task.")
	failChatCommandOnSpec = newFailure(http.StatusUnprocessableEntity, "chat_command_on_spec",
		"This command needs a spec. Attach one, or create one with /create.")
	failChatSpecWithoutTitle = newFailure(http.StatusBadRequest, "chat_spec_without_title",
		"Write what the spec is about after the command.")
	failChatSpecCommand = newFailure(http.StatusBadRequest, "chat_spec_command_invalid",
		"The spec could not be created. Check its path, status and effort.")
)

type sendMessageRequest struct {
	Message     string `json:"message"`
	FocusedSpec string `json:"focused_spec,omitzero"` // what the message is about,
	FocusedTask string `json:"focused_task,omitzero"` // at most one of the two
	Thread      string `json:"thread"`                // else ?thread=, else the active chat
	Model       string `json:"model,omitzero"`        // else the one of the settings
	// Files are the ones that go with it and wait in the workspace, see KeepFile.
	Files []uuid.UUID `json:"files"`
}

// SendAgentMessage hands a message to the agent and answers 202. The reply is
// written in the background, see StreamAgentMessages. While the agent answers
// another message of the chat, this one waits for its turn.
func (b *Board) SendAgentMessage(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[sendMessageRequest](w, r)
	if !ok {
		return
	}
	id := cmp.Or(strings.TrimSpace(req.Thread), b.threadIDFromRequest(r))
	if b.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	message, refused := b.checkMessage(r.Context(), chats, id, req)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	outcome, refused := b.sendWithFiles(r.Context(), chats, message, req.Files)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusAccepted, chatOutcomeResponse{Status: outcome})
}

// checkMessage refuses what no chat could answer, now or later.
func (b *Board) checkMessage(ctx context.Context, chats *agentsession.Manager, id string, req *sendMessageRequest) (agentsession.Outgoing, *refusal) {
	switch {
	case strings.TrimSpace(req.Message) == "" && len(req.Files) == 0:
		return agentsession.Outgoing{}, &refusal{failure: failChatMessageEmpty}
	case req.FocusedSpec != "" && req.FocusedTask != "":
		return agentsession.Outgoing{}, &refusal{failure: failChatTwoSubjects}
	}
	message := agentsession.NewOutgoing(id, req.Message)
	message.Model = strings.TrimSpace(req.Model)
	if _, refused := b.answersOn(message); refused != nil {
		return agentsession.Outgoing{}, refused
	}
	task, refused := b.findChatTask(ctx, req.FocusedTask)
	if refused != nil {
		return agentsession.Outgoing{}, refused
	}
	if _, err := chats.Meta(id); err != nil {
		return agentsession.Outgoing{}, chatRefusal(err)
	}
	if command, _, is := b.commandRegistry.In(req.Message); is && command.OnSpec && req.FocusedSpec == "" {
		if _, pinned := b.taskOfChat(id); pinned || task != "" {
			return agentsession.Outgoing{}, &refusal{failure: failChatAboutTask}
		}
		return agentsession.Outgoing{}, &refusal{failure: failChatCommandOnSpec}
	}
	message.FocusedSpec, message.FocusedTask = req.FocusedSpec, task
	message.Sender = senderOf(ctx)
	return message, nil
}

// answersOn returns what the agent that answers a message runs on. Without a choice it
// starts whether or not anything is ready: what is missing then stands in its answer. A
// command that needs no agent runs on nothing.
func (b *Board) answersOn(message agentsession.Outgoing) (harness.Pick, *refusal) {
	if b.commandRegistry.ByServer(message.Text) {
		return harness.Pick{}, nil
	}
	chosen := message.Choice
	on, err := b.runner.Computer(b.Folders()...).For(chosen, harness.Need{Works: true, Turns: true})
	if err != nil && !chosen.IsZero() {
		return on, &refusal{failure: failChatModel, cause: err}
	}
	return on, nil
}

// sendWithFiles sends a message whose files are in the folder of its chat by then. A
// refused one leaves none there.
func (b *Board) sendWithFiles(ctx context.Context, chats *agentsession.Manager, message agentsession.Outgoing, ids []uuid.UUID) (chatOutcome, *refusal) {
	files, refused := b.chosenFiles(ids, "", nil)
	if refused != nil {
		return "", refused
	}
	conversation, err := chats.Store(message.Thread)
	if err != nil {
		return "", chatRefusal(err)
	}
	if message.Files, err = conversation.Files().Add(files); err != nil {
		return "", &refusal{failure: failGivenFileNotKept, cause: err}
	}
	outcome, refused := b.sendOrWait(ctx, chats, message)
	if refused != nil {
		if err := conversation.Files().Remove(message.Files); err != nil {
			slog.Warn("chat: files of a refused message are still there", "thread", message.Thread, "err", err)
		}
	}
	return outcome, refused
}

// sendOrWait has the agent answer a message at once or, when it answers another one of the
// chat or others wait there, after those.
func (b *Board) sendOrWait(ctx context.Context, chats *agentsession.Manager, message agentsession.Outgoing) (chatOutcome, *refusal) {
	b.agentSession.Start()
	if len(chats.Waiting(message.Thread)) == 0 {
		if turn, free := b.agentSession.Begin(message.Thread); free {
			refused := b.startTurn(ctx, chats, turn, message)
			if refused != nil {
				turn.End()
				b.answerNext() // one may have come while this was looked at
			}
			return chatAccepted, refused
		}
	}
	if err := chats.Wait(message); err != nil {
		return "", chatRefusal(err)
	}
	b.answerNext() // the chat may have become free just before
	return chatWaits, nil
}

// answerNext has the agent answer, in every chat where it is free, the message that has
// waited longest there. Whoever has ended a turn calls it, and whoever has made a message
// one that can be answered.
func (b *Board) answerNext() {
	chats := b.agentSession.Sessions()
	if chats == nil {
		return
	}
	for _, chat := range chats.Due() {
		b.answerNextIn(chats, chat)
	}
}

// answerNextIn has the agent answer the next message of a chat. It does nothing while the
// agent answers there or is stopped.
//
//nolint:contextcheck // it answers a message that somebody else may have written
func (b *Board) answerNextIn(chats *agentsession.Manager, chat string) {
	for b.agentSession.IsRunning() {
		next, waits := chats.Next(chat)
		if !waits {
			return
		}
		turn, free := b.agentSession.Begin(chat)
		if !free {
			return // who has the chat comes here when it is free again
		}
		if !chats.Give(next.ID) {
			turn.End()
			continue // it was taken back, so it is the turn of the one behind it
		}
		refused := b.startTurn(contextOf(next.Sender), chats, turn, next)
		if refused == nil {
			return
		}
		slog.Warn("chat: a message that waited cannot be answered", "thread", chat, "reason", refused.failure.Code(), "err", refused.cause)
		err := chats.Refuse(next.ID, refused.failure.Message())
		turn.End()
		if err != nil {
			slog.Error("chat: store why a message was refused", "thread", chat, "err", err)
			return // it would be tried again at once
		}
	}
}

// answerWaiting has the agent go on with the messages that waited when the
// workspace was closed or the server stopped.
func (b *Board) answerWaiting() {
	chats := b.agentSession.Sessions()
	if chats == nil {
		return
	}
	if len(chats.Due()) > 0 {
		b.agentSession.Start()
		b.goBackground("waiting-messages", b.answerNext) // nobody waits for them to open the workspace
	}
}

// senderOf and contextOf keep who sent a message while it waits, so that it is
// answered with their rights and in their name.
func senderOf(ctx context.Context) agentsession.Sender {
	who, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return agentsession.Sender{}
	}
	return agentsession.Sender{Sub: who.Sub, Org: who.OrgID, Type: string(actorTypeFor(who))}
}

func contextOf(s agentsession.Sender) context.Context {
	ctx := context.Background()
	if s == (agentsession.Sender{}) {
		return ctx
	}
	return auth.WithIdentity(ctx, &auth.Identity{Sub: s.Sub, OrgID: s.Org, Service: s.Type == string(store.ActorService)})
}

// TakeChatMessageBack removes a message that waits.
func (b *Board) TakeChatMessageBack(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	chat := r.PathValue("id")
	if b.chatHidden(r, chat) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	taken, err := chats.TakeBack(chat, r.PathValue("message"))
	if err == nil {
		err = b.store.Comments().TakeBack(taken.Comments)
	}
	if err != nil {
		chatRefusal(err).answer(w, r)
		return
	}
	b.answerNext() // it may have held back those behind it
	reply.JSON(w, http.StatusOK, chatOutcomeResponse{Status: chatTakenBack})
}

// startTurn stores the message in its chat and has the agent answer it in the
// background. Nothing is stored when it returns a refusal, and the caller still has the turn.
func (b *Board) startTurn(ctx context.Context, chats *agentsession.Manager, turn *agentsession.Turn, message agentsession.Outgoing) *refusal {
	// The chat may have become one about the task of another person while the
	// message waited.
	if b.chatHiddenFrom(ctx, message.Thread) {
		return &refusal{failure: failChatNotFound}
	}
	conversation, err := chats.Store(message.Thread)
	if err != nil {
		return chatRefusal(err)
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
		store:        b.store,
		threads:      chats,
		workspaces:   b.Folders(),
		places:       b.readySpecPlaces(ctx),
		pages:        b.pages(),
		drawings:     b.drawings().CopyFor(message.Thread),
		usageKey:     b.key,
		lands: func(ctx context.Context, folder string) shipchoice.Land {
			return b.landsFromHere(ctx, folder, b.record().ShippingFor(folder).Land)
		},
		project:      b.store.Projects().Tell(project),
		notes:        b.tellOfNotes(project),
		takeNewSpecs: b.newSpecsTo(project),
		tasks:        b.tellOfTasks(ctx, message.Thread),
	}
	t.writes = turn.Writes(ctx, b.writtenBy(t))
	if refused := b.prepareTurn(ctx, &t); refused != nil {
		t.writes.Done()
		return refused
	}

	// The turn outlives the request, whose context ends with the response.
	turnCtx := context.WithoutCancel(ctx)
	// An agent writes the title too, and nobody waits for it: the next message can be sent as
	// soon as this one is answered.
	b.goBackground("chat-title", func() { b.titleChat(turnCtx, t) })
	b.goBackground("agent-turn", func() {
		b.answerMessage(turnCtx, t)
		b.sending.Lock()
		b.freeComments(turnCtx) // those that it has not answered
		b.sending.Unlock()
		b.answerNext()
	})
	return nil
}

// writtenBy returns the places in which the agent of a turn writes specs. It has none for a
// command that no agent carries out, and in a chat about a task, where it only reads.
func (b *Board) writtenBy(t agentTurn) []spec.Place {
	if _, pinned := b.taskOfChat(t.threadID); pinned || t.focusedTask != "" || b.commandRegistry.ByServer(t.message) {
		return nil
	}
	return t.places
}

// findChatTask returns the id of the task that a chat is to be about, or the
// empty string when none is named.
func (b *Board) findChatTask(ctx context.Context, named string) (string, *refusal) {
	named = strings.TrimSpace(named)
	if named == "" {
		return "", nil
	}
	id, err := uuid.Parse(named)
	if err != nil {
		return "", &refusal{failure: failInvalidID, cause: err}
	}
	tasks := b.store
	if _, ok := tasks.FindTask(ctx, principalFrom(ctx), id); !ok {
		return "", &refusal{failure: failTaskNotFound}
	}
	return id.String(), nil
}

// prepareTurn checks that the chat takes the message, builds what the agent is
// asked and stores the message.
func (b *Board) prepareTurn(ctx context.Context, t *agentTurn) *refusal {
	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("chat: read the stored session; the chat goes on without it", "thread", t.threadID, "err", err)
	}
	switch {
	case session.FocusedTask != "" && t.focusedSpec != "":
		return &refusal{failure: failChatAboutTask}
	case session.FocusedSpec != "" && t.focusedTask != "":
		return &refusal{failure: failChatAboutSpecs}
	}
	t.pinnedTask = cmp.Or(session.FocusedTask, t.focusedTask)
	t.steps = session.Steps
	if t.pinnedTask != "" {
		if refused := promptRefusal(ctx, t.store, t.pinnedTask); refused != nil {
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
			return &refusal{failure: failChatNotSaved, cause: err}
		}
	}
	if err := t.conversation.AppendMessage(message); err != nil {
		return &refusal{failure: failChatNotSaved, cause: err}
	}
	if err := t.threads.Given(t.sent); err != nil {
		// One that waited is found in its chat by the next start. Of another one the chat says
		// nothing when the server ends before the reply is there.
		slog.Warn("chat: the message that the agent has is not listed as being answered", "thread", t.threadID, "err", err)
	}
	t.threads.Touch(t.threadID)
	if notice != nil {
		t.append(*notice)
	}
	return nil
}

// buildPrompt turns the message into what the agent is asked. A command that
// names a new spec creates it, and the chat is about that spec from then on. The
// notice is for the chat, when the spec could not be listed.
func (h *Handler) buildPrompt(ctx context.Context, t *agentTurn) (notice *agentsession.Message, refused *refusal) {
	t.prompt = t.message
	if expanded, ok := h.commandRegistry.Expand(t.message, t.whereIs(t.focusedSpec), t.places); ok {
		t.prompt = expanded
	}
	if strings.HasPrefix(strings.TrimSpace(t.prompt), "/spec-new") {
		if t.pinnedTask != "" {
			return nil, &refusal{failure: failChatAboutTask}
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
	if t.pinnedTask == "" {
		t.prompt = agentsession.ArchivedSpecGuard(t.places, t.focusedSpec) + t.prompt
	}
	t.instructions = h.instructionsOf(ctx, t)
	return notice, nil
}

// instructionsOf returns what the agent has to know for a message beside the message.
func (h *Handler) instructionsOf(ctx context.Context, t *agentTurn) agentsession.Instructions {
	about := aboutTask(ctx, h.runner.Prompts(), t.store, t.pinnedTask)
	if t.pinnedTask == "" {
		about = append(agentsession.AboutSpecs(h.runner.Prompts(), t.places),
			agentsession.Instruction{About: "pages", Text: t.pages.Tell()},
			agentsession.Instruction{About: "drawings", Text: t.drawings.Tell()})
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
func (t *agentTurn) createNamedSpec() (notice *agentsession.Message, refused *refusal) {
	if len(t.workspaces) == 0 {
		return nil, &refusal{failure: failNoWorkspace}
	}
	now := time.Now().UTC()
	rest, made, err := agentsession.CreateNamedSpec(t.prompt, t.places, now)
	switch {
	case err != nil && made.Path != "":
		note := agentsession.Note(agentsession.DirectiveProblem(made.Path, err), made.Path, "")
		notice = &note
	case errors.Is(err, agentsession.ErrSpecWithoutTitle):
		return nil, &refusal{failure: failChatSpecWithoutTitle}
	case errors.Is(err, spec.ErrNotWritten):
		return nil, &refusal{failure: failSpecNotSaved, cause: err}
	case err != nil:
		return nil, &refusal{failure: failChatSpecCommand, cause: err}
	}
	t.writes.Made(made)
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
