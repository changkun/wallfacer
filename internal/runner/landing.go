// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// landing brings the accepted work of one task onto its targets. It waits for
// nobody: when something is in the way, it leaves the line and says to the agent
// or to the person what it is.
//
// It decides by what git has and not by what it has done, so it can begin at its
// first step again at any time.
type landing struct {
	taskRecord
	r        *Runner
	home     home
	task     *store.Task     // as it was accepted
	ctx      context.Context // ends when the task is taken out or the server stops
	cancel   context.CancelCauseFunc
	accepted time.Time
	repos    map[string]string // the repository of each folder, as repositoryOf names it
	places   map[string]store.LandingIn
	onHost   bool // the work is in pull requests, and nobody has accepted it anew since
	byMerge  bool // and nobody has accepted it but whoever has merged one of them

	// Under the lock of the line.
	ready   bool // the work is committed and waits for its turn
	yields  bool // others may land before it, although they were accepted later
	running bool
	syncs   bool // it brings a branch and that of its remote together
	late    bool // others may have the work by now
	again   bool // the task was accepted anew before this one was over
	turn    chan struct{}

	arrived bool          // a folder has the work, so the task cannot be taken out any more
	done    chan struct{} // closed when nothing works on the task any more
	taken   bool          // written before done is closed
}

func newLanding(r *Runner, h home, task store.Task) *landing {
	l := &landing{
		taskRecord: r.recordIn(h.store, task.ID), r: r, home: h, task: &task, accepted: task.Landing.AcceptedAt,
		onHost: task.Landing.OnHost, byMerge: task.Landing.ByMerge, syncs: task.Syncs != nil, repos: map[string]string{}, turn: make(chan struct{}), done: make(chan struct{}),
	}
	l.ctx, l.cancel = context.WithCancelCause(r.shutdownCtx)
	for folder := range task.WorktreePaths {
		l.repos[folder] = repositoryOf(l.ctx, folder)
	}
	return l
}

// tellPlaces stores the places of the task in the line, when they have changed.
func (l *landing) tellPlaces(places map[string]store.LandingIn) {
	if maps.Equal(places, l.places) {
		return
	}
	l.places = places
	if err := l.store.SetPlaces(l.ctx, l.id, places); err != nil && !errors.Is(err, store.ErrNotLanding) {
		l.check("the place in the line", err)
	}
}

// What a landing can end in, besides nil when all targets have the work.
type (
	// toAgent is a problem that the agent of the task can solve in a turn.
	toAgent struct {
		store.Message
		note   string // for the person
		detail string // what git or the command said, for the person
		// conflict is the one that it has to resolve, if it is about that.
		conflict *store.LandingConflict
		// looked is set when a person has to see the result before it lands.
		looked bool
		// before is when the same files had the same problem the last time, or zero.
		before time.Time
	}
	// toPerson is a problem that a person decides about.
	toPerson struct{ store.LandingStop }
)

func (e *toAgent) Error() string { return e.note }

func (e *toPerson) Error() string {
	if e.Detail != "" {
		return e.Text + " " + e.Detail
	}
	return e.Text
}

func forPerson(problem store.LandingProblem, err error, format string, args ...any) error {
	stop := store.LandingStop{Problem: problem, Text: fmt.Sprintf(format, args...)}
	if err != nil {
		stop.Detail = err.Error()
	}
	return &toPerson{stop}
}

func (l *landing) run() {
	defer close(l.done)
	defer l.cancel(nil)
	task, err := l.read()
	if err != nil || task.Status != store.TaskStatusCommitting {
		l.r.line.leave(l)
		return // it was deleted, or an earlier landing has settled it
	}
	err = l.land(task)
	if gone, ok := errors.AsType[*gitbranch.Gone](err); ok { // when it was to be moved
		err = &place.NoBranch{Folder: gone.Repo, Branch: gone.Branch}
	}
	if gone, ok := errors.AsType[*place.NoBranch](err); ok { // whichever step has met it
		err = forPerson(store.ProblemLost, nil, "The branch %s no longer exists in %s.", gone.Branch, filepath.Base(gone.Folder))
	}
	if err != nil && l.ctx.Err() != nil {
		err = context.Cause(l.ctx) // whatever was cut off says something else
	}
	after := l.settle(task, err)
	if l.r.line.leave(l) {
		l.r.Land(l.id)
	}
	if task.Syncs != nil && err == nil {
		for folder := range l.repos {
			l.r.Question(l.ctx, folder) // work that waited for this goes on
		}
	}
	if after != nil {
		after()
	}
}

// settle stores what a landing has ended in, and returns what follows when the
// task has left the line.
func (l *landing) settle(task *store.Task, err error) (after func()) {
	agent, isAgent := errors.AsType[*toAgent](err)
	person, isPerson := errors.AsType[*toPerson](err)
	held, isHeld := errors.AsType[*hookfile.Held](err)
	switch {
	case errors.Is(err, errOnHost):
		l.check("that the work waits for the host", l.store.WaitForHost(l.ctx, l.id))
	case err == nil:
		// Every target holds the work, so the worktrees can go.
		end := l.span("commit", "cleanup")
		l.r.CleanupWorktrees(l.id, task.WorktreePaths, task.BranchName)
		end()
		l.hasLanded()
		return nil
	case errors.Is(err, errTakenOut):
		err = l.store.TakeOut(l.taskRecord.ctx, l.id)
		l.check("that the task is out of the line", err)
		l.taken = err == nil
	case l.r.shutdownCtx.Err() != nil:
		return nil // the next start goes on
	case errors.Is(err, store.ErrNotLanding), errors.Is(err, store.ErrTaskNotFound):
		return nil
	case isAgent:
		// An agent that has changed nothing has found nothing to change, and does not the next time.
		unchanged := !agent.before.IsZero() && (task.Landing.Returned > 0 || agent.before.Before(l.accepted))
		if !unchanged && task.Landing.Returned < constants.MaxLandingReturns {
			l.note(agent.note)
			l.check("that the agent goes on", l.store.ReturnToAgent(l.taskRecord.ctx, l.id, agent.Message, agent.conflict, !agent.looked))
			return func() { l.r.RunBackground(l.id) }
		}
		problem := store.ProblemConflict
		if agent.About == store.AboutCheck {
			problem = store.ProblemCheck
		}
		tried := fmt.Sprintf("The agent tried %d times.", task.Landing.Returned)
		if unchanged {
			tried = "Nothing has changed since it failed before."
		}
		person = &toPerson{store.LandingStop{Problem: problem, Text: sentence.All(agent.note, tried), Detail: agent.detail}}
		l.stop(person.LandingStop)
	case isPerson:
		l.stop(person.LandingStop)
	case isHeld:
		l.note(held.Error())
		l.check("why the work does not land", l.store.HoldLanding(l.taskRecord.ctx, l.id, held.File.Folder, held.Error()))
	default:
		l.stop(store.LandingStop{Problem: store.ProblemOther, Text: "The work could not be merged.", Detail: err.Error()})
	}
	return func() {
		if l.r.wake(l.taskRecord) { // the person has written meanwhile
			l.r.RunBackground(l.id)
		}
	}
}

func (l *landing) stop(why store.LandingStop) {
	logger.Runner.Warn("accepted work waits for its person", "task", l.id, "problem", why.Problem, "text", why.Text, "detail", why.Detail)
	l.event(store.EventTypeError, map[string]string{"error": (&toPerson{why}).Error()})
	l.check("why the work does not land", l.store.StopLanding(l.taskRecord.ctx, l.id, why))
}

// step runs one step of the landing with a limit on its time.
func (l *landing) step(name store.LandingStep, limit time.Duration, do func(context.Context) error) error {
	if err := l.r.line.tooLate(l, l.arrived || name == store.StepPublish || name == store.StepHere); err != nil {
		return err
	}
	if err := l.store.SetLandingStep(l.ctx, l.id, name); err != nil {
		return err
	}
	defer l.span("commit", string(name))()
	ctx, cancel := context.WithTimeoutCause(l.ctx, limit, fmt.Errorf("this took longer than %s", limit))
	defer cancel()
	err := do(ctx)
	if l.ctx.Err() != nil {
		return context.Cause(l.ctx)
	}
	if _, said := errors.AsType[*toPerson](err); err != nil && !said && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// share is the work of a task in one folder of its workspace.
type share struct {
	folder   string
	worktree string
	plain    bool   // the folder is no repository, and the worktree a copy of it
	branch   string // of the task
	target   string // the branch that the work belongs on; empty for a plain folder
	recorded string // the last commit that an earlier landing has recorded here

	// As it is when a try to bring the work begins.
	way  shipchoice.Land // how the work gets to others
	onto string          // the name of the target on the remote

	made, hooks []hooks.Hook // the commands that get the copy ready, and those that run before it is published

	syncs *store.Syncs // the work has commits of the target in another form, see [Runner.toSync]

	base, tip string // what is published: the commit that the work is on, and its last one
	empty     bool   // there is nothing to bring
	changes   *foldercopy.Changes

	pull   store.PullRef // as far as it is known; without an ID there is none
	wanted bool          // the person has chosen a pull request for the task
	merged bool          // the pull request was, with all of the work

	published bool
	landed    bool
	away      bool // it is in a pull request now, and nothing is left to do here
}

func (p *share) name() string { return filepath.Base(p.folder) }

// copy returns the working copy of a share that is not plain. The remote and the branches are
// reached from the person's folder, which has the commits of the work once they are delivered.
func (p *share) copy() workcopy.Copy { return workcopy.Copy{Folder: p.folder, Dir: p.worktree} }

// land does all steps, and waits for its turn after the first.
func (l *landing) land(task *store.Task) error {
	if len(task.WorktreePaths) == 0 {
		return nil // a task without a folder has nothing to bring
	}
	shares, err := l.shares(task)
	if err != nil {
		return err
	}
	if err := l.wantChecked(task); err != nil {
		return err
	}
	if err := l.step(store.StepCommit, constants.LandingStepTimeout, func(ctx context.Context) error {
		return l.commit(ctx, task, shares)
	}); err != nil {
		return err
	}
	if err := l.wantResolved(task); err != nil {
		return err
	}
	if err := l.askAgents(); err != nil {
		return err
	}
	if task, err = l.read(); err != nil { // with what they have come to
		return err
	}
	for {
		if err := l.store.SetLandingStep(l.ctx, l.id, ""); err != nil {
			return err
		}
		if err := l.r.line.waitTurn(l); err != nil {
			return err
		}
		if err := l.commitForPerson(); err != nil {
			return err
		}
		err := l.bringAll(task, shares)
		if still, ok := errors.AsType[*standstill](err); ok {
			logger.Runner.Warn("the line of a repository stands still", "task", l.id, "folder", still.Folder, "why", err)
			l.r.line.stop(l, still.Question)
			continue
		}
		if err == nil && slices.ContainsFunc(shares, func(p *share) bool { return p.away }) {
			return errOnHost
		}
		return err
	}
}

// shares returns the work of the task by folder, with that which a landing before
// a restart has brought to its place already.
func (l *landing) shares(task *store.Task) ([]*share, error) {
	var shares []*share
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		p := &share{
			folder: folder, worktree: task.WorktreePaths[folder], branch: task.BranchName, pull: task.Pulls[folder], wanted: task.WantsPull(folder),
			landed: task.Landing.In[folder].Done, recorded: cmp.Or(task.CommitHashes[folder], task.BaseCommitHashes[folder]),
		}
		p.plain = l.r.place.Copy(folder, p.worktree).Plain()
		if !p.plain && !p.landed {
			at, err := l.r.place.Work(task).Target(l.ctx, folder)
			if p.target = at.Branch; err != nil && p.target == "" {
				return nil, forPerson(store.ProblemLost, err, "The branch of %s could not be found.", p.name())
			} else if err != nil {
				return nil, err
			}
			if at.Here == "" && at.Remote == "" {
				return nil, p.hasNoTarget()
			}
			if p.landed, err = l.isThere(task, p, at.Here); err != nil {
				return nil, err
			}
		}
		l.arrived = l.arrived || p.landed
		shares = append(shares, p)
	}
	return shares, nil
}

func (p *share) hasNoTarget() error { return &place.NoBranch{Folder: p.folder, Branch: p.target} }

// isThere reports whether a target, which is at the commit here, has the recorded
// work of a task whose working copy is gone. That is the last thing that a
// landing removes.
func (l *landing) isThere(task *store.Task, p *share, here string) (bool, error) {
	recorded := cmp.Or(task.CommitHashes[p.folder], task.BaseCommitHashes[p.folder])
	if recorded == "" || here == "" || l.r.place.Copy(p.folder, p.worktree).Stands(l.ctx) != place.Missing {
		return false, nil
	}
	return gitbranch.Has(l.ctx, p.folder, here, recorded)
}

// errMoved reports that a target has got commits after its base was found.
var errMoved = errors.New("the target has moved")

// bringAll does the steps after the first for all shares, again when a target
// moves meanwhile. What has reached its place stays there.
func (l *landing) bringAll(task *store.Task, shares []*share) error {
	for try := 1; ; try++ {
		open := slices.DeleteFunc(slices.Clone(shares), func(p *share) bool { return p.landed || p.away })
		err := l.bring(task, open)
		if !errors.Is(err, errMoved) {
			return err
		}
		if try == constants.MaxLandingTries {
			return forPerson(store.ProblemOther, nil, "The branch changed %d times during the merge. To try again, %s.", try, l.mergeAgain())
		}
	}
}

// bring does the steps after the first once. Nothing is published before all
// shares are ready, because there is no way to publish to two places at once.
func (l *landing) bring(task *store.Task, shares []*share) error {
	each := func(name store.LandingStep, limit time.Duration, do func(context.Context, *share) error) error {
		for _, p := range shares {
			if err := l.step(name, limit, func(ctx context.Context) error { return do(ctx, p) }); err != nil {
				return err
			}
		}
		return nil
	}
	if err := each(store.StepBase, constants.LandingStepTimeout, func(ctx context.Context, p *share) error {
		if err := l.findBase(ctx, p); err != nil {
			return err
		}
		return l.findHooks(ctx, p)
	}); err != nil {
		return err
	}
	if l.byMerge {
		if err := nothingElse(shares); err != nil {
			return err
		}
	}
	if err := each(store.StepRebase, constants.LandingStepTimeout, func(ctx context.Context, p *share) error {
		if err := l.putOnBase(ctx, task, p); err != nil {
			return err
		}
		if err := l.wantNoMarkers(ctx, p); err != nil {
			return err
		}
		return l.wantLooks(ctx, task, p)
	}); err != nil {
		return err
	}
	for _, p := range shares {
		if p.empty || p.published {
			continue
		}
		if err := l.makeReady(p); err != nil {
			return err
		}
		for _, hook := range p.hooks {
			if err := l.step(store.StepCheck, hook.Limit(hooks.Landing), func(ctx context.Context) error { return l.runHook(ctx, p, hook) }); err != nil {
				return err
			}
		}
	}
	if err := l.canPublish(shares); err != nil {
		return err
	}
	if err := l.r.captureTaskCommits(l.ctx, l.id, task.Turns); err != nil { // as the targets get them
		return err
	}
	for _, p := range shares {
		if err := l.step(store.StepPublish, constants.LandingStepTimeout, func(ctx context.Context) error {
			return l.publish(ctx, p)
		}); err != nil {
			return err
		}
		if p.away {
			l.arrived = true
			continue
		}
		if err := l.step(store.StepHere, constants.LandingStepTimeout, func(ctx context.Context) error {
			return l.moveHere(ctx, p)
		}); err != nil {
			return err
		}
		p.landed, l.arrived = true, true
	}
	return nil
}

// findHooks finds the commands that run before the work of a share is published. The file of
// the repository counts as it is in the base, and never as the work has it. For the
// instructions see [landing.askAgents].
func (l *landing) findHooks(ctx context.Context, p *share) error {
	p.made, p.hooks = nil, nil
	if p.empty || p.published || p.merged {
		return nil
	}
	file, err := hookfile.Read(ctx, l.r.place, p.folder, p.base) // a plain folder has no base
	if err != nil {
		return err
	}
	set := l.r.choicesOf(l.home)
	all, err := l.r.hookFiles.At(set, p.folder, file, hooks.Landing)
	if err != nil {
		return err
	}
	p.hooks = slices.DeleteFunc(slices.Clone(all), func(h hooks.Hook) bool { return h.Kind() != hooks.Command })
	if len(p.hooks) > 0 { // nothing else needs what they install
		p.made, err = l.r.hookFiles.At(set, p.folder, file, hooks.Made)
	}
	return err
}

// commands returns the commands of the hooks of a share as they are typed. Nothing is published
// before they have passed.
func (p *share) commands() []string {
	var lines []string
	for _, hook := range p.hooks {
		lines = append(lines, hook.Line())
	}
	return lines
}

// findBase finds the commit that the work of a share is put on, and whether an
// earlier try has published it.
func (l *landing) findBase(ctx context.Context, p *share) error {
	p.way = shipchoice.LandHere
	if p.plain {
		return nil
	}
	p.base, p.published, p.empty, p.merged = "", false, false, false
	p.way, p.onto = l.r.wayOf(ctx, l.home, l.task, p.folder), gitbranch.Upstream(ctx, p.folder, p.target)
	if p.way != shipchoice.LandHere || p.pull.IsOpen() {
		if err := gitremote.Fetch(ctx, p.folder); err != nil && (ctx.Err() != nil || p.way != shipchoice.LandHere) {
			if ctx.Err() != nil {
				return err
			}
			return &standstill{&Question{Folder: p.folder, Branch: p.target, NoAnswer: err.Error()}}
		}
	}
	var err error
	if p.tip, err = l.r.place.Copy(p.folder, p.worktree).Deliver(ctx); err != nil {
		return err
	}
	if _, err := l.isMerged(ctx, p); err != nil || p.merged {
		return err
	}
	if err := l.askHost(ctx, p, p.way); err != nil || p.published {
		return err
	}
	at, err := computer.TipsAt(ctx, p.folder, p.target, p.onto)
	if err != nil {
		return err
	}
	if p.syncs, p.base, err = l.r.toSync(ctx, l.task, p.folder, at.Here); err != nil {
		return err
	}
	if p.syncs == nil {
		if p.base, err = baseOf(ctx, p.folder, at, p.way); err != nil {
			return err
		}
	}
	if p.base == "" {
		return p.hasNoTarget()
	}
	if p.empty, err = gitbranch.Has(ctx, p.worktree, p.base, p.tip); err != nil || !p.empty {
		return err
	}
	// The target has the last commit of the worktree: because nothing was changed,
	// or because an earlier try has brought it there and could not say so.
	task, err := l.read()
	if err != nil {
		return err
	}
	if task.Landing == nil {
		return store.ErrNotLanding
	}
	if in := task.Landing.In[p.folder]; in.Tip == p.tip {
		p.base, p.empty, p.published = in.Base, false, true
	}
	p.empty = p.empty && p.syncs == nil // the target still has to go there
	return nil
}

// baseOf returns the commit that work is put on, or "" when the branch does not
// exist. Commits that only this computer has are pushed along with the work. When
// the remote has others, a person decides.
func baseOf(ctx context.Context, folder string, at place.Target, way shipchoice.Land) (string, error) {
	switch {
	case way.ByPull(): // the host merges into its own branch, whatever is here
		return at.Remote, nil
	case way == shipchoice.LandHere || at.Remote == "":
		return at.Here, nil
	case at.Here == "":
		return at.Remote, nil
	}
	here, remote, err := gitbranch.Apart(ctx, folder, at.Here, at.Remote)
	switch {
	case err != nil:
		return "", err
	case here > 0 && remote > 0:
		return "", &standstill{&Question{Folder: folder, Branch: at.Branch, Here: here, Remote: remote, at: at}}
	case here > 0:
		return at.Here, nil
	default:
		return at.Remote, nil
	}
}

// putOnBase puts the work of a share on the base that was found for it.
func (l *landing) putOnBase(ctx context.Context, task *store.Task, p *share) error {
	if p.plain {
		return l.compareCopy(ctx, p)
	}
	if p.empty || p.published {
		return nil
	}
	if err := l.r.place.Copy(p.folder, p.worktree).ReturnTo(ctx, task.BranchName); err != nil {
		return l.sentBack(err, p, task.BranchName)
	}
	there := l.onto(ctx, l.r.place, task, p.folder, p.base)
	if err := l.r.build(ctx, p, p.way); err != nil {
		return err
	}
	there()
	if err := l.finishMessages(ctx, task, p); err != nil {
		return err
	}
	if head, err := p.copy().Head(ctx); err != nil || head == p.tip { // the folder has it already
		return err
	}
	var err error
	p.tip, err = l.r.place.Copy(p.folder, p.worktree).Deliver(ctx)
	return err
}

// build puts the commits of a share on its base, in one line unless others can have
// them already.
func (r *Runner) build(ctx context.Context, p *share, way shipchoice.Land) error {
	if err := r.goOn(ctx, p); err != nil {
		return err
	}
	if way.ByPull() {
		published, err := gitref.Tip(ctx, p.folder, gitbranch.Remote(p.branchThere()))
		if err != nil {
			return err
		}
		if published != "" {
			return r.grow(ctx, p, published)
		}
	}
	return r.rebase(ctx, p)
}

func (r *Runner) rebase(ctx context.Context, p *share) error {
	start, err := workcopy.Start(ctx, p.worktree)
	if err != nil {
		return err
	}
	onto := p.target
	if p.syncs != nil { // all that this computer has is the work, wherever the copy was begun
		start, onto = "", p.syncs.Remote()
	}
	from, err := computer.BeginningOf(ctx, p.worktree, start, []string{p.base})
	if err != nil {
		return err
	}
	err = gitbranch.Rebase(ctx, p.worktree, p.base, from)
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		return r.conflictMessage(ctx, p, incoming{branch: onto, commit: p.base, from: from}, conflict.Files)
	}
	if err != nil || start == p.base {
		return err
	}
	return p.copy().Rebased(ctx, p.base)
}

// incoming is a commit that work does not fit on.
type incoming struct {
	branch, commit string
	from           string // where the work begins; empty when it is to be merged
	merges         bool   // it has to be merged, because others can have the branch of the task
}

// conflictMessage tells the agent of a task that its work does not fit any more.
func (r *Runner) conflictMessage(ctx context.Context, p *share, with incoming, files []string) error {
	fork, err := gitbranch.Fork(ctx, p.worktree, "HEAD", with.commit)
	if err != nil {
		return err
	}
	came, err := gitbranch.Subjects(ctx, p.worktree, fork, with.commit, 20)
	if err != nil {
		return err
	}
	work, err := gitref.Tip(ctx, p.worktree, "HEAD")
	if err != nil {
		return err
	}
	from := with.from
	if from == fork {
		from = "" // git finds it by itself
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict,
		Text: r.promptsMgr.ConflictResolution(prompts.ConflictData{
			ContainerPath: p.worktree, DefaultBranch: with.branch, Commit: with.commit, From: from, Merge: with.merges, Files: files, CameIn: came,
		}),
		note:   fmt.Sprintf("The work conflicts with %s of %s in %s.", with.branch, p.name(), few(files)),
		detail: strings.Join(files, "\n"),

		conflict: &store.LandingConflict{Folder: p.folder, Work: work, With: with.commit, Files: files},
	}
}

// few names some of the files in a sentence, which is Markdown: a name such as __init__.py
// would be bold otherwise.
func few(files []string) string {
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = "`" + file + "`"
	}
	return first(names)
}

// first lists the first few of the names, and says how many more there are.
func first(names []string) string {
	const most = 3
	if len(names) <= most {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
}

// compareCopy finds what a plain folder does not have yet. It has no history that
// would keep what a person changed there, so their agent brings the two together
// and they see the result before it is written over their files.
func (l *landing) compareCopy(ctx context.Context, p *share) error {
	var err error
	if p.tip, err = gitref.Tip(ctx, p.worktree, "HEAD"); err != nil {
		return err
	}
	if p.changes, err = foldercopy.Compare(p.worktree, p.folder); err != nil {
		return err
	}
	if len(p.changes.Clash) == 0 {
		return nil
	}
	return p.clash(p.folder, fmt.Sprintf("Files in %s were also changed by someone else: %s. The agent merges both. Check the result, then %s.", p.name(), few(p.changes.Clash), l.mergeAgain()))
}

// clash has the agent of a task bring the work in the copy of a folder without git together with
// what somebody has changed at the place that is named. note is for the person.
func (p *share) clash(where, note string) error {
	theirs, err := p.changes.TakeTheirs()
	if err != nil {
		return err
	}
	var list strings.Builder
	for _, t := range theirs {
		at := "`" + t.At + "`"
		if t.At == "" {
			at = "removed"
		}
		fmt.Fprintf(&list, "- `%s`: %s\n", t.Path, at)
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict,
		Text: fmt.Sprintf("Somebody has changed files in %s that you have changed as well. Bring both changes together in your files. "+
			"Do not change anything below `.git`. Their version of each file, relative to %s:\n\n%s", where, p.worktree, list.String()),
		note:   note,
		looked: true,
	}
}

// runHook runs a hook on exactly what will be published.
func (l *landing) runHook(ctx context.Context, p *share, hook hooks.Hook) error {
	base := p.base
	if p.plain {
		var err error
		if base, err = foldercopy.FirstCommit(ctx, p.worktree); err != nil {
			return err
		}
	}
	end, err := l.r.runHook(ctx, l.taskRecord, hook, hooks.Work{
		Task: l.id.String(), Moment: hooks.Landing, Folder: p.folder, Copy: p.worktree, Base: base, Commit: p.tip,
	})
	// All of the work is committed, so what the command has left is not part of it.
	if err := errors.Join(err, l.r.place.Copy(p.folder, p.worktree).PutBack(context.WithoutCancel(ctx), p.tip, "")); err != nil {
		return err
	}
	return l.judge(p, hook, end)
}

// makeReady has the working copy of a share ready for the hooks that run before it is published.
// The commits that came in can ask for other packages, and the files can have been away.
func (l *landing) makeReady(p *share) error {
	limit := time.Duration(0)
	for _, hook := range p.made {
		limit += hook.Limit(hooks.Made)
	}
	if limit == 0 {
		return nil
	}
	ready := making{
		taskRecord: l.taskRecord, r: l.r, folders: []string{p.folder}, inLine: true, beside: io.Discard,
		tidy: func(ctx context.Context, _ hooks.Hook, _ string, copied place.Copy, _ string) error {
			return copied.PutBack(ctx, p.tip, "")
		},
	}
	return l.step(store.StepCheck, limit+constants.LandingStepTimeout, func(ctx context.Context) error {
		err := ready.run(ctx)
		if failed, ok := errors.AsType[*notReady](err); ok {
			return l.judge(p, failed.hook, failed.hookEnd)
		}
		return err
	})
}

// judge returns what follows from how a hook has ended on the work of a share, which is nothing
// when it has passed.
func (l *landing) judge(p *share, hook hooks.Hook, end hookEnd) error {
	line := hook.Line()
	switch end.Outcome {
	case hooks.Passed:
		return nil
	case hooks.Stopped:
		return end.err
	case hooks.Impossible:
		return forPerson(store.ProblemCheck, end.err, "%s", notPossible(hook, p.name(), end.err))
	}
	onto, note := p.name(), fmt.Sprintf("`%s` fails with the work on %s.", line, p.name())
	if !p.plain {
		onto = p.target + " of " + p.name()
		note = fmt.Sprintf("`%s` fails with the work on %s of %s.", line, p.target, p.name())
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutCheck,
		Text: fmt.Sprintf("Your work was accepted and put onto %s, and `%s` fails on the result (%v). %s %s",
			onto, line, end.err, findOutWhy, l.r.folderOf(l.id).howToRepeat(hook, end.output())),
		note:   note,
		detail: lastPart(end.output(), constants.HookOutputLimit),
		before: end.before,
	}
}

// lastPart returns the end of a text, from the beginning of a line.
func lastPart(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	text = text[len(text)-limit:]
	if _, rest, ok := strings.Cut(text, "\n"); ok {
		text = rest
	}
	return strings.ToValidUTF8(text, "")
}

// canPublish finds out what a person has in the way before the first share is
// published, so that a task does not land by halves for a reason that was there
// from the beginning. It then stores what is about to be published.
func (l *landing) canPublish(shares []*share) error {
	var blocked []error
	for _, p := range shares {
		if p.plain || p.empty || p.merged || p.way != shipchoice.LandHere {
			continue
		}
		err := l.inTheWay(p, gitbranch.CanForward(l.ctx, p.folder, p.target, p.tip))
		if _, isBlocked := errors.AsType[*toPerson](err); isBlocked {
			blocked = append(blocked, err)
		} else if err != nil {
			return err
		}
	}
	if len(blocked) > 0 {
		return allBlocked(blocked)
	}
	for _, p := range shares {
		if p.empty || p.published {
			continue
		}
		if err := l.store.SetLandingCommits(l.ctx, l.id, p.folder, p.base, p.tip); err != nil {
			return err
		}
	}
	return nil
}

// publishers has one function for each way in which work gets to others. The
// steps before are the same for all of them.
var publishers = map[shipchoice.Land]func(*landing, context.Context, *share) error{
	shipchoice.LandHere:     func(*landing, context.Context, *share) error { return nil }, // there are no others
	shipchoice.LandPush:     (*landing).push,
	shipchoice.LandPull:     (*landing).propose,
	shipchoice.LandPullAuto: (*landing).propose, // whoever watches the host has it merged
}

func (l *landing) publish(ctx context.Context, p *share) error {
	if p.empty || p.published {
		return nil
	}
	return publishers[p.way](l, ctx, p)
}

func (l *landing) push(ctx context.Context, p *share) error {
	if err := l.send(ctx, p, p.onto); err != nil {
		return err
	}
	l.note(fmt.Sprintf("Pushed to %s of %s as commit %s.", p.onto, p.name(), short(p.tip)))
	return nil
}

// send pushes the work of a share to a branch of the remote.
func (l *landing) send(ctx context.Context, p *share, onto string) error {
	err := gitremote.Push(ctx, p.folder, p.tip+":refs/heads/"+onto)
	refused, isRefusal := errors.AsType[*gitremote.Refused](err)
	switch {
	case err == nil:
		return nil
	case isRefusal && refused.Moved:
		return errMoved
	case isRefusal:
		text := fmt.Sprintf("The remote of %s rejected the push to %s.", p.name(), onto)
		if _, known := l.r.repoOnHost(p.folder); known && onto == p.target {
			text = sentence.All(text, fmt.Sprintf("If it requires pull requests, choose them in the workspace settings, then %s.", l.mergeAgain()))
		}
		return forPerson(store.ProblemRefused, errors.New(refused.Output), "%s", text)
	case ctx.Err() != nil:
		return err
	default:
		return &standstill{&Question{Folder: p.folder, Branch: p.target, NoAnswer: err.Error()}}
	}
}

// moveHere gives the folder of the person the work, and stores that it has it.
func (l *landing) moveHere(ctx context.Context, p *share) error {
	got := store.LandedCommits{Base: p.base, Tip: p.tip}
	switch {
	case p.plain:
		var err error
		if got.Diff, err = copyDiff(ctx, p.worktree); err != nil {
			return err
		}
		if err := p.changes.Apply(); errors.Is(err, foldercopy.ErrChanged) {
			return errMoved
		} else if err != nil {
			return err
		}
		l.note(fmt.Sprintf("The changes are in %s.", p.name()))
	case p.empty:
		got.Tip = "" // the base alone tells the diff view that there was nothing
		if p.recorded == "" {
			l.note(fmt.Sprintf("%s has no changes to merge.", p.name()))
		}
	case p.merged:
		if p.recorded != p.tip {
			l.note(fmt.Sprintf("The pull request #%d of %s was merged as commit %s.", p.pull.Number, p.name(), short(p.tip)))
		}
		return errors.Join(l.followMerge(ctx, p), l.landedIn(p.folder, got))
	case p.way == shipchoice.LandHere:
		if err := l.inTheWay(p, l.moveTarget(ctx, p)); err != nil {
			return err
		}
		l.note(fmt.Sprintf("Merged into %s of %s as commit %s.", p.target, p.name(), short(p.tip)))
		l.leavePull(p)
	default:
		l.follow(ctx, p)
		l.leavePull(p)
	}
	return l.landedIn(p.folder, got)
}

// leavePull tells of a pull request that the work has landed without. It is left as
// it is: others may talk about it there.
func (l *landing) leavePull(p *share) {
	if p.pull.IsOpen() {
		l.note(fmt.Sprintf("The work is on %s, but the pull request #%d of %s was not merged. Close it on GitHub if it is still open.", p.target, p.pull.Number, p.name()))
	}
}

// followMerge is follow for a pull request, which somebody can have merged into
// another branch.
func (l *landing) followMerge(ctx context.Context, p *share) error {
	at, err := computer.TipsAt(ctx, p.folder, p.target, p.onto)
	if err != nil || at.Remote == "" {
		return err
	}
	if has, err := gitbranch.Has(ctx, p.folder, at.Remote, p.tip); err != nil || !has {
		return err
	}
	l.follow(ctx, p)
	return nil
}

// follow moves the branch of this computer to what was published. The work is
// safe by now, so what keeps the branch where it is does not hold up the task.
func (l *landing) follow(ctx context.Context, p *share) {
	if here, err := gitref.Tip(ctx, p.folder, gitbranch.Local(p.target)); err == nil && here == "" {
		return // the person has no such branch
	}
	err := l.moveTarget(ctx, p)
	blocked, isBlocked := errors.AsType[*gitbranch.InTheWay](err)
	switch {
	case err == nil:
	case isBlocked:
		l.note(fmt.Sprintf("%s in %s was not updated because of %s.", p.target, p.name(), whatIsInTheWay(blocked)))
	case errors.Is(err, gitbranch.ErrMoved):
		l.note(fmt.Sprintf("%s in %s has new commits and was not updated.", p.target, p.name()))
	default:
		l.note(fmt.Sprintf("%s in %s was not updated: %v", p.target, p.name(), err))
	}
}

// moveTarget has the target on this computer go to the work of a share.
func (l *landing) moveTarget(ctx context.Context, p *share) error {
	if p.syncs != nil {
		return gitbranch.Replace(ctx, p.folder, p.target, p.syncs.Commit, p.tip, l.r.tmpDir)
	}
	return gitbranch.Forward(ctx, p.folder, p.target, p.tip)
}

func short(commit string) string { return commit[:min(8, len(commit))] }

// copyDiff returns what the work has changed in the copy of a folder. The copy is
// gone afterwards, and with it the way to ask.
func copyDiff(ctx context.Context, copied string) (string, error) {
	first, err := foldercopy.FirstCommit(ctx, copied)
	if err != nil {
		return "", err
	}
	out, err := cmdexec.Git(copied, gitpatch.Args("diff", first, "HEAD", "--")...).WithContext(ctx).OutputBytes()
	if err != nil {
		return "", fmt.Errorf("read what has changed in %s: %w", copied, err)
	}
	return string(out), nil
}
