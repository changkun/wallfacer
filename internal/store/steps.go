// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
)

// StepOutcome is how a turn of an agent has ended.
type StepOutcome string

// The ends of a turn.
const (
	StepDone      StepOutcome = "done"
	StepPassed    StepOutcome = "passed"     // the agent has judged the work, and it holds
	StepNotPassed StepOutcome = "not_passed" // it does not
	StepFailed    StepOutcome = "failed"
	StepStopped   StepOutcome = "stopped" // by a person, or because the server ended
)

// StepRun is one turn of an agent on a task.
type StepRun struct {
	Agent string `json:"agent"`          // its short name, see agents.Role
	Name  string `json:"name,omitempty"` // its title at that time
	Turn  int    `json:"turn"`
	// From is the agent that has sent the work back or handed it on, if one has.
	From    string    `json:"from,omitempty"`
	Started time.Time `json:"started,omitzero"`
	Ended   time.Time `json:"ended,omitzero"`
	// Outcome is empty while the agent works.
	Outcome StepOutcome `json:"outcome,omitempty"`
}

// Conversation is where an agent goes on with what it has said and heard.
type Conversation struct {
	ID string     `json:"id"`
	On harness.ID `json:"on,omitempty"` // the only one that knows it
	// Chosen is what a person had chosen for the agent when the conversation began.
	Chosen harness.Choice `json:"chosen,omitzero"`
	// Told is a hash of what the agent was told about the evidence that it hands in. It is told
	// again when that is something else by now.
	Told string `json:"told,omitempty"`
}

// mostSteps is how many turns a task keeps in Steps, the last ones.
const mostSteps = 200

// BeginStep stores that an agent has begun a turn.
func (s *Store) BeginStep(_ context.Context, id uuid.UUID, step StepRun) error {
	return s.mutateTask(id, func(t *Task) error {
		step.Started = time.Now().UTC()
		t.Steps = append(t.Steps, step)
		if more := len(t.Steps) - mostSteps; more > 0 {
			t.Steps = slices.Delete(t.Steps, 0, more)
		}
		return nil
	})
}

// EndStep stores how the turn of an agent has ended.
func (s *Store) EndStep(_ context.Context, id uuid.UUID, turn int, outcome StepOutcome) error {
	return s.mutateTask(id, func(t *Task) error {
		for i := range t.Steps {
			if t.Steps[i].Turn == turn {
				t.Steps[i].Ended, t.Steps[i].Outcome = time.Now().UTC(), outcome
			}
		}
		return nil
	})
}

// StopSteps ends the turns that the server has not seen the end of.
func (s *Store) StopSteps(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		for i := range t.Steps {
			if t.Steps[i].Outcome == "" {
				t.Steps[i].Outcome = StepStopped
			}
		}
		return nil
	})
}

// KeepConversation stores where an agent goes on. One without an ID is forgotten.
func (s *Store) KeepConversation(_ context.Context, id uuid.UUID, agent string, c Conversation) error {
	return s.mutateTask(id, func(t *Task) error {
		if c.ID == "" {
			delete(t.Conversations, agent)
			return nil
		}
		if t.Conversations == nil {
			t.Conversations = map[string]Conversation{}
		}
		t.Conversations[agent] = c
		return nil
	})
}

// SetTestResult stores what a test in the workflow of a task has found.
func (s *Store) SetTestResult(_ context.Context, id uuid.UUID, verdict string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.LastTestResult = verdict
		return nil
	})
}
