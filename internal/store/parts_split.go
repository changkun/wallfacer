// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// A Split is a change of how the work of a task is split, as its agent has asked for it.
type Split struct {
	Turn   int
	Why    string
	Add    []TaskCreateOptions // of the kind TaskKindPart
	Change []PartChange
	Cancel []uuid.UUID
}

// A PartChange is what a part is from now on. The part can have begun since somebody has looked at
// it, so the store decides what of this still counts, see [Store.SplitWork].
type PartChange struct {
	ID               uuid.UUID
	Prompt, Criteria string
	FlowID           string
	DependsOn        []string
	Part             Part
}

// SplitWork gives a task new parts, changes some that it has, and cancels others. Of a part that
// no agent has begun with everything can change. One that goes on hears what it has to do now,
// and one that stands still goes on with it, on what it is to run on from now on. One that is over
// stays as it is. The caller ends the agents of the cancelled ones.
//
// New parts are there together or not at all. The same change again does nothing.
func (s *Store) SplitWork(ctx context.Context, lead uuid.UUID, split Split) error {
	change := PlanChange{Turn: split.Turn, At: time.Now(), Why: split.Why}
	if len(split.Add) > 0 {
		added, err := s.CreateTasks(ctx, split.Add)
		if err != nil {
			return fmt.Errorf("add parts: %w", err)
		}
		for _, part := range added {
			change.Added = append(change.Added, part.Part.Name)
		}
	}
	for _, c := range split.Change {
		switch changed, err := s.changePart(lead, c); {
		case err != nil:
			return fmt.Errorf("change the part %q: %w", c.Part.Name, err)
		case changed:
			change.Changed = append(change.Changed, c.Part.Name)
		}
	}
	return s.cancelParts(ctx, lead, split.Cancel, change)
}

// cancelParts ends parts that their lead does without, and keeps how the plan has changed.
func (s *Store) cancelParts(ctx context.Context, lead uuid.UUID, ids []uuid.UUID, change PlanChange) error {
	var cancel []Task
	for _, part := range s.PartsOf(ctx, lead) {
		if slices.Contains(ids, part.ID) && !part.Status.IsFinished() {
			cancel = append(cancel, part)
			change.Cancelled = append(change.Cancelled, part.Part.Name)
		}
	}
	if len(change.Added)+len(change.Changed)+len(cancel) == 0 {
		return nil
	}
	// First the lead: it is not told of what it has cancelled itself.
	err := s.mutateTask(lead, func(t *Task) error {
		t.Plan = append(t.Plan, change)
		for i := range cancel {
			cancel[i].Status = TaskStatusCancelled
			t.Told = append(t.Told, cancel[i].news())
		}
		return nil
	})
	for _, part := range cancel {
		if err == nil {
			err = s.ForceUpdateTaskStatus(ctx, part.ID, TaskStatusCancelled)
		}
	}
	if err != nil {
		return fmt.Errorf("cancel parts: %w", err)
	}
	return nil
}

// HasBegun reports whether an agent has worked on a part, or does.
func (t *Task) HasBegun() bool { return t.Status != TaskStatusBacklog || t.StartedAt != nil }

// errSame leaves a part as it is.
var errSame = errors.New("nothing changes")

func (s *Store) changePart(lead uuid.UUID, c PartChange) (changed bool, err error) {
	err = s.mutateTask(c.ID, func(t *Task) error {
		if !t.isOf(lead) || t.Status.IsFinished() {
			return errSame
		}
		if !t.HasBegun() {
			return t.become(c)
		}
		stands, isNew := !s.goes(t), t.Prompt != c.Prompt || t.Criteria != c.Criteria
		if !stands && !isNew {
			return errSame
		}
		t.Prompt, t.Criteria = c.Prompt, c.Criteria
		if stands {
			t.FlowID, t.Part.Small = c.FlowID, c.Part.Small
		}
		t.put(Message{ID: uuid.New(), From: s.tasks[lead].asSenderTo(t), About: AboutPlan, Text: sayChange(c, isNew), Sent: time.Now()})
		return nil
	})
	if errors.Is(err, errSame) {
		return false, nil
	}
	return err == nil, err
}

// become changes a part that no agent has begun with.
func (t *Task) become(c PartChange) error {
	if t.Prompt == c.Prompt && t.Criteria == c.Criteria && t.FlowID == c.FlowID && slices.Equal(t.DependsOn, c.DependsOn) && *t.Part == c.Part && !t.IsStopped() {
		return errSame
	}
	t.Prompt, t.Criteria, t.FlowID, t.DependsOn, *t.Part = c.Prompt, c.Criteria, c.FlowID, c.DependsOn, c.Part
	t.FailureCategory = "" // it can have been stopped before it began
	return nil
}

// sayChange tells the agent of a part that has begun what its lead has changed. Its requirements
// it is told with its evidence.
func sayChange(c PartChange, isNew bool) string {
	if !isNew {
		return "Go on with your part."
	}
	return "Your part has changed. Go on with this in place of what you were told before:\n\n" + c.Prompt
}
