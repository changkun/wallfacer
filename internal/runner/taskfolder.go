// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/store"
)

// taskFolderName is the name of a task's folder beside its worktrees.
const taskFolderName = ".task"

// A taskFolder is where the agent of a task finds the other tasks of the
// workspace and writes to them. It lives as long as the worktrees of the task,
// and is outside of them, so that nothing in it becomes part of the work.
//
//	board.json   the tasks of the workspace
//	inbox/       what was said to this task, one file each
//	outbox/      what its agent writes to other tasks, until the server takes it
//	budget.md    how much of the budget is used, when the task has one
//	hooks/       what the hooks that failed have printed, one file each
//	evidence/    what its agent shows for each requirement
type taskFolder string

func (r *Runner) folderOf(task uuid.UUID) taskFolder {
	return taskFolder(filepath.Join(r.worktreesDir, task.String(), taskFolderName))
}

func (f taskFolder) board() string  { return filepath.Join(string(f), "board.json") }
func (f taskFolder) inbox() string  { return filepath.Join(string(f), "inbox") }
func (f taskFolder) outbox() string { return filepath.Join(string(f), "outbox") }
func (f taskFolder) budget() string { return filepath.Join(string(f), "budget.md") }
func (f taskFolder) hooks() string  { return filepath.Join(string(f), "hooks") }

func (f taskFolder) evidence() string { return filepath.Join(string(f), "evidence") }

func (f taskFolder) make() error {
	for _, dir := range []string{f.inbox(), f.outbox(), f.evidence()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("make the folder of the task: %w", err)
		}
	}
	return nil
}

// writeBoard replaces the board. An agent may be reading it.
func (f taskFolder) writeBoard(board []byte) error {
	if err := os.MkdirAll(string(f), 0o755); err != nil {
		return err
	}
	return wholefile.Write(f.board(), board, 0o644)
}

func (f taskFolder) message(m store.Message) string {
	return filepath.Join(f.inbox(), fmt.Sprintf("%s-%s.md", m.Sent.UTC().Format("20060102-150405"), m.ID.String()[:8]))
}

// writeMessage puts a message into the inbox. What came with it stays in files.
func (f taskFolder) writeMessage(m store.Message, files attachment.Folder) error {
	head := "from: " + senderName(m.From) + "\nsent: " + m.Sent.UTC().Format(time.RFC3339) + "\n"
	if m.Asks {
		head += "asks: yes\n"
	}
	text := strings.TrimSpace(files.Tell(m.Said(), m.Files))
	if len(m.Comments) > 0 {
		text = paragraphs(text, comments.HowToAnswerInTask)
	}
	return wholefile.Write(f.message(m), []byte(head+"\n"+text+"\n"), 0o644)
}
