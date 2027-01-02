// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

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
type taskFolder struct{ place.TaskFolder }

// The names in the folder of a task.
const (
	boardFile      = "board.json"
	inboxFolder    = "inbox"
	outboxFolder   = "outbox"
	budgetFile     = "budget.md"
	hooksFolder    = "hooks"
	evidenceFolder = "evidence"
	planFile       = "parts/" + parts.FileName
	evidenceFile   = evidenceFolder + "/" + evidence.FileName
)

func (r *Runner) folderOf(task uuid.UUID) taskFolder {
	return taskFolder{r.place.Beside(task.String())}
}

func (f taskFolder) board() string  { return f.Path(boardFile) }
func (f taskFolder) budget() string { return f.Path(budgetFile) }
func (f taskFolder) hooks() string  { return f.Path(hooksFolder) }

// put writes one file.
func (f taskFolder) put(name string, content []byte) error {
	return f.Write(place.TaskFile{Name: name, Content: content})
}

// has reports whether a file is there. One that cannot be looked at counts as there.
func (f taskFolder) has(name string) bool {
	_, err := f.Look(name)
	return !errors.Is(err, fs.ErrNotExist)
}

// messageFile is the name of the file of a message.
func messageFile(m store.Message) string {
	return path.Join(inboxFolder, fmt.Sprintf("%s-%s.md", m.Sent.UTC().Format("20060102-150405"), m.ID.String()[:8]))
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
	return f.put(messageFile(m), []byte(head+"\n"+text+"\n"))
}
