// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/whiteboard"
)

// Drawings returns the drawings of the workspace.
func (b *Board) Drawings() whiteboard.Folder {
	return whiteboard.Of(filepath.Join(b.Workspaces.DataDir, b.key))
}
