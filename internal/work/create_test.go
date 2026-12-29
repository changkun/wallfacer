// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package work_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

func (b *bench) create(by store.Trigger, then work.Then, tasks int) ([]store.Task, error) {
	opts := make([]store.TaskCreateOptions, tasks)
	for i := range opts {
		opts[i].Prompt = "Write a parser"
	}
	return b.Create(b.t.Context(), by, then, opts...)
}

func TestCreate_PutsATaskWhereItIsToBe(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		then    work.Then
		status  store.TaskStatus
		heard   []string
		history []string
	}{
		"wait": {
			work.Wait, store.TaskStatusBacklog,
			[]string{" to backlog by user"},
			[]string{" to backlog by user"},
		},
		"start": {
			work.Start, store.TaskStatusInProgress,
			[]string{" to backlog by user", "backlog to in_progress by user", "runs"},
			[]string{" to backlog by user", "backlog to in_progress by user"},
		},
		"run": {
			work.Run, store.TaskStatusInProgress,
			[]string{" to in_progress by user", "runs"},
			[]string{" to in_progress by user"},
		},
		"accept": {
			work.Accept, store.TaskStatusCommitting,
			[]string{" to backlog by user", "backlog to committing by user", "lands"},
			[]string{" to backlog by user", "backlog to committing by user"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			made, err := b.create(store.TriggerUser, tc.then, 1)
			must(t, err)
			if len(made) != 1 || made[0].Status != tc.status || b.now(made[0].ID).Status != tc.status {
				t.Fatalf("made %+v, want one that is %s", made, tc.status)
			}
			b.heard(tc.heard...)
			b.wantHistory(made[0].ID, tc.history...)
		})
	}
}

// What has no place stays in the backlog, which is no fault. What is to run at once needs none.
func TestCreate_StartsAsManyAsThereIsRoomFor(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		by   store.Trigger
		then work.Then
		set  func(*bench)
		want int
	}{
		"by a person":                       {store.TriggerUser, work.Start, func(b *bench) { b.most, b.agents.most = 2, 1 }, 2},
		"by itself":                         {store.TriggerAutoPromote, work.Start, func(b *bench) { b.most, b.agents.most = 2, 1 }, 1},
		"by itself, while no agent can run": {store.TriggerAutoPromote, work.Start, func(b *bench) { b.agents.broken = true }, 0},
		"at once":                           {store.TriggerSystem, work.Run, func(b *bench) { b.most, b.agents.most = 0, 1 }, 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t)
			tc.set(b)
			made, err := b.create(tc.by, tc.then, 3)
			must(t, err)
			started := 0
			for _, task := range made {
				if task.Status == store.TaskStatusInProgress {
					started++
				}
			}
			if started != tc.want || len(made) != 3 {
				t.Errorf("%d of %d tasks have started, want %d of 3", started, len(made), tc.want)
			}
		})
	}
}

// A task that was made is returned, also when it could not get further.
func TestCreate_OnAFullDisk(t *testing.T) {
	t.Parallel()
	for _, then := range []work.Then{work.Wait, work.Start, work.Run, work.Accept} {
		b := newBench(t)
		b.disk.fullAfter(0)
		made, err := b.create(store.TriggerUser, then, 1)
		b.refused(err, errFull)
		if len(made) != 0 {
			t.Errorf("%d tasks were made", len(made))
		}
		if then == work.Wait {
			continue
		}
		b.disk.fullAfter(1)
		made, err = b.create(store.TriggerUser, then, 1)
		b.heard(" to backlog by user")
		b.refused(err, errFull)
		if len(made) != 1 || made[0].Status != store.TaskStatusBacklog {
			t.Errorf("then %d: made %+v", then, made)
		}
	}
}
