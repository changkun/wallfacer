// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// closeFeedbackWaitingSpan emits a span_end event to close the feedback_waiting
// span that was opened when the task entered the waiting state. This must be
// called on every path that transitions a task out of waiting (complete, cancel,
// test run, auto-submit, etc.) so the timeline doesn't show an ever-growing
// "Waiting for Feedback" bar.
func (h *Handler) closeFeedbackWaitingSpan(ctx context.Context, s *store.Store, taskID uuid.UUID) {
	h.insertEventOrLog(ctx, s, taskID, store.EventTypeSpanEnd,
		store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"})
}

// missingTaskWorktrees returns the repo paths whose worktree directories are
// absent, empty, or not valid git repositories.
func missingTaskWorktrees(task *store.Task) []string {
	if task == nil {
		return nil
	}

	var missing []string
	for repo, worktree := range task.WorktreePaths {
		if worktreeMissing(worktree) {
			missing = append(missing, repo)
		}
	}
	return missing
}

func worktreeMissing(path string) bool {
	if path == "" {
		return true // git would look at the folder the server runs in
	}
	_, err := os.Stat(path)
	return err != nil || !gitutil.IsGitRepo(path)
}

var (
	failTaskNotWaiting = newFailure(http.StatusConflict, "task_not_waiting",
		"This works only while the task waits for you. Look at its present state.")
	failTaskNotStopped = newFailure(http.StatusConflict, "task_not_stopped",
		"This works only for a task that waits for you or has failed. Look at its present state.")
	failTaskWithoutSession = newFailure(http.StatusConflict, "task_without_session",
		"The agent left no conversation that could go on. Send feedback, or retry the task.")
	failTaskBudgetSpent = newFailure(http.StatusConflict, "task_budget_spent",
		"The task has used up its limit, so it would stop again at once. Raise the limit, then resume it.")
	failTaskWithoutWorktrees = newFailure(http.StatusConflict, "task_without_worktrees",
		"This task has no working copy yet, so there is nothing to update.")
	failReviewNeedsSession = newFailure(http.StatusConflict, "task_review_needs_session",
		"A review questions the agent that did the work, and that agent left no conversation. Test the task instead.")
	failReviewUnsupported = newFailure(http.StatusNotImplemented, "review_unsupported",
		"Reviews do not run on Windows yet. Test the task instead.")
	failReviewRunning = newFailure(http.StatusConflict, "task_review_running",
		"A review of this task is already running. Its result will show on the task.")
)

// leftWaiting records that a task no longer waits for a person.
func (h *Handler) leftWaiting(ctx context.Context, s *store.Store, id uuid.UUID, to store.TaskStatus, trigger store.Trigger) {
	h.closeFeedbackWaitingSpan(ctx, s, id)
	h.insertEventOrLog(ctx, s, id, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusWaiting, to, trigger, nil))
}

// cancellableStatuses lists the statuses a task may be cancelled from.
var cancellableStatuses = map[store.TaskStatus]bool{
	store.TaskStatusBacklog:    true,
	store.TaskStatusInProgress: true,
	store.TaskStatusWaiting:    true,
	store.TaskStatusFailed:     true,
}

// errNotCancellable refuses to cancel a task that is over or being committed.
var errNotCancellable = errors.New("the task is not in a status that can be cancelled")

// applyCancel cancels a task and what belongs to it: its threads, and the live
// tasks of a routine or the routine whose last live task this was.
func (b *Board) applyCancel(ctx context.Context, s *store.Store, id uuid.UUID) error {
	before, err := b.cancelTaskInternal(ctx, s, id)
	if err != nil {
		return err
	}
	task := *before
	if task.Status == store.TaskStatusBacklog || task.Status == store.TaskStatusWaiting {
		b.cascadeArchiveThreadsForTask(task.ID.String())
	}

	// If this is a routine card, cascade Cancel to any still-live spawned
	// instances so orphaned backlog/in_progress/waiting children don't
	// keep running or clutter the board. Terminal children (done/failed/
	// cancelled) are left alone so the user can still review results.
	if task.IsRoutine() {
		b.cascadeCancelRoutineChildren(ctx, task.ID)
		// Cancelling a routine card means "stop this routine for good". Clear
		// RoutineEnabled and drop its engine timer so the enabled flag stays
		// consistent with the cancelled status. Otherwise the card lingers in
		// the routines list still flagged enabled, and would silently resume
		// spawning instances if its status were ever moved back to an active
		// lane (Done/Failed routines intentionally keep their flag so a move
		// back to Backlog re-arms them; an explicit Cancel does not).
		if err := s.UpdateRoutineEnabled(ctx, task.ID, false); err != nil {
			logger.Handler.Warn("cancel routine: clear enabled", "routine", task.ID, "error", err)
		}
		b.unregisterRoutine(task.ID)
	}

	// If this is the last live instance spawned by a routine, disable the
	// routine so it stops spawning new instances. Users expect "I cancelled
	// the thing, now make it go away" — leaving the parent routine armed
	// keeps creating new instances on the next tick and is confusing.
	b.cascadeDisableRoutineIfLastLiveInstance(ctx, task)
	return nil
}

// spawnedByRoutineID extracts the parent routine id from a task's tags,
// returning uuid.Nil if the task is not a routine-spawned instance.
func spawnedByRoutineID(t store.Task) uuid.UUID {
	const prefix = "spawned-by:"
	for _, tag := range t.Tags {
		if after, ok := strings.CutPrefix(tag, prefix); ok {
			if id, err := uuid.Parse(after); err == nil {
				return id
			}
		}
	}
	return uuid.Nil
}

// cascadeDisableRoutineIfLastLiveInstance disables the parent routine card
// when the just-cancelled instance was its last live child. "Live" here
// means backlog, in_progress, or waiting — terminal siblings (done, failed,
// cancelled) do not count because they can't produce more work. If the
// routine is already disabled or itself in a stopped status, this is a
// no-op. The engine timer is explicitly unregistered in addition to
// flipping RoutineEnabled so the next scheduled fire is cancelled
// synchronously rather than waiting for the 250ms reconcile settle.
func (b *Board) cascadeDisableRoutineIfLastLiveInstance(ctx context.Context, canceled store.Task) {
	routineID := spawnedByRoutineID(canceled)
	if routineID == uuid.Nil {
		return
	}
	s := b.store
	routine, err := s.GetTask(ctx, routineID)
	if err != nil || routine == nil || !routine.IsRoutine() {
		return
	}
	if !routine.RoutineEnabled || isRoutineStoppedStatus(routine.Status) {
		return
	}
	wantTag := "spawned-by:" + routineID.String()
	tasks := s.ListTasks(ctx, false)
	for _, t := range tasks {
		if t.ID == canceled.ID || t.ID == routineID {
			continue
		}
		if !slices.Contains(t.Tags, wantTag) {
			continue
		}
		switch t.Status {
		case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting:
			return // a live sibling exists — keep the routine armed
		}
	}
	if err := s.UpdateRoutineEnabled(ctx, routineID, false); err != nil {
		logger.Handler.Warn("cascade disable routine: update", "routine", routineID, "error", err)
		return
	}
	b.unregisterRoutine(routineID)
	b.insertEventOrLog(ctx, s, routineID, store.EventTypeSystem, map[string]any{
		"kind":     "routine:auto_disabled",
		"reason":   "last_live_instance_cancelled",
		"instance": canceled.ID.String(),
	})
	logger.Handler.Info("routine auto-disabled after last live instance cancelled",
		"routine", routineID, "instance", canceled.ID)
}

// cancelTaskInternal cancels the task and answers how it was before. The new
// status is stored first, because a run that is between two turns has no agent
// to stop and looks there before it starts the next. The working copy goes when
// no agent uses it any more.
func (h *Handler) cancelTaskInternal(ctx context.Context, s *store.Store, id uuid.UUID) (*store.Task, error) {
	task, err := markCancelled(ctx, s, id)
	if err != nil {
		return nil, err
	}
	h.runner.StopAgents(id)
	if task.Status == store.TaskStatusWaiting {
		h.closeFeedbackWaitingSpan(ctx, s, id)
	}
	h.insertEventOrLog(ctx, s, id, store.EventTypeStateChange,
		store.NewStateChangeData(task.Status, store.TaskStatusCancelled, store.TriggerUser, nil))
	if len(task.WorktreePaths) > 0 {
		h.runner.CleanupWorktrees(id, task.WorktreePaths, task.BranchName)
	}
	return task, nil
}

// markCancelled stores that the task is cancelled and answers how it was. It
// holds promoteMu, so that no automation starts or submits the task meanwhile.
func markCancelled(ctx context.Context, s *store.Store, id uuid.UUID) (*store.Task, error) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if !cancellableStatuses[task.Status] {
		return nil, errNotCancellable
	}
	return task, s.CancelTask(ctx, id)
}

// cascadeCancelRoutineChildren cancels any non-terminal instance tasks spawned
// by the given routine card (tagged `spawned-by:<routineID>`). Terminal
// children — done, failed, cancelled — are left alone so their results remain
// inspectable. Errors are logged but not returned; cascade is best-effort.
func (b *Board) cascadeCancelRoutineChildren(ctx context.Context, routineID uuid.UUID) {
	s := b.store
	tasks := s.ListTasks(ctx, false)
	wantTag := "spawned-by:" + routineID.String()
	for _, t := range tasks {
		if t.ID == routineID {
			continue
		}
		if !slices.Contains(t.Tags, wantTag) {
			continue
		}
		switch t.Status {
		case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusWaiting:
			if _, err := b.cancelTaskInternal(ctx, s, t.ID); err != nil {
				logger.Handler.Warn("cascade cancel: cancel child", "routine", routineID, "child", t.ID, "error", err)
			}
		}
	}
}

// ResumeTask has the agent of a task that stopped go on in the conversation that
// it had, with a new time limit if there is one.
func (b *Board) ResumeTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	// Body is optional — empty body is accepted; present body is decoded strictly.
	req, ok := decodeOptionalBody[struct {
		Timeout *int `json:"timeout"`
		excuses
	}](w, r)
	if !ok {
		return
	}

	s := b.store

	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if task.Status != store.TaskStatusFailed && task.Status != store.TaskStatusWaiting {
		fail(w, r, failTaskNotStopped, nil)
		return
	}
	if value(task.SessionID) == "" {
		fail(w, r, failTaskWithoutSession, nil)
		return
	}
	if _, refused := b.goesOnAnyway(r.Context(), task, req.Anyway); refused != nil {
		refused.answer(w, r)
		return
	}
	if task.CostSpent() || task.TokensSpent() {
		failWith(w, r, failTaskBudgetSpent, nil, map[string]any{
			"cost_usd": task.Usage.CostUSD, "max_cost_usd": task.MaxCostUSD,
			"input_tokens": task.Usage.AllInputTokens(), "max_input_tokens": task.MaxInputTokens,
		})
		return
	}
	if req.Timeout != nil {
		if err := s.SetTaskTimeout(r.Context(), id, *req.Timeout); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}
	b.say(w, r, s, id, "Continue where you stopped.")
}

// applyArchive flips a task's archived flag and runs the matching thread
// cascade. Archiving (archived=true) also stops any leaked worker, halts
// routine children, and disarms the routine card. The caller verifies the
// task exists and (for archived=true) is in a done/cancelled status.
// Invoked from the PATCH archived path (UpdateTask).
func (b *Board) applyArchive(ctx context.Context, s *store.Store, task store.Task, archived bool) error {
	if err := s.SetTaskArchived(ctx, task.ID, archived); err != nil {
		return err
	}
	to := "unarchived"
	if archived {
		to = "archived"
	}
	b.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange, map[string]string{
		"to":      to,
		"trigger": string(store.TriggerUser),
	})
	if archived {
		// Archiving a routine card should also stop any still-live spawned
		// instances that were enqueued before the unregister, and clear the
		// enabled flag so the put-away routine can never resume firing.
		if task.IsRoutine() {
			b.cascadeCancelRoutineChildren(ctx, task.ID)
			if err := s.UpdateRoutineEnabled(ctx, task.ID, false); err != nil {
				logger.Handler.Warn("archive routine: clear enabled", "routine", task.ID, "error", err)
			}
			b.unregisterRoutine(task.ID)
		}
		b.cascadeArchiveThreadsForTask(task.ID.String())
	} else {
		b.cascadeUnarchiveThreadsForTask(task.ID.String())
	}
	return nil
}

// TestTask runs a verification agent on the same task to check its acceptance criteria.
// The task transitions from "waiting" back to "in_progress" with IsTestRun=true so the UI
// can distinguish a test run from normal work. On end_turn the runner moves it back to
// "waiting" (instead of "done") and records a pass/fail verdict.
func (b *Board) TestTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	// Body is optional — empty body is accepted; present body is decoded strictly.
	req, ok := decodeOptionalBody[struct {
		Criteria string `json:"criteria"`
		excuses
	}](w, r)
	if !ok {
		return
	}

	s := b.store

	// The automatic submit changes a waiting task under the same lock. Without
	// it, the task could be committed while the test starts.
	promoteMu.Lock()
	defer promoteMu.Unlock()

	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if task.Status != store.TaskStatusWaiting {
		fail(w, r, failTaskNotWaiting, nil)
		return
	}
	task, refused := b.goesOnAnyway(r.Context(), task, req.Anyway)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	prompt, err := b.testPrompt(r.Context(), task, cmp.Or(strings.TrimSpace(req.Criteria), task.Criteria))
	if err != nil {
		fail(w, r, failTaskDiff, err)
		return
	}
	if err := b.startTest(r.Context(), s, id, prompt, store.TriggerUser); err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	httpjson.Write(w, http.StatusOK, statusAnswer{Status: "testing"})
}

// startTest has an agent of its own judge the work of a waiting task. The caller
// holds promoteMu.
func (h *Handler) startTest(ctx context.Context, s *store.Store, id uuid.UUID, prompt string, trigger store.Trigger) error {
	if err := s.UpdateTaskTestRun(ctx, id, true, ""); err != nil {
		return err
	}
	if err := s.UpdateTaskStatus(ctx, id, store.TaskStatusInProgress); err != nil {
		// A task that waits and is marked as being tested would never be tested.
		if undoErr := s.UpdateTaskTestRun(ctx, id, false, ""); undoErr != nil {
			logger.Handler.Error("take back the mark of a test that did not start", "task", id, "error", undoErr)
		}
		return err
	}
	h.leftWaiting(ctx, s, id, store.TaskStatusInProgress, trigger)
	h.insertEventOrLog(ctx, s, id, store.EventTypeSystem, map[string]string{
		"result":      "A test of the work was started.",
		"test_prompt": prompt,
	})
	h.runner.TestBackground(id, prompt)
	return nil
}

// reviewStarted names the folder that the review writes to.
//
//ts:export ReviewStarted
type reviewStarted struct {
	statusAnswer
	StateDir string `json:"state_dir"`
}

// ReviewTask triggers adversarial review verification for a waiting task.
// The task must be in waiting status and have a non-nil SessionID.
// The run happens asynchronously; 202 Accepted is returned immediately with
// the planned state directory path so callers can poll or watch .review/.
func (b *Board) ReviewTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if !wadversarial.Supported.Load() {
		fail(w, r, failReviewUnsupported, nil)
		return
	}
	req, ok := decodeOptionalBody[excuses](w, r)
	if !ok {
		return
	}
	s := b.store
	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if task.Status != store.TaskStatusWaiting {
		fail(w, r, failTaskNotWaiting, nil)
		return
	}
	if task.SessionID == nil || *task.SessionID == "" {
		fail(w, r, failReviewNeedsSession, nil)
		return
	}
	task, refused := b.goesOnAnyway(r.Context(), task, req.Anyway)
	if refused != nil {
		refused.answer(w, r)
		return
	}

	// Reserve the in-flight slot so a manual trigger neither double-fires on a
	// double-click nor stacks on top of an auto-review run for the same task.
	if !b.beginReview(id) {
		fail(w, r, failReviewRunning, nil)
		return
	}

	// Compute the planned state directory for the response. The engine will
	// create a session subdirectory inside it; the exact path is set on the
	// task after the run completes via UpdateTaskReview. It lives beside the
	// worktree (not inside it) so it is never committed — see reviewStateDir.
	stateDir := reviewStateDir(primaryWorktree(task.WorktreePaths))

	//nolint:contextcheck // the verification outlives the request, and its events carry no caller
	b.goBackground("review", func() {
		defer b.endReview(id)
		if err := b.runReview(context.Background(), s, *task); err != nil {
			logger.Handler.Warn("review: manual verification run failed",
				"task", id, "error", err)
		}
	})

	httpjson.Write(w, http.StatusAccepted, reviewStarted{
		Status:   "running",
		StateDir: stateDir,
	})
}

// testPrompt asks an agent to judge the work of a task. It holds what the first
// agent reported and changed, so that the second starts at the right files.
func (b *Board) testPrompt(ctx context.Context, t *store.Task, criteria string) (string, error) {
	diff, err := taskDiffForAgent(ctx, t)
	if err != nil {
		return "", err
	}
	return b.runner.Prompts().TestVerification(prompts.TestData{
		OriginalPrompt: promptOf(b.store, t),
		Criteria:       strings.TrimSpace(criteria),
		ImplResult:     strings.TrimSpace(value(t.Result)),
		Diff:           strings.TrimSpace(diff),
	}), nil
}

var failTaskGitUnfinished = newFailure(http.StatusConflict, "task_git_operation_in_progress",
	"A rebase, merge, cherry-pick or revert is not finished in the worktree of this task. Finish or abort it there first.")

// unfinishedInWorktrees reports whether a git operation waits in one of the
// task's worktrees to be continued. A sync would abort it.
func unfinishedInWorktrees(ctx context.Context, task *store.Task) (bool, error) {
	for _, worktree := range task.WorktreePaths {
		if !gitutil.IsGitRepo(worktree) {
			continue
		}
		if unfinished, err := gitbranch.Unfinished(ctx, worktree); err != nil || unfinished != "" {
			return true, err
		}
	}
	return false, nil
}

// SyncTask rebases the worktrees of a task onto its base branches. No agent runs
// for it, so it does not wait for room.
func (b *Board) SyncTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store

	// The watchers change a waiting task under the same lock. Without it, a
	// commit could start between the look at the task and its sync.
	promoteMu.Lock()
	defer promoteMu.Unlock()

	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	if task.Status == store.TaskStatusInProgress {
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "already_syncing"})
		return
	}
	if task.Status != store.TaskStatusWaiting && task.Status != store.TaskStatusFailed {
		fail(w, r, failTaskNotStopped, nil)
		return
	}
	if len(task.WorktreePaths) == 0 {
		fail(w, r, failTaskWithoutWorktrees, nil)
		return
	}
	if task.WaitsForHost() {
		// The landing brings what is new on the target into the pull request.
		if err := b.accept(r.Context(), s, id, store.Acceptance{By: store.TriggerUser}); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "syncing"})
		return
	}
	unfinished, err := unfinishedInWorktrees(r.Context(), task)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	if unfinished {
		fail(w, r, failTaskGitUnfinished, nil)
		return
	}
	if err := b.startSync(r.Context(), s, task, store.TriggerUser); err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	httpjson.Write(w, http.StatusOK, statusAnswer{Status: "syncing"})
}

// startSync rebases the worktrees of a task that waits or has failed, and puts
// the task back to that status when it is done. The caller holds promoteMu.
func (h *Handler) startSync(ctx context.Context, s *store.Store, t *store.Task, trigger store.Trigger) error {
	// The state machine knows no way from failed to in progress.
	if err := s.ForceUpdateTaskStatus(ctx, t.ID, store.TaskStatusInProgress); err != nil {
		return err
	}
	h.insertEventOrLog(ctx, s, t.ID, store.EventTypeStateChange,
		store.NewStateChangeData(t.Status, store.TaskStatusInProgress, trigger, nil))
	forget := func() {
		h.diffCache.invalidate(t.ID)
		for repo, worktree := range t.WorktreePaths {
			h.commitsBehindCache.invalidate(repo, worktree)
		}
	}
	forget()
	h.runner.SyncWorktreesBackground(t.ID, t.Status, forget)
	return nil
}
