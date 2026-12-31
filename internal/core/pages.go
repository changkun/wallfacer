// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/page"
)

// Pages returns the pages that Wallfacer keeps for the workspace, which the console calls artifacts.
func (b *Board) Pages() page.Folder {
	return page.Of(filepath.Join(b.Workspaces.DataDir, b.key))
}
