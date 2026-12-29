// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/routine"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A Board is one open workspace with all that belongs to it alone: its tasks,
// its chats, its routines, and the switches and watchers of its automation. What
// all boards share is the Handler's, which also opens and closes them, see
// openBoard.
type Board struct {
	*Handler

	id    string       // of the workspace
	key   string       // of its data; the folders of its tasks and of its chats have this name
	store *store.Store // its tasks
	work  *work.Work   // changes them

	slot *boardSlot
	// open ends when the board closes, and with it the requests about it and its
	// automation.
	open  context.Context
	shut  context.CancelFunc
	leave func() // gives the tasks back to the manager

	automates sync.Once
	watchers  sync.WaitGroup // what runs until the board closes

	startsHeld    atomic.Pointer[startsHeld] // see [Board.holdsNewWork]
	releaseHeld   atomic.Pointer[heldRelease]
	autoimplement atomic.Bool
	autotest      atomic.Bool
	autosubmit    atomic.Bool
	reviewEnabled atomic.Bool
	repairs       atomic.Bool // the switch for what the host says: checks that fail, and reviews
	// errorsSince is since when new errors in production become tasks, and nil while they do not.
	errorsSince atomic.Pointer[time.Time]
	takesIssues atomic.Bool
	issueLabel  atomic.Pointer[string] // the issues that have it become tasks
	// unvouched has when an issue had changed last that has the label and is not taken: nobody
	// who may decide it stands for what it is now. Guarded by takingIssues.
	unvouched map[issues.Ref]time.Time
	alone     atomic.Pointer[shipchoice.Alone] // the releases without a person
	book      *automation.Book                 // what was done by itself

	// reviewInFlight tracks tasks with an review run currently executing, so a
	// task that takes minutes to verify is not re-launched on every watcher
	// tick (ReviewUnresolved is only written when the run finishes). Guarded by
	// reviewMu, which also enforces the maxConcurrentReview cap atomically.
	reviewMu       sync.Mutex
	reviewInFlight map[uuid.UUID]struct{}

	// breakers holds per-watcher circuit breakers. Keyed by watcher name
	// (e.g. "auto-promote"). These are transient and auto-heal; they do not
	// affect the user-controlled toggle flags.
	breakers map[string]*watcherBreaker

	agentSession *agentsession.Runtime // its chats
	proposed     sync.Mutex            // held while a proposal of a chat becomes a task
	sending      sync.Mutex            // held while comments are given to agents

	// telling is held while an agent, or the person, is told what became of work on
	// the host.
	telling sync.Mutex

	spanCache spanStatsCache

	// needs is what needs the person at present. Nil while they do not want to be
	// told.
	needsMu sync.Mutex
	needs   map[string]*need
	// hearsTeam is set while needs has what others do on the board of the team.
	hearsTeam bool
	// failures has for each folder the failure of its branch that the person knows.
	// Guarded by telling.
	failures map[string]string

	desk       atomic.Pointer[desk.Desk] // of the board that a team shares, if the workspace shows one
	production *production.Desk          // the sources that say what is wrong with the released app
	origins    shipping.Origins
	released   atomic.Pointer[time.Time] // when the last release was made here

	// routineEngine multiplexes per-routine scheduled fires. Nil until
	// StartRoutineEngine runs at server start; guarded by routineMu so
	// tests that reinitialize the engine don't race with reconcile calls.
	routineMu     sync.Mutex
	routineEngine *routine.Engine
	// routineArmed holds the schedules given to the engine; only
	// reconcileRoutines, which runs one at a time, uses it.
	routineArmed map[uuid.UUID]routineTimes

	// scheduledPromoteMu guards scheduledPromoteTimer, which fires
	// tryAutoPromote precisely when the soonest scheduled task becomes due.
	scheduledPromoteMu    sync.Mutex
	scheduledPromoteTimer *schedule.Timer
}

// newBoard opens the workspace with this id. The board follows the switches that
// are stored for it as soon as the server has started its automation.
func (h *Handler) newBoard(id string, slot *boardSlot) (*Board, error) {
	opened, leave, err := h.workspace.Open(id)
	if err != nil {
		return nil, err
	}
	rests := func() { h.boards.settings.Publish(struct{}{}) }
	b := &Board{
		Handler: h, id: id, key: opened.Key, store: opened.Store, slot: slot, leave: leave,
		breakers: map[string]*watcherBreaker{
			"auto-promote": newWatcherBreaker(rests),
			"auto-retry":   newWatcherBreaker(rests),
			"auto-test":    newWatcherBreaker(rests),
			"auto-submit":  newWatcherBreaker(rests),
			"auto-review":  newWatcherBreaker(rests),
			"host":         newWatcherBreaker(rests),
			"errors":       newWatcherBreaker(rests),
			"issues":       newWatcherBreaker(rests),
			"release":      newWatcherBreaker(rests),
		},
		reviewInFlight: make(map[uuid.UUID]struct{}),
		failures:       map[string]string{},
		unvouched:      map[issues.Ref]time.Time{},
	}
	b.work = b.workOfBoard()
	b.agentSession = agentsession.New(agentsession.Config{
		Backend:     h.runner.SandboxBackend(),
		Folders:     b.Folders,
		EnvFile:     h.envFile,
		Fingerprint: b.key,
		ConfigDir:   h.configDir,
	})
	b.open, b.shut = context.WithCancel(context.Background())
	data := filepath.Join(h.workspace.DataDir, b.key)
	b.production, b.book = b.sourcesIn(b.open, data), automation.Open(data)
	b.restoreSwitches()
	// No agent is at work before the board is open.
	if err := b.Notes().Interrupt(); err != nil {
		logger.Handler.Warn("a note that is not finished does not say so", "workspace", id, "error", err)
	}
	if err := b.shelf().Tidy(time.Now()); err != nil {
		logger.Handler.Warn("what agents found in pull requests is not in order", "workspace", id, "error", err)
	}
	b.sweepFiles()
	b.tellOfChanges()
	h.boards.mu.Lock()
	automation := h.boards.automation
	h.boards.mu.Unlock()
	if automation != nil {
		b.automate()
	}
	b.answerWaiting()
	b.resumeSound()
	b.readTeamBoard()
	b.followTeam()
	b.answerTeam()
	return b, nil
}

// close ends the requests about the board, its automation and its chat, and lets
// go of the tasks. An agent that is at work keeps them open until it is done.
func (b *Board) close() {
	b.shut()
	b.watchers.Wait()
	b.production.Wait()
	b.agentSession.Stop()
	b.leave()
}

// tellOfChanges tells the streams of all boards that this one is open, and from
// then on when one of its tasks changes, because they show how many tasks each
// workspace has at work.
func (b *Board) tellOfChanges() {
	id, changes := b.store.SubscribeWake()
	b.boards.changed.Publish(struct{}{})
	b.watchers.Go(func() {
		defer b.store.UnsubscribeWake(id)
		for {
			select {
			case <-b.open.Done():
				return
			case <-changes:
				b.boards.changed.Publish(struct{}{})
			}
		}
	})
}

// automate starts the watchers of the board, which act on its tasks without being
// asked, as far as its switches allow. They run until the board closes or the
// automation of the server ends.
func (b *Board) automate() {
	b.automates.Do(func() {
		b.boards.mu.Lock()
		ctx, stop := context.WithCancel(b.boards.automation)
		b.boards.mu.Unlock()
		context.AfterFunc(b.open, stop)
		b.StartAutoPromoter(ctx)
		b.startHookWatcher(ctx)
		b.StartAutoRetrier(ctx)
		b.StartRoutineEngine(ctx)
		b.StartAutoTester(ctx)
		b.StartAutoSubmitter(ctx)
		b.StartAutoReview(ctx)
		b.startHostWatcher(ctx)
		b.startIssueWatcher(ctx)
		b.startLabelWatcher(ctx)
		b.startPostman(ctx)
		b.startNeedsWatcher(ctx)
		b.startProductionWatcher(ctx)
		b.startReleaseWatcher(ctx)
	})
}

// busy reports whether the board has something to do while nobody looks at it: a
// switch that is on, a routine that has a next time, a task that starts at a date, or
// one that is at work or waits for a person, whose number stands next to the name of the
// workspace, or others who see it or work on the same board. Work that has just landed
// counts too while the person wants to know whether the branch fails, or its issue is still
// to be closed. Work in the background is a use of the board and no matter of this.
func (b *Board) busy() bool {
	if b.AutoimplementEnabled() || b.AutotestEnabled() || b.AutosubmitEnabled() || b.ReviewEnabled() || b.repairsItself() || b.makesReleases() {
		return true
	}
	// It would be opened again at the next look.
	if b.isShown() || b.desk.Load() != nil || (b.tellsOfProduction() || b.takesErrors()) && b.hasSources() || b.labelOfIssues() != "" && b.hasIssues(b.open) {
		return true
	}
	follows := b.followsFailures()
	return slices.ContainsFunc(b.store.ListTasks(b.open, true), func(t store.Task) bool {
		switch {
		case follows && hasJustLanded(&t), waitsForIssue(&t):
			return true
		case t.Archived:
			return false
		case t.IsRoutine():
			return b.timesOf(t) != nil && !isRoutineStoppedStatus(t.Status)
		case t.Status == store.TaskStatusBacklog:
			return b.startsByItself(&t)
		default:
			return t.Status == store.TaskStatusInProgress || t.Status == store.TaskStatusCommitting || t.Status == store.TaskStatusWaiting
		}
	})
}

// Folders returns the folders of the workspace as they are now. There are none
// when only its history is left. The caller may change the slice.
func (b *Board) Folders() []string { return b.workspace.FoldersForKey(b.key) }

// restoreSwitches puts the switches into force that are stored for the
// workspace. A switch that was never set is off, so a new workspace starts with a
// person doing every step. Whether the server pushes is a setting for all
// workspaces.
func (b *Board) restoreSwitches() {
	stored := b.record().Switches()
	b.autoimplement.Store(value(stored.Autoimplement))
	b.autotest.Store(value(stored.Autotest))
	b.autosubmit.Store(value(stored.Autosubmit))
	b.reviewEnabled.Store(value(stored.Review))
	b.repairs.Store(value(stored.Repair))
	b.errorsSince.Store(stored.ErrorsSince)
	b.takesIssues.Store(value(stored.Issues))
	b.issueLabel.Store(stored.IssueLabel)
	b.alone.Store(stored.Releases)
}

// record returns what is stored about the workspace, and an empty record when it
// cannot be read or the workspace is being deleted.
func (b *Board) record() workspace.Workspace {
	ws, _, err := b.workspace.WorkspaceByID(b.id)
	if err != nil {
		logger.Handler.Warn("the workspace goes by the general settings: its own cannot be read", "workspace", b.id, "error", err)
	}
	return ws
}

// The switches keep what a person has chosen. What follows says whether one counts: a rule
// of the organization can be against it.

// actOf has what Wallfacer does by itself while a switch is on, by its name in
// AutomationSwitches.
var actOf = map[string]rules.Act{
	"issues": rules.Start, "errors": rules.Start, "autoimplement": rules.Start, "repair": rules.Start,
	"autotest": rules.Judge, "review": rules.Judge,
	"autosubmit": rules.Accept, "release": rules.Accept,
}

// lets reports whether the rules let a switch count.
func (b *Board) lets(automation string) bool { return b.may(actOf[automation]) }

// AutoimplementEnabled reports whether tasks of the backlog start by themselves.
func (b *Board) AutoimplementEnabled() bool { return b.autoimplement.Load() && b.lets("autoimplement") }

// SetAutoimplement enables or disables autoimplement mode.
func (b *Board) SetAutoimplement(enabled bool) { b.autoimplement.Store(enabled) }

// AutotestEnabled reports whether work is tested by itself.
func (b *Board) AutotestEnabled() bool { return b.testChosen() && b.lets("autotest") }

func (b *Board) testChosen() bool { return b.autotest.Load() }

// SetAutotest enables or disables auto-test mode.
func (b *Board) SetAutotest(enabled bool) { b.autotest.Store(enabled) }

// ReviewEnabled reports whether work is reviewed by itself.
func (b *Board) ReviewEnabled() bool { return b.reviewChosen() && b.lets("review") }

func (b *Board) reviewChosen() bool { return b.reviewEnabled.Load() && wadversarial.Supported.Load() }

// SetReview enables or disables adversarial verification (review).
func (b *Board) SetReview(enabled bool) { b.reviewEnabled.Store(enabled) }

// AutosubmitEnabled reports whether work that is ready is accepted by itself.
func (b *Board) AutosubmitEnabled() bool { return b.autosubmit.Load() && b.lets("autosubmit") }

// SetAutosubmit enables or disables auto-submit mode.
func (b *Board) SetAutosubmit(enabled bool) { b.autosubmit.Store(enabled) }
