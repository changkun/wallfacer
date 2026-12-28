// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/logger"
)

// mail connects the agent of a run with the other tasks. While the agent works it
// keeps the folder of the task up to date and sends what appears in the outbox.
type mail struct {
	x    *taskRun
	mu   sync.Mutex // guards what follows
	desk *office
	// inbox has an entry for every message that has a file, with its path as long as
	// the message waits.
	inbox map[uuid.UUID]string
}

// openMail begins with the folder and returns what ends it. Without the folder the
// agent can still write at the end of its answer.
func (x *taskRun) openMail(ctx context.Context) (closeMail func()) {
	x.mail = &mail{x: x, desk: x.r.officeOf(x.taskRecord, x.given), inbox: map[uuid.UUID]string{}}
	if err := x.mail.desk.folder.make(); err != nil {
		logger.Runner.Warn("a task has no folder for messages", "task", x.id, "error", err)
	}
	x.mail.fillInbox()
	ctx, stop := context.WithCancel(ctx)
	var watching sync.WaitGroup
	watching.Go(func() { x.mail.watch(ctx) })
	return func() {
		stop()
		watching.Wait()
		x.mail.mu.Lock()
		defer x.mail.mu.Unlock()
		x.mail.desk.take(true)
		x.r.dropFolderWithoutWorktrees(x.id, x.worktrees)
	}
}

// watch follows the outbox and the other tasks until ctx ends.
func (m *mail) watch(ctx context.Context) {
	id, changes := m.x.store.SubscribeWake()
	defer m.x.store.UnsubscribeWake(id)
	looks := time.NewTicker(constants.LetterInterval)
	defer looks.Stop()
	files := time.NewTicker(constants.ChangedFilesInterval)
	defer files.Stop()
	for changed := true; ; {
		select {
		case <-ctx.Done():
			return
		case <-changes:
			changed = true
		case <-files.C:
			changed = true
			m.x.r.tellOfSharedFiles(ctx, m.x.r.homeOf(m.x.id), m.x.id, false)
		case <-looks.C:
			m.mu.Lock()
			m.desk.take(false)
			if changed {
				m.fillInbox()
				m.x.writeBoard()
			}
			m.mu.Unlock()
			changed = false
		}
	}
}

// fillInbox gives every message to the task a file. That of a message which was
// taken back goes; the others stay, so that the agent can read them again.
func (m *mail) fillInbox() {
	task, err := m.x.read()
	if err != nil {
		m.x.check("the messages of a task", err)
		return
	}
	there := map[uuid.UUID]bool{}
	for _, message := range task.Inbox {
		there[message.ID] = true
		if _, written := m.inbox[message.ID]; written {
			continue
		}
		if err := m.desk.folder.writeMessage(message, m.x.store.FilesOf(m.x.id)); err != nil {
			logger.Runner.Warn("write a message to a file", "task", m.x.id, "error", err)
			return
		}
		m.inbox[message.ID] = ""
		if message.Turn == 0 {
			m.inbox[message.ID] = m.desk.folder.message(message)
		}
	}
	for id, file := range m.inbox {
		if file == "" || there[id] {
			continue
		}
		// Windows keeps a file that the agent reads at that moment. It goes the next time.
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			logger.Runner.Warn("remove the file of a message", "task", m.x.id, "error", err)
			continue
		}
		delete(m.inbox, id)
	}
}

// endTurn sends what the agent has left, and tells of files that another task has
// changed too while there is a turn to come. out is its answer, or nil when it has
// not come to one.
func (m *mail) endTurn(ctx context.Context, turn int, out *agentOutput) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if out == nil {
		m.desk.take(true)
	} else {
		m.desk.endTurn(turn, out.Answer)
	}
	m.x.r.tellOfSharedFiles(ctx, m.x.r.homeOf(m.x.id), m.x.id, true)
}

// handsTo says which agents of the workflow can get work from the one that writes now.
func (m *mail) handsTo(steps []flow.Step) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.desk.crew = steps
}

// handed returns the work for other agents of the workflow that was written since the last
// time.
func (m *mail) handed() []flow.Answer {
	m.mu.Lock()
	defer m.mu.Unlock()
	handed := m.desk.handed
	m.desk.handed = nil
	return handed
}

// owes reports whether a question of another task has no answer yet.
func (m *mail) owes() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.desk.asked) > 0
}
