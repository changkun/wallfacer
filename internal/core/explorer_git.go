// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
)

const (
	// editSourceTrailerPrefix tags explorer commits so they are queryable with
	// `git log --grep="^Edit-Source: "`, consistent with the Plan-Round /
	// Plan-Thread trailers planning commits carry. The trailer is what makes a
	// manual explorer edit attributable and revertible by the same `git revert`
	// mechanism the planning path uses.
	editSourceTrailerPrefix = "Edit-Source: "

	// explorerEditSource is the value written into the Edit-Source trailer.
	explorerEditSource = "explorer"

	// explorerCommitScope tags explorer commits inside the subject-line scope
	// (e.g. `specs/foo.md(edit): ...`), matching conventional-commits scope
	// style and the planning path's `(plan)` marker.
	explorerCommitScope = "(edit)"

	// explorerCommitTimeout bounds the synchronous git commit so a slow
	// filesystem or a wedged git process cannot block an explorer save
	// indefinitely. Commits are normally tens of milliseconds; hooks are
	// skipped, so this only guards pathological stalls.
	explorerCommitTimeout = 10 * time.Second

	// historyTimeout bounds the search of git through the history of a file, which takes long in a
	// large repository. Nobody waits for the answer.
	historyTimeout = 20 * time.Second
)

// HistoryOf says who changed the lines of a file last, and has none when that is not known. The
// folder of the file can be in another repository than that of the workspace, such as in a submodule.
func (a *App) HistoryOf(ctx context.Context, file string) place.History {
	ctx, cancel := context.WithTimeout(ctx, historyTimeout)
	defer cancel()
	history, err := a.place.Repository(filepath.Dir(file)).History(ctx, filepath.Base(file))
	if err != nil && !errors.Is(ctx.Err(), context.Canceled) { // otherwise the page is closed
		logger.Core.WarnContext(ctx, "who changed the lines of a file is not known", "file", file, "error", err)
	}
	return history
}

// commitExplorerEdit commits a single file saved through the explorer with a
// deterministic, scope-prefixed message:
//
//	<rel-path>(edit): update <basename>
//
//	Edit-Source: explorer
//
// The message is template-based (no commit-message agent round-trip) to keep
// saves fast. Hooks are skipped because autosave is in the
// save's critical path.
func commitExplorerEdit(ctx context.Context, repo place.Repository, relPath string) error {
	relPath = filepath.ToSlash(relPath)
	_, err := repo.Save(ctx, place.Saving{Message: buildExplorerCommitMessage(relPath), Files: []string{relPath}, NoHooks: true})
	return err
}

// buildExplorerCommitMessage assembles the deterministic commit message for an
// explorer save: a scope-prefixed subject derived from relPath plus the
// Edit-Source trailer. The full relPath is the subject scope (unbounded, like
// the planning path's primary-path prefix) so the edited file is obvious in
// `git log --oneline`.
func buildExplorerCommitMessage(relPath string) string {
	subject := relPath + explorerCommitScope + ": update " + path.Base(relPath)
	return subject + "\n\n" + editSourceTrailerPrefix + explorerEditSource
}

// CommitExplorerWrite auto-commits a file just saved through the explorer.
// It is best-effort: every failure path logs and returns without surfacing an
// error, because the atomic write already succeeded and the save must not fail
// on a commit problem.
//
// ctx is expected to outlive the request (context.WithoutCancel): a client
// that disconnects between the git add and the git commit would otherwise
// leave the file staged and uncommitted. explorerCommitTimeout bounds it.
func (a *App) CommitExplorerWrite(ctx context.Context, workspace, resolvedFile string) {
	if inside, err := relpath.Contains(workspace, resolvedFile); err != nil || !inside {
		return
	}
	resolvedWS, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return
	}
	resolvedFile, err = filepath.EvalSymlinks(resolvedFile)
	if err != nil {
		return
	}
	rel, err := filepath.Rel(resolvedWS, resolvedFile)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, explorerCommitTimeout)
	defer cancel()
	if cerr := commitExplorerEdit(ctx, a.place.Repository(resolvedWS), rel); cerr != nil {
		logger.Core.Warn("explorer auto-commit failed", "workspace", resolvedWS, "path", rel, "error", cerr)
	}
}
