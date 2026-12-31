// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// SetHookFiles has the person asked about the hooks that repositories bring. The runner has the
// same book.
func (a *App) SetHookFiles(book *hookfile.Book) { a.hookFiles = book }

// HookFiles returns the answers of the person to the hooks that repositories bring.
func (a *App) HookFiles() *hookfile.Book { return a.hookFiles }

// HookVersions returns the versions of the file with hooks that work in a folder meets, and that
// of a release which was refused because of them.
func (b *Board) HookVersions(ctx context.Context, folder string) ([]*hookfile.File, error) {
	if held := b.releaseHeld.Load(); held != nil && held.folder == folder {
		return b.Runner.HookFiles(ctx, b.key, folder, held.commit)
	}
	return b.Runner.HookFiles(ctx, b.key, folder)
}

// heldRelease is a release that was refused because the hooks for after it are not allowed. Its
// commit need not be the last one, so nothing else has the person asked about its version.
type heldRelease struct{ folder, commit string }

// startHookWatcher has tasks go on that waited for an answer to the hooks of a repository. The
// interval is for a file that is another one meanwhile, which nothing announces.
func (b *Board) startHookWatcher(ctx context.Context) {
	b.startWatcher(ctx, "hooks", watcher.Config{
		Wake: &b.boards.changed, Interval: constants.HookFilesInterval, Init: b.goOnFromHooks, Action: b.goOnFromHooks,
	})
}

func (b *Board) goOnFromHooks(ctx context.Context) {
	b.goOnAfterLandings(ctx)
	for _, task := range b.Store.ListWork(ctx, store.TaskStatusWaiting) {
		if task.HeldHooks == nil {
			continue
		}
		held, err := b.Runner.HooksHold(ctx, &task)
		if held || ctx.Err() != nil {
			continue
		}
		if err != nil { // the task finds the same, and says so where its person looks
			logger.Core.WarnContext(ctx, "it is not known whether a task still waits for its hooks", "task", task.ID, "error", err)
		}
		if err := b.Work.GoOnFromHooks(ctx, &task); err != nil && !errors.Is(err, work.ErrChanged) {
			logger.Core.ErrorContext(ctx, "a task that waited for its hooks does not go on", "task", task.ID, "error", err)
		}
	}
}

// holdsNewWork reports whether the person has to answer to the hooks of a repository before
// anything starts by itself in the workspace.
func (b *Board) holdsNewWork(ctx context.Context) bool {
	file, err := b.Runner.NewWorkHeld(ctx, b.key)
	if err != nil { // a task finds the same, and says so
		logger.Core.WarnContext(ctx, "it is not known whether new work waits for the hooks of a repository", "workspace", b.id, "error", err)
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
