// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/look"
)

// A Landing is the way of accepted work onto its targets. A task has one from
// the moment that its work is accepted until all of it is there, also while its
// agent resolves a conflict or answers what the host says. The tasks that are
// TaskStatusCommitting are the line, in the order of AcceptedAt.
//
//ts:export
type Landing struct {
	AcceptedAt time.Time `json:"accepted_at"`
	// ByAutomation is set when no person has accepted the work.
	ByAutomation bool `json:"by_automation,omitzero"`
	// Step is the one that runs. It is empty while the task waits for its turn.
	Step LandingStep `json:"step,omitempty"`
	// In is how the landing stands, by folder.
	In map[string]LandingIn `json:"in,omitempty"`
	// Message is the commit message, when a person has written it.
	Message string `json:"message,omitempty"`
	// LookedAt has the changes that the person has looked at, because the workspace asks
	// for it.
	LookedAt []look.File `json:"looked_at,omitempty"`
	// InPull are the folders whose work the person wants in a pull request, whatever the
	// workspace has chosen.
	InPull []string `json:"in_pull,omitempty"`
	// Commit are the changes of the person that kept the work from its target, and that the
	// person has asked to have committed. It is empty as soon as that is done, so that what
	// they change afterwards is not.
	Commit []UncommittedFiles `json:"commit,omitempty"`
	// Conflict is the one that the agent was told to resolve. What it has made of it is held
	// against this before the work goes on.
	Conflict *LandingConflict `json:"conflict,omitzero"`
	// Returned is how often the agent was told that the work does not land.
	Returned int `json:"returned,omitzero"`
	// OnHost is set when the work is in pull requests, and the host has the last
	// word. The task waits until they are merged. When its agent has changed the
	// work after that, it goes there again without being accepted anew.
	OnHost bool `json:"on_host,omitzero"`
	// ByMerge is set when only a merge on the host has accepted the work. What was
	// not in the pull request still waits for its person.
	ByMerge bool `json:"by_merge,omitzero"`
	// Stop is why the work has left the line for a person to decide. The task
	// waits then, and has no place in the line.
	Stop *LandingStop `json:"stop,omitzero"`
}

// LandingIn is how a landing stands in one folder.
//
//ts:export
type LandingIn struct {
	// Place is the one in the line of the repository, from 1.
	Place int `json:"place,omitzero"`
	// Held is set while the line of the repository stands still, because a person
	// has to answer a question about its branches or the remote does not answer.
	Held bool `json:"held,omitzero"`
	// Base and Tip are what is about to be published: the commit that the work was
	// put on, and its last one. After a server that was stopped they tell whether
	// the target has the work.
	Base string `json:"base,omitempty"`
	Tip  string `json:"tip,omitempty"`
	// Done is set when the folder has the work, while others still wait for it.
	Done bool `json:"done,omitzero"`
}

// LandingConflict is work that did not fit on what others have done.
//
//ts:export
type LandingConflict struct {
	Folder string `json:"folder"`
	Work   string `json:"work"` // the last commit of the work, as it was
	With   string `json:"with"` // the commit that it was to be put on
	// Files are the ones that git has named.
	Files []string `json:"files,omitempty"`
}

func (c *LandingConflict) clone() *LandingConflict {
	if c == nil {
		return nil
	}
	return &LandingConflict{Folder: c.Folder, Work: c.Work, With: c.With, Files: slices.Clone(c.Files)}
}

// LandingStep is what is done with accepted work.
//
//ts:export
type LandingStep string

// The steps of a landing, in their order.
const (
	StepCommit  LandingStep = "commit"  // the changes of the worktree become commits
	StepBase    LandingStep = "base"    // the commit is found that the work is put on
	StepRebase  LandingStep = "rebase"  // the work is put on it
	StepCheck   LandingStep = "check"   // the hooks of the workspace run on the result
	StepPublish LandingStep = "publish" // others get it
	StepHere    LandingStep = "here"    // the folder of the person gets it
)

// LandingStop is why accepted work has left the line.
//
//ts:export
type LandingStop struct {
	Problem LandingProblem `json:"problem"`
	Text    string         `json:"text"`             // a sentence for the person
	Detail  string         `json:"detail,omitempty"` // what git or a command said
	// Uncommitted is all that keeps the work from its target, when committing it is enough.
	Uncommitted []UncommittedFiles `json:"uncommitted,omitempty"`
}

// UncommittedFiles are files in a folder of the person that they have changed since the last
// commit.
//
//ts:export
type UncommittedFiles struct {
	Folder string   `json:"folder"`
	Files  []string `json:"files"` // relative to the folder
}

func cloneUncommitted(in []UncommittedFiles) []UncommittedFiles {
	out := slices.Clone(in)
	for i := range out {
		out[i].Files = slices.Clone(out[i].Files)
	}
	return out
}

// LandingProblem tells the reasons apart why work does not land.
//
//ts:export
type LandingProblem string

// The problems that a person decides about.
const (
	ProblemMessage  LandingProblem = "message"    // no commit message could be written; a person can
	ProblemCommit   LandingProblem = "commit"     // git does not take the commit
	ProblemConflict LandingProblem = "conflict"   // the agent could not resolve it
	ProblemResolved LandingProblem = "resolved"   // the agent did, and a person has to look at how
	ProblemCheck    LandingProblem = "check"      // the agent could not make it pass
	ProblemInTheWay LandingProblem = "in_the_way" // changes in the folder of the person
	ProblemRefused  LandingProblem = "refused"    // the remote has a rule against it
	ProblemHost     LandingProblem = "host"       // there can be no pull request
	ProblemClosed   LandingProblem = "closed"     // the pull request was, without a merge
	ProblemMerged   LandingProblem = "merged"     // the pull request was, without the last changes
	ProblemLook     LandingProblem = "look"       // a person has to look at some of the changes first
	ProblemReview   LandingProblem = "review"     // agents have to look at the work as it is first
	ProblemHooks    LandingProblem = "hooks"      // a person has to allow the hooks of a repository first
	ProblemChanged  LandingProblem = "changed"    // the agent has changed what automation accepted, and not checked it again
	ProblemLost     LandingProblem = "lost"       // the worktree or the target is gone
	ProblemOther    LandingProblem = "other"
)

func (l *Landing) clone() *Landing {
	if l == nil {
		return nil
	}
	c := *l
	c.In, c.LookedAt, c.InPull = maps.Clone(l.In), slices.Clone(l.LookedAt), slices.Clone(l.InPull)
	c.Commit = cloneUncommitted(l.Commit)
	c.Conflict = l.Conflict.clone()
	if l.Stop != nil {
		stop := *l.Stop
		stop.Uncommitted = cloneUncommitted(stop.Uncommitted)
		c.Stop = &stop
	}
	return &c
}

// hasArrived reports whether a folder has the work, while others may not.
func (l *Landing) hasArrived() bool {
	for _, in := range l.In {
		if in.Done {
			return true
		}
	}
	return false
}

// followLanding keeps the landing of a task in step with its status: it begins
// when the work is accepted, goes on while the agent works on a conflict, and is
// over in every other status, except that a task which waits keeps the reason: for
// its person, or for the host.
func (t *Task) followLanding() {
	stopped := t.Landing != nil && t.Landing.Stop != nil
	switch t.Status {
	case TaskStatusCommitting:
		if t.Landing == nil || stopped {
			t.Landing = &Landing{AcceptedAt: time.Now()}
		}
	case TaskStatusInProgress:
		if stopped {
			t.Landing = nil
		}
	case TaskStatusWaiting:
		if !stopped && !t.IsOnHost() {
			t.Landing = nil
		}
	default:
		t.Landing = nil
	}
}

// lands reports whether the work goes on to land as soon as the agent has ended
// its turn.
func (t *Task) lands() bool {
	return t.Landing != nil && t.Landing.Stop == nil
}

// IsOnHost reports whether the work of the task is in pull requests, where the
// host has the last word about it. No automation changes it then.
func (t *Task) IsOnHost() bool { return t.Landing != nil && t.Landing.OnHost }

// WaitsForHost reports whether the host is the only one the task waits for. When a
// landing has stopped, it waits for its person.
func (t *Task) WaitsForHost() bool {
	return t.Status == TaskStatusWaiting && t.IsOnHost() && t.Landing.Stop == nil
}

// hearPerson takes back that the work was accepted, because what the person has
// said may change it. In a pull request that is looked at again there.
func (t *Task) hearPerson() {
	if !t.IsOnHost() {
		t.Landing = nil
	}
}

var (
	// ErrNotWaiting is returned for a task that does not wait for its person.
	ErrNotWaiting = errors.New("the task does not wait")
	// ErrNotLanded is returned for a task whose hooks after the landing do not wait.
	ErrNotLanded = errors.New("nothing of the task waits for its landing any more")
	// ErrNotLanding is returned for a task that is not in the line any more.
	ErrNotLanding = errors.New("the work of the task does not land")
	// ErrPublished is returned for a task whose work others may have by now.
	ErrPublished = errors.New("the work of the task is being published")
)

// Acceptance is that the work of a task is good enough to land.
type Acceptance struct {
	By       Trigger
	Message  string             // the commit message of a person, or empty
	LookedAt []look.File        // see [Landing.LookedAt]
	InPull   []string           // see [Landing.InPull]
	Commit   []UncommittedFiles // see [Landing.Commit]
}

// Accept puts the work of a task that waits at the end of the line. Work that waits for
// the host was accepted before, and stays accepted as it was. It returns ErrNotWaiting
// for a task that does not wait.
func (s *Store) Accept(ctx context.Context, id uuid.UUID, a Acceptance) error {
	return s.enterLine(ctx, id, TaskStatusWaiting, a)
}

// AcceptUnstarted is Accept for a task in the backlog that has work without an agent
// having begun with it. It returns ErrNotWaiting for one that is not there any more.
func (s *Store) AcceptUnstarted(ctx context.Context, id uuid.UUID, trigger Trigger) error {
	return s.enterLine(ctx, id, TaskStatusBacklog, Acceptance{By: trigger})
}

func (s *Store) enterLine(ctx context.Context, id uuid.UUID, from TaskStatus, a Acceptance) error {
	err := s.mutateTask(id, func(t *Task) error {
		if t.Status != from {
			return ErrNotWaiting
		}
		landing := &Landing{AcceptedAt: time.Now(), ByAutomation: a.By != TriggerUser, Message: a.Message, LookedAt: a.LookedAt, InPull: a.InPull, Commit: a.Commit}
		if t.WaitsForHost() {
			landing.ByAutomation, landing.LookedAt, landing.InPull = t.Landing.ByAutomation, t.Landing.LookedAt, t.Landing.InPull
		}
		t.Landing = landing
		t.enter(TaskStatusCommitting)
		return nil
	})
	if err == nil {
		s.recordChange(ctx, id, from, TaskStatusCommitting, a.By)
	}
	return err
}

// leaveLine has a task that lands go to another status.
func (s *Store) leaveLine(ctx context.Context, id uuid.UUID, trigger Trigger, leave func(*Task) error) error {
	var to TaskStatus
	err := s.setStatus(id, func(t *Task) error {
		if t.Status != TaskStatusCommitting {
			return ErrNotLanding
		}
		err := leave(t)
		to = t.Status
		return err
	})
	if err == nil {
		s.recordChange(ctx, id, TaskStatusCommitting, to, trigger)
	}
	return err
}

// TakeOut takes a task out of the line on behalf of its person. The task waits
// again. Once its work is being published it is too late.
func (s *Store) TakeOut(ctx context.Context, id uuid.UUID) error {
	return s.leaveLine(ctx, id, TriggerUser, func(t *Task) error {
		if t.Landing.Step == StepPublish || t.Landing.Step == StepHere || t.Landing.hasArrived() {
			return ErrPublished
		}
		t.enter(TaskStatusWaiting)
		return nil
	})
}

// StopLanding hands a task that lands to its person, with the reason.
func (s *Store) StopLanding(ctx context.Context, id uuid.UUID, why LandingStop) error {
	return s.stopLanding(ctx, id, why, nil)
}

func (s *Store) stopLanding(ctx context.Context, id uuid.UUID, why LandingStop, held *HeldHooks) error {
	return s.leaveLine(ctx, id, TriggerSystem, func(t *Task) error {
		t.Landing.Step, t.Landing.In, t.Landing.Stop, t.HeldHooks = "", nil, &why, held
		t.enter(TaskStatusWaiting)
		return nil
	})
}

// ReturnToAgent hands a task that lands to its agent, who is told m, which is about a conflict or
// about something else. With comesBack the task has its old place in the line when the agent is
// finished, unless a person has said something in the meantime. Without it a person has to accept
// the work again.
func (s *Store) ReturnToAgent(ctx context.Context, id uuid.UUID, m Message, about *LandingConflict, comesBack bool) error {
	return s.leaveLine(ctx, id, TriggerFeedback, func(t *Task) error {
		m.ID, m.Sent, m.Turn = uuid.New(), time.Now(), 0
		t.put(m)
		t.Landing.Step, t.Landing.In, t.Landing.Conflict = "", nil, about
		t.Landing.Returned++
		if !comesBack {
			t.Landing = nil
		}
		t.goOn()
		return nil
	})
}

// Following is what comes after the work of a task has landed: runs of hooks that begin now, or
// hooks that its person has to allow first.
type Following struct {
	Runs []HookRun
	Held *HeldHooks
}

// Landed ends the way of a task whose work is on all of its targets. What comes next is stored in
// the same step, so that a server which ends before it begins leaves a trace of it.
func (s *Store) Landed(ctx context.Context, id uuid.UUID, next Following) error {
	var gone []HookRun
	err := s.leaveLine(ctx, id, TriggerSystem, func(t *Task) error {
		t.enter(TaskStatusDone)
		gone = t.follow(next)
		return nil
	})
	if err == nil {
		s.dropHookOutputs(id, gone...)
	}
	return err
}

// GoOnAfterLanding stores what comes next for a task whose work has landed while its hooks were
// not allowed yet. It returns ErrNotLanded for a task that does not wait for that.
func (s *Store) GoOnAfterLanding(_ context.Context, id uuid.UUID, next Following) error {
	var gone []HookRun
	err := s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusDone || t.HeldHooks == nil {
			return ErrNotLanded
		}
		gone = t.follow(next)
		return nil
	})
	if err == nil {
		s.dropHookOutputs(id, gone...)
	}
	return err
}

// follow returns the runs that are gone for those that come.
func (t *Task) follow(next Following) (gone []HookRun) {
	t.HeldHooks = next.Held
	for _, run := range next.Runs {
		if old := t.takeRun(run); old.ID != "" {
			gone = append(gone, old)
		}
	}
	return gone
}

// WaitForHost has a task wait until its pull requests are merged.
func (s *Store) WaitForHost(ctx context.Context, id uuid.UUID) error {
	return s.leaveLine(ctx, id, TriggerSystem, func(t *Task) error {
		t.Landing = &Landing{AcceptedAt: t.Landing.AcceptedAt, ByAutomation: t.Landing.ByAutomation, LookedAt: t.Landing.LookedAt, InPull: t.Landing.InPull, OnHost: true}
		t.enter(TaskStatusWaiting)
		return nil
	})
}

// HostHasDecided puts a task back into the line after its pull request was merged
// or closed. When somebody has opened it on the host, nobody has accepted the work here,
// but whoever merged it has. The task keeps news, the name of what was decided, with
// what was told of it. It returns ErrNotWaiting for a task that is at work.
func (s *Store) HostHasDecided(ctx context.Context, id uuid.UUID, news string) error {
	var from TaskStatus
	err := s.mutateTask(id, func(t *Task) error {
		if from = t.Status; from != TaskStatusWaiting && from != TaskStatusFailed {
			return ErrNotWaiting
		}
		if !t.IsOnHost() || t.Landing.Stop != nil {
			t.Landing = &Landing{AcceptedAt: time.Now(), OnHost: true, ByMerge: true}
		}
		t.Told = append(t.Told, news)
		t.enter(TaskStatusCommitting)
		return nil
	})
	if err == nil {
		s.recordChange(ctx, id, from, TaskStatusCommitting, TriggerSystem)
	}
	return err
}

// GiveUpLanding forgets that the work of a task was accepted, because the turn
// that was to make it land has not come to its end.
func (s *Store) GiveUpLanding(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.Status == TaskStatusInProgress {
			t.Landing = nil
		}
		return nil
	})
}

// changeLanding changes the landing of a task that is in the line.
func (s *Store) changeLanding(id uuid.UUID, change func(*Landing)) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.Status != TaskStatusCommitting {
			return ErrNotLanding
		}
		change(t.Landing)
		return nil
	})
}

// SetLandingStep stores the step that begins, or "" when the task waits for its
// turn. It returns ErrNotLanding when the task was taken out.
func (s *Store) SetLandingStep(_ context.Context, id uuid.UUID, step LandingStep) error {
	return s.changeLanding(id, func(l *Landing) { l.Step = step })
}

// SetPlaces stores the places of a task that lands, by folder.
func (s *Store) SetPlaces(_ context.Context, id uuid.UUID, places map[string]LandingIn) error {
	return s.changeLanding(id, func(l *Landing) {
		in := map[string]LandingIn{}
		for folder, p := range places {
			now := l.In[folder]
			now.Place, now.Held = p.Place, p.Held
			in[folder] = now
		}
		l.In = in
	})
}

// ChangesCommitted stores that the changes of the person are committed that kept a task from
// its target.
func (s *Store) ChangesCommitted(_ context.Context, id uuid.UUID) error {
	return s.changeLanding(id, func(l *Landing) { l.Commit = nil })
}

// SetLandingCommits stores what is about to be published from a folder.
func (s *Store) SetLandingCommits(_ context.Context, id uuid.UUID, folder, base, tip string) error {
	return s.changeLanding(id, func(l *Landing) {
		l.change(folder, func(in *LandingIn) { in.Base, in.Tip = base, tip })
	})
}

func (l *Landing) change(folder string, change func(*LandingIn)) {
	if l.In == nil {
		l.In = map[string]LandingIn{}
	}
	in := l.In[folder]
	change(&in)
	l.In[folder] = in
}

// LandedCommits is what a folder has got from a task, and the task that a part is of from the part.
type LandedCommits struct {
	Base string // the commit that the work was put on
	Tip  string // the last commit of the work, or empty when there was none to land
	Diff string // the change, where the folder does not have the commits
}

// LandedIn stores what a folder has got. What an earlier landing brought stays
// on record when this one had nothing to add.
func (s *Store) LandedIn(_ context.Context, id uuid.UUID, folder string, c LandedCommits) error {
	put := func(m *map[string]string, value string) {
		if value == "" {
			return
		}
		if *m == nil {
			*m = map[string]string{}
		}
		(*m)[folder] = value
	}
	return s.mutateTask(id, func(t *Task) error {
		if c.Tip != "" || t.CommitHashes[folder] == "" {
			put(&t.BaseCommitHashes, c.Base)
		}
		put(&t.CommitHashes, c.Tip)
		put(&t.SnapshotDiffs, c.Diff)
		if t.Status == TaskStatusCommitting {
			t.Landing.change(folder, func(in *LandingIn) { in.Done = true })
		}
		return nil
	})
}

// InLine is the place of a task in the line of one of its repositories.
type InLine struct {
	Task   uuid.UUID
	Folder string
	Target string // the branch; empty for a folder that is no repository
	Place  int    // from 1
	Held   bool   // see LandingIn
	Step   LandingStep
}

// Line returns the tasks that land, once for each of their folders and in the
// order of their places.
func (s *Store) Line(ctx context.Context) []InLine {
	accepted := map[uuid.UUID]time.Time{}
	var line []InLine
	for _, t := range s.ListTasksByStatus(ctx, TaskStatusCommitting) {
		accepted[t.ID] = t.Landing.AcceptedAt
		for folder, in := range t.Landing.In {
			line = append(line, InLine{t.ID, folder, t.Targets[folder], in.Place, in.Held, t.Landing.Step})
		}
	}
	slices.SortFunc(line, func(a, b InLine) int {
		return cmp.Or(cmp.Compare(a.Place, b.Place), accepted[a.Task].Compare(accepted[b.Task]), cmp.Compare(a.Folder, b.Folder))
	})
	return line
}
