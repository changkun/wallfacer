// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failCommentEmpty = newFailure(http.StatusBadRequest, "comment_empty",
		"Enter a comment.")
	failCommentFolder = newFailure(http.StatusConflict, "comment_folder_gone",
		"The repository of this file no longer exists. Reload the page.")
	failCommentNotFound = newFailure(http.StatusNotFound, "comment_not_found",
		"This comment no longer exists. Reload the page.")
	failCommentSent = newFailure(http.StatusConflict, "comment_sent",
		"This comment was already sent to an agent. Reply to it instead.")
	failCommentShared = newFailure(http.StatusConflict, "comment_shared",
		"This comment is already shared. Reply to it instead.")
	failCommentTooLong = newFailure(http.StatusBadRequest, "comment_too_long",
		"A comment can have up to 20,000 characters.")
	failCommentLines = newFailure(http.StatusBadRequest, "comment_lines_too_long",
		"The selection is too long to share with your team. Choose fewer lines.")
	failCommentThreadFull = newFailure(http.StatusConflict, "comment_thread_full",
		"This thread is full. Start another one on the same lines.")
	failCommentsNotRead = newFailure(http.StatusInternalServerError, "comments_not_read",
		"The comments could not be loaded.")
	failCommentNotSaved = newFailure(http.StatusInternalServerError, "comment_not_saved",
		"The comment could not be saved.")
	failCommentsUnavailable = newFailure(http.StatusServiceUnavailable, "comments_unavailable",
		"No connection to the team server.")
	failCommentNotSent = newFailure(http.StatusBadGateway, "comment_not_sent",
		"The comment could not be sent to your team. Try again in a moment.")
	failCommentNotConfirmed = newFailure(http.StatusGatewayTimeout, "comment_not_confirmed",
		"The team server did not confirm the comment. Check whether it arrived before sending it again.")
)

// failComment answers a request that changes a comment.
func failComment(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, comments.ErrNotFound):
		fail(w, r, failCommentNotFound, nil)
	case errors.Is(err, comments.ErrSent):
		fail(w, r, failCommentSent, nil)
	case errors.Is(err, errShared):
		fail(w, r, failCommentShared, nil)
	case errors.Is(err, speccomment.ErrTextTooLong):
		fail(w, r, failCommentTooLong, nil)
	case errors.Is(err, speccomment.ErrLinesTooLong):
		fail(w, r, failCommentLines, nil)
	case errors.Is(err, speccomment.ErrThreadFull):
		fail(w, r, failCommentThreadFull, nil)
	case errors.Is(err, ErrCoordinatorUnavailable):
		fail(w, r, failCommentsUnavailable, err)
	case errors.Is(err, errNotConfirmed):
		fail(w, r, failCommentNotConfirmed, err)
	case errors.Is(err, errNotTold):
		fail(w, r, failCommentNotSent, err)
	default:
		fail(w, r, failCommentNotSaved, err)
	}
}

// commentThread is a thread as people see it.
//
//ts:export CommentThread
type commentThread struct {
	ID string `json:"id"`
	// Folder is the name of the repository when there are several.
	Folder  string `json:"folder"`
	Path    string `json:"path"`
	Removed bool   `json:"removed,omitzero"` // the lines are in the file as it was
	// From and To are its lines, or 0 when they are not there any more. Lines is what they
	// say, or said then.
	From  int                `json:"from"`
	To    int                `json:"to"`
	Lines string             `json:"lines"`
	State comments.State     `json:"state"`
	Said  []comments.Comment `json:"said"` // the first one first
	// Sent is how many of them an agent was given. The others can still be changed.
	Sent int `json:"sent"`
	// Receiver is who has the comment, or gets it when it is sent. There is none for the
	// changes of a task.
	Receiver *commentReceiver `json:"receiver,omitzero"`
	// Task is the one that was given the comment last, or empty. What its agent did about a
	// comment on a file of the workspace is in that file once the task is merged. It is not set
	// for the changes of a task.
	Task string `json:"task,omitzero"`
	// Shared is set when a team has the comment. The others are only on this computer.
	Shared bool `json:"shared,omitzero"`
}

//ts:export CommentList
type commentList struct {
	Threads []commentThread `json:"threads"`
	// People are who of a team wrote them, by their ID, as far as the server knows a name.
	People map[string]speccomment.Person `json:"people,omitempty"`
	// Unreadable are the repositories whose host does not let the person read them. What a team
	// says there is not here.
	Unreadable []string `json:"unreadable,omitempty"`
}

// A discussion is the threads on one set of files, such as the changes of a task.
type discussion struct {
	threads
	// text returns a file as people see it, or nothing when it is gone. A thread can be only on
	// what stands below its first lines.
	text func(comments.Thread) (text string, below int)
	// folders are all repositories. Of a single one, nobody need say which it is.
	folders []string
	// name is how a person and an agent call a repository. Nil means by what it is in folders.
	name func(folder string) string
	// writer returns the task that wrote lines, and receiver says who gets a comment. Both are
	// nil for the changes of a task, whose agent gets them all.
	writer   func(folder, path string, at comments.Lines) string
	receiver func(comments.Thread) commentReceiver
	// shared adds what is known of a team. Nil means that nobody shares these.
	shared func(*commentList)
}

// threads are where comments are kept.
type threads interface {
	Threads() ([]comments.Thread, error)
	Begin(on comments.Thread, text string) (comments.Thread, error)
	Say(thread, text string) (comments.Thread, error)
	Rewrite(thread, comment, text string) (comments.Thread, error)
	Remove(thread, comment string) error
	Resolve(thread string, done bool) (comments.Thread, error)
}

// placed returns the threads with where they are.
func (d discussion) placed() ([]comments.Placed, error) {
	threads, err := d.Threads()
	placed := make([]comments.Placed, len(threads))
	for i, t := range threads {
		text, below := d.text(t)
		placed[i] = comments.Place(t, text).Below(below)
	}
	return placed, err
}

// answer tells the page all threads as they are now, after each change to one of them.
func (d discussion) answer(w http.ResponseWriter, r *http.Request) {
	placed, err := d.placed()
	if err != nil {
		fail(w, r, failCommentsNotRead, err)
		return
	}
	list := commentList{Threads: make([]commentThread, len(placed))}
	for i, t := range placed {
		if len(d.folders) == 1 {
			t.Folder = ""
		}
		list.Threads[i] = commentThread{
			ID: t.ID, Folder: t.Folder, Path: t.Path, Removed: t.Removed, From: t.At.From, To: t.At.To, Lines: t.Now,
			State: t.State(), Said: t.Said, Sent: t.Had(), Shared: t.Shared != "",
		}
		if d.receiver != nil {
			list.Threads[i].Receiver, list.Threads[i].Task = new(d.receiver(t.Thread)), t.Task
		}
	}
	if d.shared != nil {
		d.shared(&list)
	}
	reply.JSON(w, http.StatusOK, list)
}

// begin stores a comment on lines that somebody sees. An agent can have changed them since, and
// the comment then is about what was seen.
func (d discussion) begin(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder  string `json:"folder"` // may be left out when there is one
		Path    string `json:"path"`
		Removed bool   `json:"removed"`
		From    int    `json:"from"`
		To      int    `json:"to"`
		Lines   string `json:"lines"` // what they say on the screen
		Text    string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		fail(w, r, failCommentEmpty, nil)
		return
	}
	if req.Folder == "" && len(d.folders) == 1 {
		req.Folder = d.folders[0]
	}
	if !slices.Contains(d.folders, req.Folder) {
		fail(w, r, failCommentFolder, nil)
		return
	}
	if !filepath.IsLocal(req.Path) {
		fail(w, r, failFileOutside, nil)
		return
	}
	thread := comments.Thread{
		Folder: req.Folder, Path: spec.LogicalPath(req.Path), Removed: req.Removed, Anchor: comments.AnchorOfSeen(req.Lines, req.From),
	}
	text, _ := d.text(thread)
	if at := (comments.Lines{From: req.From, To: req.To}); comments.Says(text, at, req.Lines) {
		thread.Anchor = comments.AnchorOf(text, at, hasHeadings(req.Path))
		if d.writer != nil {
			thread.Writer = d.writer(req.Folder, req.Path, at)
		}
	}
	if _, err := d.Begin(thread, req.Text); err != nil {
		failComment(w, r, err)
		return
	}
	d.answer(w, r)
}

func hasHeadings(path string) bool { return strings.EqualFold(filepath.Ext(path), ".md") }

// say adds what a person says to a thread.
func (d discussion) say(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Text string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		fail(w, r, failCommentEmpty, nil)
		return
	}
	if _, err := d.Say(r.PathValue("thread"), req.Text); err != nil {
		failComment(w, r, err)
		return
	}
	d.answer(w, r)
}

// change resolves a thread or opens it again, or gives a comment that no agent has another
// text. Without a text, the comment goes away.
func (d discussion) change(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Resolved *bool  `json:"resolved"`
		Comment  string `json:"comment,omitzero"` // the one to change, unless resolved is given
		Text     string `json:"text,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	var err error
	switch thread := r.PathValue("thread"); {
	case req.Resolved != nil:
		_, err = d.Resolve(thread, *req.Resolved)
	case strings.TrimSpace(req.Text) == "":
		err = d.Remove(thread, req.Comment)
	default:
		_, err = d.Rewrite(thread, req.Comment, req.Text)
	}
	if err != nil {
		failComment(w, r, err)
		return
	}
	d.answer(w, r)
}

// open returns those of the threads that have something for an agent to read, as it is told of
// them.
func (d discussion) open(ids []string) ([]comments.Placed, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placed, err := d.placed()
	if err != nil {
		return nil, err
	}
	var open []comments.Placed
	for _, t := range placed {
		if !slices.Contains(ids, t.ID) || t.State() != comments.Open {
			continue
		}
		if len(d.folders) == 1 {
			t.Folder = ""
		} else if d.name != nil {
			t.Folder = d.name(t.Folder)
		}
		open = append(open, t)
	}
	return open, nil
}

// onChanges returns the comments on what a task has changed. The files are what the page of
// the changes shows of them. They are read when the first comment needs one.
func (b *Board) onChanges(ctx context.Context, task *store.Task) discussion {
	d := discussion{threads: b.store.CommentsOn(task.ID)}
	for folder := range task.WorktreePaths {
		d.folders = append(d.folders, filepath.Base(folder))
	}
	changed := sync.OnceValue(func() map[string][]gitpatch.File {
		_, patches, err := readPatches(ctx, b.store, task)
		if err != nil {
			logger.Handler.WarnContext(ctx, "the comments on the changes of a task have no place", "task", task.ID, "error", err)
		}
		files := map[string][]gitpatch.File{}
		for _, p := range patches {
			name := filepath.Base(p.workspace)
			files[name] = append(files[name], gitpatch.Files(p.diff)...)
		}
		return files
	})
	d.text = func(t comments.Thread) (string, int) {
		files := changed()[t.Folder]
		i := slices.IndexFunc(files, func(f gitpatch.File) bool { return f.Path == t.Path })
		if i < 0 {
			return "", 0
		}
		return files[i].Side(t.Removed), 0
	}
	return d
}

// aboutChanges answers a request on the comments on the changes of a task.
func (b *Board) aboutChanges(w http.ResponseWriter, r *http.Request, id uuid.UUID, answer func(discussion, http.ResponseWriter, *http.Request)) {
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	answer(b.onChanges(r.Context(), task), w, r)
}

// ListTaskComments returns the comments on what a task has changed.
func (b *Board) ListTaskComments(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, discussion.answer)
}

// BeginTaskComment stores a comment on lines of what a task has changed.
func (b *Board) BeginTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, discussion.begin)
}

// AnswerTaskComment adds what a person says below a comment.
func (b *Board) AnswerTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, discussion.say)
}

// ChangeTaskComment resolves a comment, or changes one that the agent does not have yet.
func (b *Board) ChangeTaskComment(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	b.aboutChanges(w, r, id, discussion.change)
}
