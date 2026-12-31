// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failHookFiles = newFailure(http.StatusInternalServerError, "hook_file_unreadable",
		"The hooks of a repository could not be read.")
	failHookFileChanged = newFailure(http.StatusConflict, "hook_file_changed",
		"This file has changed. Read it again.")
	failHookFileFault = newFailure(http.StatusUnprocessableEntity, "hook_file_invalid",
		"This file cannot be used. Fix it in the repository first.")
	failHookAnswer = newFailure(http.StatusUnprocessableEntity, "hook_answer_invalid",
		"Choose to allow the hooks, or never for this repository.")
	failHookAnswerNotSaved = newFailure(http.StatusInternalServerError, "hook_answer_not_saved",
		"Your answer could not be saved. Try again.")
)

// SetHookFiles has the person asked about the hooks that repositories bring. The runner has the
// same book.
func (h *Handler) SetHookFiles(book *hookfile.Book) { h.hookFiles = book }

// HookFiles returns the answers of the person to the hooks that repositories bring.
func (h *Handler) HookFiles() *hookfile.Book { return h.hookFiles }

// hookFiles has the files with hooks of the repositories of a workspace.
//
//ts:export HookFiles
type hookFiles struct {
	Files []hookFile `json:"files"`
}

// hookFile is the file with hooks of a repository, in the version that the person is asked
// about, or in the one that counts for new work.
//
//ts:export HookFile
type hookFile struct {
	Folder string         `json:"folder"`
	Hash   string         `json:"hash"` // of the version, for the answer
	State  hookfile.State `json:"state"`
	Fault  string         `json:"fault,omitempty"` // why it cannot be used, in a sentence
	Hooks  hooks.Hooks    `json:"hooks"`
	// Before are the hooks of the version that was allowed last. It is missing when none was.
	Before *hooks.Hooks `json:"before,omitzero"`
}

// versionsOf returns the versions of the file with hooks that work in a folder meets, and that
// of a release which was refused because of them.
func (b *Board) versionsOf(ctx context.Context, folder string) ([]*hookfile.File, error) {
	if held := b.releaseHeld.Load(); held != nil && held.folder == folder {
		return b.runner.HookFiles(ctx, b.key, folder, held.commit)
	}
	return b.runner.HookFiles(ctx, b.key, folder)
}

// heldRelease is a release that was refused because the hooks for after it are not allowed. Its
// commit need not be the last one, so nothing else has the person asked about its version.
type heldRelease struct{ folder, commit string }

// ListHookFiles answers GET …/hooks.
func (b *Board) ListHookFiles(w http.ResponseWriter, r *http.Request) {
	answer := hookFiles{Files: []hookFile{}}
	for _, folder := range b.Folders() {
		all, err := b.versionsOf(r.Context(), folder)
		if err != nil {
			fail(w, r, failHookFiles, err)
			return
		}
		// The workspace decides about a repository whose file has nothing that runs.
		all = slices.DeleteFunc(all, func(f *hookfile.File) bool { return f.Fault == "" && len(f.Hooks) == 0 })
		if len(all) == 0 {
			continue
		}
		file := all[max(0, slices.IndexFunc(all, func(f *hookfile.File) bool { return b.HookFiles().To(f) == hookfile.Asks }))]
		one := hookFile{Folder: folder, Hash: file.Sum, State: b.HookFiles().To(file), Fault: file.Fault, Hooks: file.Hooks}
		if before, had := b.HookFiles().Before(folder); had {
			one.Before = &before
		}
		answer.Files = append(answer.Files, one)
	}
	reply.JSON(w, http.StatusOK, answer)
}

// AnswerHookFile answers PUT …/hooks/trust.
func (b *Board) AnswerHookFile(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string         `json:"folder"`
		Hash   string         `json:"hash"`   // of the version that the person has read
		Answer hookfile.State `json:"answer"` // allowed or never
	}](w, r)
	if !ok {
		return
	}
	var all []*hookfile.File
	if slices.Contains(b.Folders(), req.Folder) {
		var err error
		if all, err = b.versionsOf(r.Context(), req.Folder); err != nil {
			fail(w, r, failHookFiles, err)
			return
		}
	}
	read := slices.IndexFunc(all, func(f *hookfile.File) bool { return f.Sum == req.Hash })
	if read < 0 {
		fail(w, r, failHookFileChanged, nil)
		return
	}
	var err error
	switch req.Answer {
	case hookfile.Allowed:
		err = b.HookFiles().Allow(all[read])
	case hookfile.Never:
		err = b.HookFiles().Refuse(req.Folder)
	default:
		fail(w, r, failHookAnswer, nil)
		return
	}
	switch {
	case errors.Is(err, hookfile.ErrFault):
		fail(w, r, failHookFileFault, err)
		return
	case err != nil:
		fail(w, r, failHookAnswerNotSaved, err)
		return
	}
	b.boardsChanged() // another workspace can have the same folder
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
}

// startHookWatcher has tasks go on that waited for an answer to the hooks of a repository. The
// interval is for a file that is another one meanwhile, which nothing announces.
func (b *Board) startHookWatcher(ctx context.Context) {
	b.startWatcher(ctx, "hooks", watcher.Config{
		Wake: &b.boards.changed, Interval: constants.HookFilesInterval, Init: b.goOnFromHooks, Action: b.goOnFromHooks,
	})
}

func (b *Board) goOnFromHooks(ctx context.Context) {
	b.goOnAfterLandings(ctx)
	for _, task := range b.store.ListWork(ctx, store.TaskStatusWaiting) {
		if task.HeldHooks == nil {
			continue
		}
		held, err := b.runner.HooksHold(ctx, &task)
		if held || ctx.Err() != nil {
			continue
		}
		if err != nil { // the task finds the same, and says so where its person looks
			logger.Handler.WarnContext(ctx, "it is not known whether a task still waits for its hooks", "task", task.ID, "error", err)
		}
		if err := b.work.GoOnFromHooks(ctx, &task); err != nil && !errors.Is(err, work.ErrChanged) {
			logger.Handler.ErrorContext(ctx, "a task that waited for its hooks does not go on", "task", task.ID, "error", err)
		}
	}
}

// holdsNewWork reports whether the person has to answer to the hooks of a repository before
// anything starts by itself in the workspace.
func (b *Board) holdsNewWork(ctx context.Context) bool {
	file, err := b.runner.NewWorkHeld(ctx, b.key)
	if err != nil { // a task finds the same, and says so
		logger.Handler.WarnContext(ctx, "it is not known whether new work waits for the hooks of a repository", "workspace", b.id, "error", err)
	}
	if file == nil {
		b.startsHeld.Store(nil)
		return false
	}
	if was := b.startsHeld.Load(); was == nil || was.folder != file.Folder {
		b.startsHeld.Store(&startsHeld{file.Folder, time.Now()})
	}
	return true
}

// startsHeld is that nothing starts by itself, because of the hooks of a folder.
type startsHeld struct {
	folder string
	since  time.Time
}

// hooksToAllow returns the repositories whose hooks wait for an answer of the person, because
// tasks wait for it or because the automation would start one.
func (b *Board) hooksToAllow(waiting []store.Task) map[string]*need {
	needs := map[string]*need{}
	ask := func(folder string) *need {
		if needs["hooks of "+folder] == nil {
			needs["hooks of "+folder] = &need{
				Kind: InboxHooks, Title: "Hooks to allow in " + filepath.Base(folder), why: "No task starts until you allow them",
				Path: "/settings?tab=hooks&repository=" + url.QueryEscape(folder), Repository: &InboxRepository{Folder: folder, Name: filepath.Base(folder)},
			}
		}
		return needs["hooks of "+folder]
	}
	for _, task := range waiting {
		n := ask(task.HeldHooks.Folder)
		n.why = "“" + task.Label() + "” is waiting for them"
		if n.At.IsZero() || task.UpdatedAt.Before(n.At) {
			n.At = task.UpdatedAt
		}
	}
	if held := b.startsHeld.Load(); held != nil {
		if n := ask(held.folder); n.At.IsZero() {
			n.At = held.since
		}
	}
	return needs
}
