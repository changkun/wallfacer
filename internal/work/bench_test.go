// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/work"
)

// agents only remember what they were asked, in one list with what else happens.
type agents struct {
	mu      sync.Mutex
	asked   []string
	most    int
	broken  bool   // none can be started
	cleanUp func() // when set, what the removal of working copies waits for
}

func (a *agents) note(what string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, what)
}

// heard returns what happened since it was called last.
func (a *agents) heard() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	heard := a.asked
	a.asked = nil
	return heard
}

func (a *agents) RunBackground(uuid.UUID)                   { a.note("runs") }
func (a *agents) TestBackground(_ uuid.UUID, prompt string) { a.note("tests: " + prompt) }
func (a *agents) ReviewBackground(_ uuid.UUID, method hooks.Method) {
	a.note("review: " + string(method))
}
func (a *agents) HooksBackground(_ uuid.UUID, again string) { a.note("hooks: " + again) }
func (a *agents) Land(uuid.UUID)                            { a.note("lands") }
func (a *agents) StopAgents(uuid.UUID)                      { a.note("stops") }
func (a *agents) MaxAgents() int                            { return a.most }
func (a *agents) LaunchBreakerAllow() bool                  { return !a.broken }

func (a *agents) SyncWorktreesBackground(_ uuid.UUID, back store.TaskStatus, ended ...func()) {
	a.note("syncs, then " + string(back))
	for _, f := range ended {
		f()
	}
}

func (a *agents) CleanupWorktrees(uuid.UUID, map[string]string, string) {
	if a.cleanUp != nil {
		a.cleanUp()
	}
	a.note("cleans up")
}

// disk is where the tasks are. It can be full.
type disk struct {
	*store.FilesystemBackend
	mu        sync.Mutex
	savesLeft int  // negative for any number
	once      bool // there is room again after one save that failed
	noBlobs   bool // there is none for the files of a task
}

var errFull = errors.New("disk full")

func (d *disk) SaveTask(t *store.Task) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	full := d.savesLeft == 0
	if !full || d.once {
		d.savesLeft--
	}
	if full {
		return errFull
	}
	return d.FilesystemBackend.SaveTask(t)
}

func (d *disk) SaveBlob(id uuid.UUID, key string, data []byte) error {
	if d.noBlobs {
		return errFull
	}
	return d.FilesystemBackend.SaveBlob(id, key, data)
}

func (d *disk) fullAfter(saves int)     { d.fill(saves, false) }
func (d *disk) fullOnceAfter(saves int) { d.fill(saves, true) }

func (d *disk) fill(saves int, once bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.savesLeft, d.once = saves, once
}

// A bench is one workspace of a server.
type bench struct {
	*work.Work
	t      testing.TB
	tasks  *store.Store
	disk   *disk
	agents *agents

	most, mostTests int
}

// newServer returns workspaces of one server. Each has room for 5 tasks and as many tests.
func newServer(t testing.TB, workspaces int) []*bench {
	t.Helper()
	all, of := make([]*bench, workspaces), &agents{}
	server := work.NewServer(of, func() []*store.Store {
		open := make([]*store.Store, len(all))
		for i, b := range all {
			open[i] = b.tasks
		}
		return open
	})
	for i := range all {
		files, err := store.NewFilesystemBackend(t.TempDir())
		must(t, err)
		b := &bench{t: t, agents: of, most: 5, mostTests: 5, disk: &disk{FilesystemBackend: files, savesLeft: -1}}
		b.tasks, err = storetest.NewStore(t, b.disk)
		must(t, err)
		b.Work = server.In(work.Workspace{
			Tasks:     b.tasks,
			Most:      func() int { return b.most },
			MostTests: func() int { return b.mostTests },
			Record: func(ctx context.Context, id uuid.UUID, kind store.EventType, data any) {
				if err := b.tasks.InsertEvent(ctx, id, kind, data); err != nil {
					t.Error(err)
				}
			},
			Moved: func(before *store.Task, to store.TaskStatus, by store.Trigger) {
				of.note(string(before.Status) + " to " + cmp.Or(string(to), "the trash") + " by " + string(by))
			},
		})
		all[i] = b
	}
	return all
}

func newBench(t testing.TB) *bench { return newServer(t, 1)[0] }

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// task puts a task on the board that has a session and working copies unless it is in the
// backlog.
func (b *bench) task(status store.TaskStatus) uuid.UUID {
	b.t.Helper()
	ctx := context.Background()
	task, err := b.tasks.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Write a parser"})
	must(b.t, err)
	if status != store.TaskStatusBacklog {
		must(b.t, b.tasks.UpdateTaskResult(ctx, task.ID, "done", "sess-1", "end_turn", 1))
		must(b.t, b.tasks.UpdateTaskWorktrees(ctx, task.ID, map[string]string{"/repo": "/copy"}, "task/a"))
		must(b.t, b.tasks.ForceUpdateTaskStatus(ctx, task.ID, status))
	}
	return task.ID
}

func (b *bench) now(id uuid.UUID) *store.Task {
	b.t.Helper()
	task, err := b.tasks.GetTask(context.Background(), id)
	must(b.t, err)
	return task
}

// heard checks what the agents were asked, and who follows the tasks was told, in this order
// and since the last time.
func (b *bench) heard(want ...string) {
	b.t.Helper()
	if got := b.agents.heard(); !slices.Equal(got, want) {
		b.t.Errorf("happened: %q, want %q", got, want)
	}
}

// history returns the changes and the sentences in the history of a task.
func (b *bench) history(id uuid.UUID) (says []string) {
	b.t.Helper()
	events, err := b.tasks.GetEvents(context.Background(), id)
	must(b.t, err)
	for _, e := range events {
		var said struct {
			From, To, Trigger, Phase, Result string
		}
		must(b.t, json.Unmarshal(e.Data, &said, jsonopt.Read))
		switch e.EventType {
		case store.EventTypeStateChange:
			says = append(says, said.From+" to "+said.To+" by "+said.Trigger)
		case store.EventTypeSpanStart, store.EventTypeSpanEnd:
			says = append(says, string(e.EventType)+" "+said.Phase)
		case store.EventTypeSystem:
			says = append(says, said.Result)
		}
	}
	return says
}

func (b *bench) wantHistory(id uuid.UUID, want ...string) {
	b.t.Helper()
	if got := b.history(id); !slices.Equal(got, want) {
		b.t.Errorf("the history says %q, want %q", got, want)
	}
}

// refused checks that a change was refused with this error, and that nothing happened. The
// errors that carry a limit or a status are the same when they say the same.
func (b *bench) refused(err, want error) {
	b.t.Helper()
	if !errors.Is(err, want) && fmt.Sprint(err) != want.Error() {
		b.t.Errorf("err = %v, want %v", err, want)
	}
	b.heard()
}
