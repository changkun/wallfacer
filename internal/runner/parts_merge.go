// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// workOfLead names to the agent of a part what its work has to fit.
const workOfLead = "the work of the lead"

// mergeParts brings the work of the parts of a task that has passed into the working copies of the
// task, one part after the other, and returns at once. While an agent works there nothing is
// merged. The end of its run asks again.
func (r *Runner) mergeParts(lead uuid.UUID) {
	if len(r.taskStore(lead).PartsToMerge(r.shutdownCtx, lead)) == 0 {
		return
	}
	r.taskBackground("merge", lead, func() {
		t := r.record(lead)
		for _, part := range t.store.PartsToMerge(t.ctx, lead) {
			if r.shutdownCtx.Err() != nil || !r.mergePart(t, part.ID) {
				return // the next start goes on
			}
		}
	})
}

// mergeWhatPassed merges the parts of all tasks of a workspace that a server has not come to.
func (r *Runner) mergeWhatPassed(ctx context.Context, h home) {
	leads := map[uuid.UUID]bool{}
	for _, part := range h.store.ListWork(ctx, store.TaskStatusCommitting) {
		if part.IsPart() && !leads[part.Part.Lead] {
			leads[part.Part.Lead] = true
			r.mergeParts(part.Part.Lead)
		}
	}
}

// A partMerge is one part on its way into the working copies of its lead. Nothing moves there before
// its work fits in all folders.
type partMerge struct {
	taskRecord // of the part
	r          *Runner
	lead       taskRecord
	part, task *store.Task
	shares     []*share // the copies of the part, whose base is the last commit of the lead
}

// mergePart merges a part. It reports false when no part of the task can be merged now.
func (r *Runner) mergePart(lead taskRecord, id uuid.UUID) (goesOn bool) {
	t := r.recordIn(lead.store, id)
	defer r.copies.Lock(id)()
	defer r.copies.Lock(lead.id)()
	part, err := t.read()
	if err != nil || part.Status != store.TaskStatusCommitting {
		return err == nil // it was given up meanwhile
	}
	task, err := lead.read()
	if err != nil || task.Status == store.TaskStatusInProgress || task.Status.IsFinished() || task.IsStopped() {
		return false
	}
	m := &partMerge{taskRecord: t, r: r, lead: lead, part: part, task: task}
	err = m.merge(r.shutdownCtx)
	if r.shutdownCtx.Err() != nil {
		return false
	}
	first, ofLead := errors.AsType[*unready](err)
	back, ofPart := errors.AsType[*toAgent](err)
	switch {
	case ofLead:
		m.waitForLead(first)
		return false
	case ofPart:
		t.note(back.note)
		t.check("that a part comes back", t.store.ReturnPart(t.ctx, id, back.Text, m.bases(), constants.MaxLandingReturns))
	case err != nil:
		m.block(err)
	}
	return true
}

func (m *partMerge) merge(ctx context.Context) error {
	if err := m.open(ctx); err != nil {
		return err
	}
	for _, p := range m.shares {
		if err := m.fit(ctx, p); err != nil {
			return err
		}
	}
	for _, p := range m.shares {
		if err := m.move(p); err != nil {
			return err
		}
	}
	return m.end()
}

// open puts the copies of both in order, as they can be when a server has stopped, and finds the
// commits that the work has to fit. What the agent of the lead has left without a commit gets one,
// so that nothing of it can be lost.
func (m *partMerge) open(ctx context.Context) error {
	for _, folder := range slices.Sorted(maps.Keys(m.task.WorktreePaths)) {
		dir := m.part.WorktreePaths[folder]
		if dir == "" { // the workspace has got the folder since the part has begun
			continue
		}
		p := &share{folder: folder, worktree: dir, plain: foldercopy.Is(dir), target: workOfLead, branch: m.part.BranchName}
		m.shares = append(m.shares, p)
		if err := errors.Join(m.r.readyCopy(m.lead, m.task, folder), m.r.readyCopy(m.taskRecord, m.part, folder)); err != nil {
			return err
		}
		if err := gitbranch.Abandon(ctx, dir); err != nil { // half a rebase of this
			return err
		}
	}
	if err := m.r.commitAll(ctx, m.task, m.task.Label()); err != nil {
		return err
	}
	for _, p := range m.shares {
		if p.plain {
			continue
		}
		var err error
		if p.base, err = m.r.place.Copy(p.folder, m.ofLead(p).Dir).Deliver(ctx); err != nil {
			return err
		}
	}
	return nil
}

// ofLead returns the working copy of the lead for the folder of a share.
func (m *partMerge) ofLead(p *share) workcopy.Copy {
	return workcopy.Copy{Folder: p.folder, Dir: m.task.WorktreePaths[p.folder]}
}

// bases returns the commits of the lead that the work has to fit, by folder.
func (m *partMerge) bases() map[string]string {
	bases := map[string]string{}
	for _, p := range m.shares {
		if p.base != "" {
			bases[p.folder] = p.base
		}
	}
	return bases
}

// fit puts the work of the part in one folder on that of the lead, in the copy of the part. The
// error is a [*toAgent] when its agent has to bring the two together.
func (m *partMerge) fit(ctx context.Context, p *share) (err error) {
	if !p.plain {
		return m.r.rebase(ctx, p)
	}
	if p.changes, err = foldercopy.Compare(p.worktree, m.ofLead(p).Dir); err != nil || len(p.changes.Clash) == 0 {
		return err
	}
	return p.clash(workOfLead, fmt.Sprintf("Files in %s were also changed by another part or by the lead: %s. The agent merges both.", p.name(), few(p.changes.Clash)))
}

// move brings the copy of the lead in one folder to the work of the part, which fits everywhere.
// What moves is on record before, for a server that stops in between.
func (m *partMerge) move(p *share) (err error) {
	if p.plain {
		return m.apply(p)
	}
	if p.tip, err = m.r.place.Copy(p.folder, p.worktree).Deliver(m.ctx); err != nil || p.tip == p.base {
		return err
	}
	if err := m.landedIn(p.folder, store.LandedCommits{Base: p.base, Tip: p.tip}); err != nil {
		return err
	}
	return m.ofLead(p).Forward(m.ctx, p.tip)
}

// apply is move for a folder without git, whose copies have nothing in common but their files.
func (m *partMerge) apply(p *share) error {
	if p.changes.Empty() {
		return nil
	}
	diff, err := copyDiff(m.ctx, p.worktree)
	if err != nil {
		return err
	}
	if err := m.landedIn(p.folder, store.LandedCommits{Diff: diff}); err != nil {
		return err
	}
	if err := p.changes.Apply(); err != nil {
		return err
	}
	change, err := stageWorktree(m.ctx, p.folder, m.ofLead(p).Dir)
	if err != nil || change == nil {
		return err
	}
	return change.commit(m.ctx, m.part.Label())
}

// end stores that the work of the part is with that of the lead, and removes its copies.
func (m *partMerge) end() error {
	part, err := m.read()
	if err != nil {
		return err
	}
	changed := len(part.CommitHashes)+len(part.SnapshotDiffs) > 0
	if changed {
		m.lead.evidenceIsOld()
		if err := m.r.captureTaskCommits(m.ctx, m.lead.id, m.task.Turns); err != nil {
			return err
		}
	}
	if err := m.store.PartMerged(m.ctx, m.id, changed); err != nil {
		return err
	}
	m.r.cleanupWorktrees(m.taskRecord, part.WorktreePaths, part.BranchName)
	return nil
}

// waitForLead has the agent of the lead put right what keeps the work of parts away from its own.
func (m *partMerge) waitForLead(first *unready) {
	m.lead.note(first.note)
	_, err := m.store.Post(m.ctx, m.lead.id, store.Message{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutMerge,
		Text: "A part of your task is done, and its work is put on your last commit. But " + first.text,
	})
	m.lead.check("what keeps a part from being merged", err)
}

// block leaves it to the lead what becomes of a part whose work cannot be merged for a reason that
// its agent has nothing to do with.
func (m *partMerge) block(why error) {
	if errors.Is(why, store.ErrNotLanding) { // it was given up in the last moment
		return
	}
	logger.Runner.Error("a part is not merged", "task", m.lead.id, "part", m.part.Part.Name, "error", why)
	m.event(store.EventTypeError, map[string]string{"error": fmt.Sprintf("The work could not be merged into the task: %v", why)})
	m.check("that a part is not merged", m.store.BlockPart(m.ctx, m.id, "Your work could not be merged into that of the lead: "+lastPart(why.Error(), longestRefusal), m.bases()))
}
