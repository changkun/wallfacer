// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// split is a store with a task whose work is split, and one that has nothing to do with it.
type split struct {
	*store.Store
	dir         string
	lead, other uuid.UUID
	parts       map[string]uuid.UUID
}

// newSplit makes a task with the parts "first", "second" and "last", which comes after the others.
func newSplit(t *testing.T) *split {
	t.Helper()
	s := &split{dir: t.TempDir(), parts: map[string]uuid.UUID{}}
	s.open(t)
	tasks, err := s.CreateTasks(t.Context(), []store.TaskCreateOptions{{Prompt: "import and export", CreatedBy: "alice"}, {Prompt: "other"}})
	must(t, err)
	s.lead, s.other = tasks[0].ID, tasks[1].ID
	s.add(t, "first")
	s.add(t, "second")
	s.add(t, "last", "first", "second")
	return s
}

func (s *split) open(t *testing.T) {
	t.Helper()
	opened, err := storetest.NewFileStore(t, s.dir)
	must(t, err)
	s.Store = opened
}

// add adds a part that reads.
func (s *split) add(t *testing.T, name string, after ...string) {
	t.Helper()
	s.addPart(t, store.Part{Lead: s.lead, Name: name, Reads: true}, after...)
}

func (s *split) addPart(t *testing.T, p store.Part, after ...string) {
	t.Helper()
	opts := store.TaskCreateOptions{Title: p.Name, Prompt: "do " + p.Name, CreatedBy: "alice", Kind: store.TaskKindPart, Part: &p}
	for _, before := range after {
		opts.DependsOn = append(opts.DependsOn, s.parts[before].String())
	}
	part, err := s.CreateTaskWithOptions(t.Context(), opts)
	must(t, err)
	s.parts[p.Name] = part.ID
}

func (s *split) task(t *testing.T, id uuid.UUID) *store.Task {
	t.Helper()
	task, err := s.GetTask(t.Context(), id)
	must(t, err)
	return task
}

func (s *split) becomes(t *testing.T, name string, status store.TaskStatus) {
	t.Helper()
	must(t, s.ForceUpdateTaskStatus(t.Context(), s.parts[name], status))
}

func idsOf(tasks []store.Task) []uuid.UUID {
	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	return ids
}

// A list of tasks has no part of one, whichever list it is.
func TestParts_NoListHasThem(t *testing.T) {
	s := newSplit(t)
	ctx, alice := t.Context(), &store.Principal{Sub: "alice"}
	want := []uuid.UUID{s.other, s.lead}
	same := func(name string, got []store.Task, want ...uuid.UUID) {
		t.Helper()
		if !slices.Equal(idsOf(got), want) {
			t.Errorf("%s has %v, want %v", name, idsOf(got), want)
		}
	}
	same("ListTasks", s.ListTasks(ctx, true), want...)
	same("ListTasksByStatus", s.ListTasksByStatus(ctx, store.TaskStatusBacklog), want...)
	same("TasksForPrincipal", s.TasksForPrincipal(ctx, alice, true), want...)
	if found, err := s.SearchTasks(ctx, alice, "do"); err != nil || len(found) != 0 {
		t.Errorf("the search finds %d parts (%v)", len(found), err)
	}

	s.becomes(t, "first", store.TaskStatusInProgress)
	if n := s.CountForPrincipal(alice); n != (store.OpenCount{}) {
		t.Errorf("%+v are counted, want none, since both tasks are in the backlog", n)
	}
	must(t, s.ForceUpdateTaskStatus(ctx, s.lead, store.TaskStatusWaiting))
	if n := s.CountForPrincipal(alice); n != (store.OpenCount{AtWork: 1}) {
		t.Errorf("%+v are counted, want the one task at work whose part goes on", n)
	}
	s.becomes(t, "first", store.TaskStatusDone)
	must(t, s.ForceUpdateTaskStatus(ctx, s.lead, store.TaskStatusDone))
	must(t, s.SetTaskArchived(ctx, s.parts["first"], true))
	if page, err := s.ArchivedTasks(ctx, store.ArchiveQuery{Limit: 10}); err != nil || page.Total != 0 {
		t.Errorf("the archive has %d parts (%v)", page.Total, err)
	}
	if summaries, err := s.ListSummaries(ctx, alice); err != nil || len(summaries) != 1 {
		t.Errorf("there are %d summaries (%v), want that of the task", len(summaries), err)
	}
	must(t, s.DeleteTask(ctx, s.lead, ""))
	deleted, err := s.ListDeletedTasks(ctx)
	must(t, err)
	same("ListDeletedTasks", deleted, s.lead)
	if trash := s.DeletedTasks(ctx, alice); len(trash) != 1 {
		t.Errorf("the trash has %d tasks, want 1", len(trash))
	}
}

// Whoever has to know of all work asks for it.
func TestParts_AmongAllWork(t *testing.T) {
	s := newSplit(t)
	ctx := t.Context()
	parts := []uuid.UUID{s.parts["first"], s.parts["second"], s.parts["last"]}
	if got := idsOf(s.PartsOf(ctx, s.lead)); !slices.Equal(got, parts) {
		t.Errorf("the parts are %v, want %v in the order in which they were added", got, parts)
	}
	if got := s.ListWork(ctx); len(got) != 5 {
		t.Errorf("there are %d tasks and parts, want 5", len(got))
	}
	s.becomes(t, "second", store.TaskStatusInProgress)
	if got := idsOf(s.ListWork(ctx, store.TaskStatusInProgress, store.TaskStatusCommitting)); !slices.Equal(got, parts[1:2]) {
		t.Errorf("at work are %v, want %v", got, parts[1:2])
	}
	if n := s.CountByStatus(store.TaskStatusInProgress); n != 1 {
		t.Errorf("%d agents work, want 1: a part takes a place", n)
	}
	all, _, err := s.ListTasksAndSeq(ctx, &store.Principal{Sub: "alice"}, false)
	if err != nil || len(all) != 5 {
		t.Errorf("the page gets %d tasks and parts (%v), want 5", len(all), err)
	}
	must(t, s.SetTaskArchived(ctx, s.lead, true))
	if all, _, err := s.ListTasksAndSeq(ctx, nil, false); err != nil || len(all) != 1 {
		t.Errorf("without the archive the page gets %d tasks and parts (%v), want 1", len(all), err)
	}
}

// The place of a new task is above those of the backlog, wherever the parts of others stand.
func TestParts_TakeNoPlaceInTheBacklog(t *testing.T) {
	s := newSplit(t)
	top, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "new"})
	must(t, err)
	must(t, s.MoveTask(t.Context(), s.other, &s.lead))
	if got, want := idsOf(s.ListTasks(t.Context(), true)), []uuid.UUID{top.ID, s.lead, s.other}; !slices.Equal(got, want) {
		t.Errorf("the backlog is %v, want %v", got, want)
	}
	if err := s.MoveTask(t.Context(), s.parts["last"], nil); !errors.Is(err, store.ErrMoveTask) {
		t.Errorf("moving a part: %v, want %v", err, store.ErrMoveTask)
	}
	if got := s.task(t, s.parts["last"]).Position; got != 2 {
		t.Errorf("the last part has the place %d, want 2", got)
	}
}

// The task has the number of its parts as they are now, and so it is after a restart.
func TestParts_CountedOnTheTask(t *testing.T) {
	s := newSplit(t)
	ctx := t.Context()
	want := func(when string, all, done, going int) {
		t.Helper()
		got := s.task(t, s.lead).Parts
		if got.All != all || got.Done != done || got.Going != going {
			t.Errorf("%s: %+v, want %d parts, %d done, %d going on", when, got, all, done, going)
		}
	}
	want("new, and the last waits for the others", 3, 0, 2)
	s.becomes(t, "first", store.TaskStatusDone)
	s.becomes(t, "second", store.TaskStatusWaiting)
	want("one waits", 3, 1, 0)
	s.becomes(t, "second", store.TaskStatusCommitting)
	want("it is merged", 3, 1, 1)
	s.becomes(t, "second", store.TaskStatusDone)
	want("the last can begin", 3, 2, 1)
	must(t, s.AccumulateSubAgentUsage(ctx, s.parts["first"], store.SandboxActivityImplementation, store.TaskUsage{CostUSD: 2, OutputTokens: 7}))
	must(t, s.AddWorked(ctx, s.parts["last"], 3*time.Second))
	s.open(t)
	want("after a restart", 3, 2, 1)
	if got := s.task(t, s.lead).Parts; got.Usage.CostUSD != 2 || got.Usage.OutputTokens != 7 || got.WorkedMS != 3000 {
		t.Errorf("the parts have used %+v, want what each has", got)
	}
	must(t, s.CancelTask(ctx, s.parts["last"]))
	want("one is cancelled", 2, 2, 0)
	if got := s.task(t, s.other).Parts; got != (store.PartsCount{}) {
		t.Errorf("the other task has %+v", got)
	}
}

// Who follows the tasks hears of the new count, once for each.
func TestParts_ANewCountIsTold(t *testing.T) {
	s := newSplit(t)
	id, changes := s.Subscribe()
	defer s.Unsubscribe(id)
	s.becomes(t, "first", store.TaskStatusInProgress) // it went on before
	s.becomes(t, "first", store.TaskStatusDone)
	var told []int
	for len(changes) > 0 {
		if d := <-changes; d.Value.Task.ID == s.lead {
			told = append(told, d.Value.Task.Parts.Done)
		}
	}
	if !slices.Equal(told, []int{1}) {
		t.Errorf("told of %v done parts, want once of 1", told)
	}
}

// What becomes of the task becomes of its parts.
func TestParts_FollowTheTask(t *testing.T) {
	statuses := func(t *testing.T, s *split) (all []store.TaskStatus) {
		t.Helper()
		for _, p := range s.ListWork(t.Context()) {
			if p.IsPart() {
				all = append(all, p.Status)
			}
		}
		return all
	}
	begin := func(t *testing.T) *split {
		s := newSplit(t)
		s.becomes(t, "first", store.TaskStatusDone)
		s.becomes(t, "second", store.TaskStatusInProgress)
		must(t, s.ForceUpdateTaskStatus(t.Context(), s.lead, store.TaskStatusWaiting))
		return s
	}
	cancelled := []store.TaskStatus{store.TaskStatusDone, store.TaskStatusCancelled, store.TaskStatusCancelled}

	t.Run("cancelled", func(t *testing.T) {
		s, ctx := begin(t), t.Context()
		must(t, s.CancelTask(ctx, s.lead))
		if got := statuses(t, s); !slices.Equal(got, cancelled) {
			t.Errorf("the parts are %v, want %v", got, cancelled)
		}
	})
	t.Run("deleted and restored", func(t *testing.T) {
		s, ctx := begin(t), t.Context()
		must(t, s.AccumulateSubAgentUsage(ctx, s.parts["first"], store.SandboxActivityImplementation, store.TaskUsage{CostUSD: 2}))
		must(t, s.DeleteTask(ctx, s.lead, ""))
		if got := s.ListWork(ctx); len(got) != 1 || len(s.ListDeletedWork(ctx)) != 4 {
			t.Errorf("%d tasks and parts are left and %d deleted, want 1 and 4", len(got), len(s.ListDeletedWork(ctx)))
		}
		s.open(t)
		must(t, s.RestoreTask(ctx, s.lead))
		if got := s.PartsOf(ctx, s.lead); len(got) != 3 {
			t.Errorf("%d parts are back, want 3", len(got))
		}
		if got := s.task(t, s.lead).Parts; got.All != 3 || got.Done != 1 || got.Usage.CostUSD != 2 {
			t.Errorf("counted are %+v, want 3, 1 done, and what they have used", got)
		}
	})
	t.Run("begun again", func(t *testing.T) {
		s, ctx := begin(t), t.Context()
		must(t, s.AccumulateSubAgentUsage(ctx, s.parts["first"], store.SandboxActivityImplementation, store.TaskUsage{CostUSD: 2}))
		must(t, s.ResetTaskForRetry(ctx, s.lead, "again", false))
		if got := s.PartsOf(ctx, s.lead); len(got) != 3 || got[1].Status != store.TaskStatusInProgress {
			t.Errorf("going on, the task has %d parts, want 3 as they were", len(got))
		}
		must(t, s.ForceUpdateTaskStatus(ctx, s.lead, store.TaskStatusWaiting))
		must(t, s.ResetTaskForRetry(ctx, s.lead, "again", true))
		if got := statuses(t, s); !slices.Equal(got, cancelled) {
			t.Errorf("from the start, the parts are %v, want %v", got, cancelled)
		}
		if got := s.PartsOf(ctx, s.lead); len(got) != 0 {
			t.Errorf("from the start, the task has %d parts, want none", len(got))
		}
		if got := s.task(t, s.lead).Parts; got.All != 0 || got.Usage.CostUSD != 2 {
			t.Errorf("counted are %+v, want none and what they have used", got)
		}
	})
}

// A part that comes after one that was cancelled does not begin without its work.
func TestParts_ACancelledOneStaysInTheWay(t *testing.T) {
	s := newSplit(t)
	s.becomes(t, "second", store.TaskStatusDone)
	must(t, s.CancelTask(t.Context(), s.parts["first"]))
	if ok, err := s.AreDependenciesSatisfied(t.Context(), s.parts["last"]); err != nil || ok {
		t.Errorf("the last part can begin: %t, %v", ok, err)
	}
}

// Nothing is deleted when a part of it cannot be.
func TestParts_DeletedTogetherOrNotAtAll(t *testing.T) {
	disk, err := store.NewFilesystemBackend(t.TempDir())
	must(t, err)
	broken := &noMarks{FilesystemBackend: disk, left: 2}
	opened, err := storetest.NewStore(t, broken)
	must(t, err)
	s := &split{Store: opened, parts: map[string]uuid.UUID{}}
	lead, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "all of it"})
	must(t, err)
	s.lead = lead.ID
	s.add(t, "first")
	s.add(t, "second")
	if err := s.DeleteTask(t.Context(), s.lead, ""); !errors.Is(err, errDiskFull) {
		t.Fatalf("deleted with %v, want %v", err, errDiskFull)
	}
	again, err := storetest.NewStore(t, disk)
	must(t, err)
	if got := again.ListWork(t.Context()); len(got) != 3 {
		t.Errorf("after a restart there are %d tasks and parts, want all 3", len(got))
	}
}

// noMarks is a disk that has room for a number of blobs.
type noMarks struct {
	*store.FilesystemBackend

	left int
}

func (b *noMarks) SaveBlob(id uuid.UUID, key string, data []byte) error {
	if b.left == 0 {
		return errDiskFull
	}
	b.left--
	return b.FilesystemBackend.SaveBlob(id, key, data)
}
