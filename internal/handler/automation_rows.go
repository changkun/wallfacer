// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/logger"
)

// automationRows returns the names of the switches that can do something in the workspace. The
// others keep what was chosen for them, and nobody is asked about them.
func (b *Board) automationRows(ctx context.Context) []string {
	rows := []string{"autoimplement", "autotest", "autosubmit"}
	if wadversarial.Supported.Load() {
		rows = append(rows, "review")
	}
	if b.isOnGitHub(ctx) {
		rows = append(rows, "repair")
	}
	if b.hasIssues(ctx) {
		rows = append(rows, "issues")
	}
	if b.hasReleases(ctx) {
		rows = append(rows, "release")
	}
	if b.hasErrors(ctx) {
		rows = append(rows, "errors")
	}
	return rows
}

// isOnGitHub reports whether the person has connected GitHub and works on a repository there.
func (b *Board) isOnGitHub(ctx context.Context) bool {
	if b.github == nil {
		return false
	}
	connected, err := b.github.IsConnected()
	if err != nil {
		logger.Handler.WarnContext(ctx, "it is not known whether GitHub is connected", "error", err)
	}
	return connected && len(b.reposOnGitHub()) > 0
}
