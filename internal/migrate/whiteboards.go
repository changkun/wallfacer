// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Until version 0.8 a workspace had one drawing, in a file beside its tasks. Whether there is
// one is asked at every start, and not of the number of the folder: an earlier version that
// is started once more makes another one.
func (m *migration) singleDrawings() ([]string, error) {
	return filepath.Glob(filepath.Join(m.Data, "*", "whiteboard.json"))
}

func (m *migration) hasSingleDrawings() (bool, error) {
	files, err := m.singleDrawings()
	return len(files) > 0, err
}

// convertDrawings gives each of them a folder among the drawings of its workspace.
func (m *migration) convertDrawings() error {
	files, err := m.singleDrawings()
	if err != nil {
		return err
	}
	for _, file := range files {
		all := filepath.Join(filepath.Dir(file), "whiteboards")
		// The one that a workspace has before another is made; see internal/whiteboard.
		to := filepath.Join(all, "first")
		if _, err := os.Stat(to); err == nil {
			to = filepath.Join(all, uuid.NewString()[:8])
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(to, 0o755); err != nil {
			return err
		}
		if err := wholefile.Rename(file, filepath.Join(to, "drawing.excalidraw")); err != nil {
			return err
		}
	}
	return nil
}
