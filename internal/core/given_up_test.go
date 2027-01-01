// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// A page that is left gives its requests up, and git ends with them. The log has only what failed
// while somebody waited for it.
func TestGivenUp_IsNotInTheLog(t *testing.T) {
	var log bytes.Buffer
	before, usual := logger.Core, slog.Default()
	logger.Core = slog.New(slog.NewTextHandler(&log, nil))
	slog.SetDefault(logger.Core)
	t.Cleanup(func() { logger.Core = before; slog.SetDefault(usual) })

	b := newTestBoard(t)
	task, err := b.Store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "add a parser"})
	if err != nil {
		t.Fatal(err)
	}
	folder := b.Folders()[0]
	testrepo.Init(t, folder)
	spectest.Git(t, folder, "commit", "--allow-empty", "-m", "begin")
	if err := b.Store.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{folder: folder}, "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ".git", "index"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, leave := context.WithCancel(t.Context())
	ask := func() {
		b.SizesOfTasks(ctx)
		b.WhatIsThere(ctx)
	}
	looks, _ := newTestHandlerWithMockRunner(t, &runnertest.MockRunner{LooksErr: errors.New("exit status 128")})
	look := func() {
		_, err := looks.ChangesToLookAt(ctx, task)
		if err == nil {
			t.Error("the changes could be read")
		}
	}
	for _, question := range []func(){ask, look} {
		log.Reset()
		if question(); log.Len() == 0 {
			t.Error("what fails while the page waits is not in the log")
		}
	}
	log.Reset()
	leave()
	ask()
	if look(); log.Len() > 0 {
		t.Errorf("the log has %s", &log)
	}
}
