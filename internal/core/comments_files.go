// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// ReceiverKind is what kind of work a comment goes to.
//
//ts:export CommentReceiverKind
type ReceiverKind string

const (
	toTask ReceiverKind = "task"
	toChat ReceiverKind = "chat"
)

// CommentReceiver is who has a comment, or who gets it when it is sent. Without an ID, it is
// made then.
//
//ts:export CommentReceiver
type CommentReceiver struct {
	Kind ReceiverKind `json:"kind"`
	ID   string       `json:"id"`
	Name string       `json:"name"`
}

// onFiles returns the comments on files of the workspace, for the person who asks.
func (b *Board) onFiles(ctx context.Context) Discussion {
	folders, shared := b.Folders(), b.sharedComments(ctx)
	if shared.me == "" && b.host.SignIn().Offered {
		shared.repos = nil // they came with the last sign-in, and not for a browser that is signed out
	}
	names := RepositoryNames(folders)
	return Discussion{
		threads: shared, shared: shared.describe, folders: folders,
		name: func(folder string) string {
			if i := slices.Index(folders, folder); i >= 0 {
				return names[i]
			}
			return filepath.Base(folder)
		},
		text:     b.textOf,
		writer:   func(folder, path string, at comments.Lines) string { return b.writerOf(ctx, folder, path, at) },
		receiver: b.receiverOf(ctx),
	}
}

// textOf returns a file of the workspace as an editor shows it. What cannot be shown there has
// no lines to comment on. A team comments on what stands below the header of a spec, which is
// not the same for everybody.
func (b *Board) textOf(t comments.Thread) (text string, below int) {
	file, refused := b.fileOf(t)
	if refused != nil {
		return "", 0
	}
	info, err := os.Stat(file.Real)
	if err != nil || !info.Mode().IsRegular() || info.Size() > constants.ExplorerMaxFileSize {
		return "", 0
	}
	data, err := wholefile.Read(file.Real)
	if err != nil {
		return "", 0
	}
	text = strings.ReplaceAll(string(data), "\r\n", "\n")
	if t.Shared == "" {
		return text, 0
	}
	return bodyOf(text, t.Path)
}

// fileOf returns the file that a thread is on. That of a spec is elsewhere when it is archived,
// or kept in the app.
func (b *Board) fileOf(t comments.Thread) (ExplorerPath, *Refusal) {
	if spec.Is(t.Path) {
		if f, found := b.findSpec(t.Folder, t.Path); found {
			return pathOfSpecFile(f)
		}
	}
	return b.FindPath(filepath.Join(t.Folder, filepath.FromSlash(t.Path)), t.Folder)
}

// writerOf returns the task that wrote lines of a file, or nothing. A spec is written in chats.
func (b *Board) writerOf(ctx context.Context, folder, path string, at comments.Lines) string {
	if spec.Is(path) {
		return ""
	}
	writer, ok := shipping.WriterOf(ctx, b.place, folder, path, at.From, at.To, WorkOfTasks(b.Store.ListTasks(ctx, true)))
	if !ok {
		return ""
	}
	return writer.ID.String()
}

// receiverOf says to whom a comment goes: one on a spec to the chat about it, and one on any
// other file to the task that has worked on it. Without one it goes to a new one.
func (b *Board) receiverOf(ctx context.Context) func(comments.Thread) CommentReceiver {
	chats := sync.OnceValue(b.chatsBySpec)
	return func(t comments.Thread) CommentReceiver {
		if spec.Is(t.Path) {
			about := func(c specChat) bool { return c.ID == t.Chat }
			if !slices.ContainsFunc(chats(), about) {
				about = func(c specChat) bool { return c.spec == t.Path }
			}
			if i := slices.IndexFunc(chats(), about); i >= 0 {
				return CommentReceiver{Kind: toChat, ID: chats()[i].ID, Name: chats()[i].Name}
			}
			return CommentReceiver{Kind: toChat}
		}
		for _, id := range []string{t.Task, t.Writer} {
			if task, ok := b.goesOn(ctx, id); ok {
				return CommentReceiver{Kind: toTask, ID: id, Name: task.Label()}
			}
		}
		return CommentReceiver{Kind: toTask}
	}
}

// goesOn returns a task if the person can still give it something to do.
func (b *Board) goesOn(ctx context.Context, id string) (store.TaskRecord, bool) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return store.TaskRecord{}, false // there is none
	}
	task, ok := b.Store.FindTask(ctx, parsed)
	return task, ok && task.DeletedAt == nil && !task.Archived && task.Status != store.TaskStatusCancelled
}

type specChat struct {
	agentsession.SessionMeta
	spec string
}

// chatsBySpec returns the chats in use that are about specs, the one used last first.
func (b *Board) chatsBySpec() []specChat {
	chats := b.Chats.Sessions()
	if chats == nil {
		return nil
	}
	var about []specChat
	for _, meta := range chats.List(false) {
		conversation, err := chats.Store(meta.ID)
		if err != nil {
			continue // it was removed just now
		}
		if session, err := conversation.LoadSession(); err == nil && session.FocusedSpec != "" {
			about = append(about, specChat{meta, session.FocusedSpec})
		}
	}
	slices.SortStableFunc(about, func(a, b specChat) int { return b.Updated.Compare(a.Updated) })
	return about
}

// freeComments makes the comments open again whose agent is lost: the task is gone or
// cancelled, or the chat neither answers now nor has the message wait. The caller holds
// sending: between two steps of it, a comment looks as if it was lost.
func (b *Board) freeComments(ctx context.Context) {
	err := b.Store.Comments().Free(func(t comments.Thread) bool {
		if id, err := uuid.Parse(t.Task); err == nil {
			task, err := b.Store.GetTask(ctx, id)
			return err != nil || task.Status == store.TaskStatusCancelled
		}
		chats := b.Chats.Sessions()
		return chats == nil || b.Chats.BusyThreadID() != t.Chat && !slices.ContainsFunc(chats.Waiting(t.Chat), func(o agentsession.Outgoing) bool {
			return slices.ContainsFunc(o.Comments, func(a comments.Asked) bool { return a.Thread == t.ID })
		})
	})
	if err != nil {
		logger.Core.WarnContext(ctx, "comments of an agent that is lost are still with it", "error", err)
	}
}

// CommentsOnFiles returns the comments on files of the workspace. Those whose agent is lost are
// open again.
func (b *Board) CommentsOnFiles(ctx context.Context) Discussion {
	b.sending.Lock()
	b.freeComments(ctx)
	b.sending.Unlock()
	return b.onFiles(ctx)
}

// CommentsToSend are the threads whose comments go to their agents.
type CommentsToSend struct {
	Threads []string `json:"threads"`
	New     bool     `json:"new"`              // to a new chat or task, whoever has worked on it
	Project string   `json:"project,omitzero"` // of the task that is made for those on code; the first one when it is left out
}

// GiveComments gives comments on files to their agents.
func (b *Board) GiveComments(ctx context.Context, send *CommentsToSend) *Refusal {
	if refused := b.CheckProject(send.Project); refused != nil {
		return refused
	}
	b.sending.Lock()
	defer b.sending.Unlock()
	b.freeComments(ctx)
	d := b.onFiles(ctx)
	open, err := d.open(send.Threads)
	if err != nil {
		return &Refusal{Failure: FailCommentsNotRead, Cause: err}
	}
	if len(open) == 0 {
		return &Refusal{Failure: failCommentSent} // from another window
	}
	follow := make([]comments.Thread, len(open))
	for i, t := range open {
		follow[i] = t.Thread
	}
	if err := b.Store.Comments().Follow(follow); err != nil {
		return &Refusal{Failure: failCommentNotSaved, Cause: err}
	}
	for _, p := range parcels(open, d.receiver, send.New) {
		if refused := b.handOver(ctx, p, send.Project); refused != nil {
			return refused
		}
	}
	return nil
}

// A parcel is the comments that go to one agent.
type parcel struct {
	to       CommentReceiver
	about    string // the spec, for a chat
	comments []comments.Placed
}

func parcels(open []comments.Placed, receiver func(comments.Thread) CommentReceiver, afresh bool) (all []parcel) {
	for _, t := range open {
		p := parcel{to: receiver(t.Thread)}
		if afresh {
			p.to = CommentReceiver{Kind: p.to.Kind}
		}
		if p.to.Kind == toChat {
			p.about = t.Path
		}
		i := slices.IndexFunc(all, func(other parcel) bool { return other.to == p.to && other.about == p.about })
		if i < 0 {
			i, all = len(all), append(all, p)
		}
		all[i].comments = append(all[i].comments, t)
	}
	return all
}

// handOver gives comments to their agent, which goes to work on them. Nothing of it depends on
// the browser that asks. A task that is made for comments on code
// belongs to the project, and a chat to the one of its spec.
func (b *Board) handOver(ctx context.Context, p parcel, project string) *Refusal {
	ctx = context.WithoutCancel(ctx)
	switch {
	case p.to.Kind == toChat:
		return b.tellChat(ctx, p)
	case p.to.ID == "":
		return b.makeTaskOf(ctx, p.comments, project)
	default:
		return b.tellTask(ctx, uuid.MustParse(p.to.ID), p.comments)
	}
}

func (b *Board) tellTask(ctx context.Context, id uuid.UUID, about []comments.Placed) *Refusal {
	_, err := b.Work.Tell(ctx, id, work.Word{From: store.Sender{Kind: store.FromPerson}, On: about})
	return WorkRefusal(err, failTaskReadsNothing)
}

// makeTaskOf makes a task of comments, and starts it when there is room for one more.
func (b *Board) makeTaskOf(ctx context.Context, about []comments.Placed, project string) *Refusal {
	asked, on := comments.Ask(about, 1), b.Store.Comments()
	opts := store.TaskCreateOptions{
		ID: uuid.New(), Title: titleOf(about), Comments: asked, Project: project, CreatedBy: PersonIn(ctx),
		Prompt: comments.Say("Do what these comments on the code ask for.", asked),
	}
	if err := on.Give(asked, opts.ID.String(), ""); err != nil {
		return &Refusal{Failure: failCommentNotSaved, Cause: err}
	}
	task, err := b.MakeTask(ctx, store.TriggerUser, work.Start, opts)
	if task == nil {
		err = errors.Join(err, on.TakeBack(asked))
	}
	return WorkRefusal(err, failTaskStatus)
}

// titleOf names a task after what the comments are on.
func titleOf(about []comments.Placed) string {
	files := map[string]bool{}
	for _, t := range about {
		files[t.Folder+"/"+t.Path] = true
	}
	if len(files) == 1 {
		return "Comments on " + path.Base(about[0].Path)
	}
	return fmt.Sprintf("Comments on %d files", len(files))
}

// tellChat has the agent of a chat work on a spec, in a new chat when there is none.
func (b *Board) tellChat(ctx context.Context, p parcel) *Refusal {
	chats := b.Chats.Sessions()
	if chats == nil {
		return &Refusal{Failure: FailChatsNotOpened, Cause: b.Chats.SessionsError()}
	}
	chat := p.to.ID
	if chat == "" {
		name, in := b.aboutSpec(p.about)
		made, err := chats.Create(name, in, agentsession.ResumeInfo{FocusedSpec: p.about})
		if err != nil {
			return &Refusal{Failure: FailChatNotSaved, Cause: err}
		}
		chat = made.ID
	}
	asked, err := chats.Asked(chat)
	if err != nil {
		return ChatRefusal(err)
	}
	message, on := agentsession.NewOutgoing(chat, ""), b.Store.Comments()
	message.FocusedSpec, message.Sender = p.about, senderOf(ctx)
	message.Comments = comments.Ask(p.comments, comments.Next(asked))
	if err := on.Give(message.Comments, "", chat); err != nil {
		return &Refusal{Failure: failCommentNotSaved, Cause: err}
	}
	_, refused := b.sendOrWait(ctx, chats, message)
	if refused != nil {
		refused.Cause = errors.Join(refused.Cause, on.TakeBack(message.Comments))
		if p.to.ID == "" {
			refused.Cause = errors.Join(refused.Cause, chats.Archive(chat), chats.Delete(chat))
		}
	}
	return refused
}

// aboutSpec returns what a spec is called and its project.
func (b *Board) aboutSpec(at string) (name, project string) {
	file, found := spec.Find(b.SpecPlaces(), at)
	if found {
		project = b.projectOfSpec(file.Folder, file.Path)
		if s, err := file.Read(); err == nil && s.Title != "" {
			return s.Title, project
		}
	}
	return strings.TrimSuffix(path.Base(at), path.Ext(at)), project
}
