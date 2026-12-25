// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// maxConcurrentReview caps how many review verification runs may execute at once
// across all tasks. Review runs are multi-round, multi-agent, and untracked by
// the regular task concurrency limits, so they get their own conservative cap.
const maxConcurrentReview = 2

// beginReview reserves an in-flight slot for an review run on the given task. It
// returns false when the task already has a run in flight or the global
// maxConcurrentReview cap is reached. The dedup is essential: ReviewOutcome is
// only written when a run finishes, so without this guard a multi-minute run
// would be re-launched on every watcher tick. Callers that get true MUST call
// endReview when the run completes.
func (h *Handler) beginReview(id uuid.UUID) bool {
	h.reviewMu.Lock()
	defer h.reviewMu.Unlock()
	if _, running := h.reviewInFlight[id]; running {
		return false
	}
	if len(h.reviewInFlight) >= maxConcurrentReview {
		return false
	}
	h.reviewInFlight[id] = struct{}{}
	return true
}

// endReview releases the in-flight slot reserved by beginReview.
func (h *Handler) endReview(id uuid.UUID) {
	h.reviewMu.Lock()
	delete(h.reviewInFlight, id)
	h.reviewMu.Unlock()
}

// reviewSupersedesTest reports whether review replaces the test agent for this task:
// review is enabled and the task has a session review can fork from. Used to skip
// auto-test for the task and to gate auto-submit on the review verdict instead of
// the test verdict. Non-session tasks fall back to the test agent.
func (h *Handler) reviewSupersedesTest(t *store.Task) bool {
	return h.ReviewEnabled() && t.SessionID != nil && *t.SessionID != ""
}

// isReviewRunning reports whether an review verification run is currently executing
// for the task. This is the authoritative "running" signal (the real-time
// in-flight set), independent of on-disk artifacts.
func (h *Handler) isReviewRunning(id uuid.UUID) bool {
	h.reviewMu.Lock()
	defer h.reviewMu.Unlock()
	_, ok := h.reviewInFlight[id]
	return ok
}

// reviewForkCount is the number of independent critic forks per run.
// reviewMaxRounds is the per-fork round cap. reviewCostCap is the soft token budget.
// These are the minimum-cost floor, not a recommended depth: one fork (a single
// actor/critic pair, Claude-only — the second {Claude, Codex} fork is opt-in) and
// the shortest meaningful debate. Review alternates roles by round parity (odd =
// critic, even = proposer), so 3 rounds is one full cycle: attack, rebuttal,
// re-assessment. Fewer would never let the critic see the rebuttal, leaving a
// fixed attack spuriously "unresolved" — which the supersede-test barrier then
// parks for human review. Users expand depth via env (WALLFACER_REVIEW_FORKS /
// _ROUNDS / _COST_CAP) or the Execution settings tab.
const (
	reviewForkCount = 1
	reviewMaxRounds = 3
	reviewCostCap   = 50000
)

// reviewProposerHarness and reviewCriticHarnessIDs are the single source of truth
// for which harnesses drive review's roles. NewHandler builds the verifier from
// them and the transcript endpoint reports them as the run config, so the two
// never drift. The proposer is always Claude (fork-session is Claude-native);
// critics rotate the listed harnesses by fork index for perspective diversity.
const reviewProposerHarness = harness.Claude

var reviewCriticHarnessIDs = []harness.ID{harness.Claude, harness.Codex}

// reviewCriticHarnessNames returns the critic rotation as display strings.
func reviewCriticHarnessNames() []string {
	out := make([]string, len(reviewCriticHarnessIDs))
	for i, id := range reviewCriticHarnessIDs {
		out[i] = string(id)
	}
	return out
}

// reviewTuning returns the fork count, max rounds, and token cost cap for an review
// run, applying env overrides over the conservative defaults. A missing or
// non-positive env value keeps the default.
func (h *Handler) reviewTuning() (forks, rounds, costCap int) {
	forks, rounds, costCap = reviewForkCount, reviewMaxRounds, reviewCostCap
	cfg, err := envconfig.Parse(h.envFile)
	if err != nil {
		return forks, rounds, costCap
	}
	if cfg.ReviewForkCount > 0 {
		forks = cfg.ReviewForkCount
	}
	if cfg.ReviewMaxRounds > 0 {
		rounds = cfg.ReviewMaxRounds
	}
	if cfg.ReviewCostCap > 0 {
		costCap = cfg.ReviewCostCap
	}
	return forks, rounds, costCap
}

// primaryWorktree returns the task's worktree path chosen deterministically
// (lexicographically smallest), so a multi-repo run picks the same cwd on
// every tick instead of a random map-iteration entry.
func primaryWorktree(worktreePaths map[string]string) string {
	if len(worktreePaths) == 0 {
		return ""
	}
	return slices.Min(slices.Collect(maps.Values(worktreePaths)))
}

// reviewEndFile is the minimal subset of review's session end.json that carries
// the aggregate token usage (over proposer + critics). Mirrors review's
// state.EndFile.Stats schema; only the fields we attribute are decoded.
type reviewEndFile struct {
	Stats struct {
		TokenUsage *struct {
			Input       int `json:"input_tokens"`
			Output      int `json:"output_tokens"`
			CacheRead   int `json:"cache_read_input_tokens"`
			CacheCreate int `json:"cache_creation_input_tokens"`
		} `json:"token_usage"`
	} `json:"stats"`
}

// readReviewUsage reads the token breakdown from <sessionDir>/end.json, the
// artifact review writes at the end of a run. Returns a zero TaskUsage (no tokens)
// when the file is missing or unparseable — cost is attributed separately by
// the caller, so a missing end.json degrades to cost-only attribution.
func readReviewUsage(sessionDir string) store.TaskUsage {
	if sessionDir == "" {
		return store.TaskUsage{}
	}
	b, err := os.ReadFile(filepath.Join(sessionDir, "end.json"))
	if err != nil {
		return store.TaskUsage{}
	}
	var ef reviewEndFile
	if err := json.Unmarshal(b, &ef, jsonopt.Read); err != nil || ef.Stats.TokenUsage == nil {
		return store.TaskUsage{}
	}
	return store.TaskUsage{
		InputTokens:          ef.Stats.TokenUsage.Input,
		OutputTokens:         ef.Stats.TokenUsage.Output,
		CacheReadInputTokens: ef.Stats.TokenUsage.CacheRead,
		CacheCreationTokens:  ef.Stats.TokenUsage.CacheCreate,
	}
}

// reviewUsageNonZero reports whether a TaskUsage carries any spend worth recording.
func reviewUsageNonZero(u store.TaskUsage) bool {
	return u.InputTokens > 0 || u.OutputTokens > 0 || u.CacheReadInputTokens > 0 ||
		u.CacheCreationTokens > 0 || u.CostUSD > 0
}

// reviewStateDir returns the .review state directory for a run. It lives beside the
// worktree in the shared per-task dir (<worktreesDir>/<taskID>/.review), not
// inside it, so debate scratch is never staged by `git add -A`, never appears
// in the diff of the task, and is cleaned up with the task's worktree dir.
func reviewStateDir(worktreePath string) string {
	if worktreePath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(worktreePath), ".review")
}

// runReview executes one review adversarial verification run for a task and
// persists the result onto the given store (captured at scan time so a group
// switch mid-run cannot redirect the write). The task must have a non-nil
// SessionID and at least one worktree path. Returns nil on success; on error
// the review is stored as not finished and waits for a person to ask again.
func (h *Handler) runReview(ctx context.Context, s *store.Store, t store.Task) error {
	if t.SessionID == nil || *t.SessionID == "" {
		return nil
	}
	if len(t.WorktreePaths) == 0 {
		return nil
	}

	cwd := primaryWorktree(t.WorktreePaths)
	diff, diffErr := taskDiffForAgent(ctx, &t)

	forks, rounds, costCap := h.reviewTuning()

	input := wadversarial.VerifyInput{
		TaskPrompt:    t.Prompt,
		Criteria:      t.Criteria, // anchors critics to the same acceptance bar as the test agent
		SessionID:     *t.SessionID,
		DiffPatch:     diff,
		Cwd:           cwd,
		StateDir:      reviewStateDir(cwd),
		ForkCount:     forks,
		MaxRounds:     rounds,
		CostCapTokens: costCap,
	}

	// Surface the run on the task timeline so a manual or auto trigger gives
	// immediate, visible feedback (the run itself takes minutes in the
	// background; without this the UI looks inert until it finishes).
	h.insertEventOrLog(ctx, s, t.ID, store.EventTypeSystem, map[string]string{
		"result": fmt.Sprintf("A review of the work was started with %s.", counted(forks, "reviewer")),
	})

	var result *wadversarial.VerifyResult
	err := diffErr
	if err == nil {
		result, err = h.verifier.Verify(ctx, input)
	}
	if ctx.Err() != nil {
		// The server is stopping. The review has no outcome, so the next start
		// picks the task up again.
		return ctx.Err()
	}
	if err != nil {
		h.breakers["auto-review"].recordFailure(&t.ID, err.Error())
		h.insertEventOrLog(ctx, s, t.ID, store.EventTypeSystem, map[string]string{
			"result": "The review was not finished: " + err.Error(),
		})
		if sErr := h.storeUnfinishedReview(ctx, s, t.ID, reviewFailed, ""); sErr != nil {
			return errors.Join(err, sErr)
		}
		return err
	}
	h.breakers["auto-review"].recordSuccess()
	if result == nil {
		// Verifier skipped (e.g., no session). Do not mark as run.
		return nil
	}

	// Attribute the run's complete usage to the task so review spend shows in the
	// usage breakdown instead of being untracked. Tokens come from review's
	// session end.json, except the proposer's cache tokens; cost is the USD
	// review reports. This runs before the still-waiting guard because the spend
	// happened regardless of whether the result is persisted below.
	usage := readReviewUsage(result.SessionDir)
	usage.CostUSD = result.USD
	usage.CacheReadInputTokens += result.Unbudgeted.Read
	usage.CacheCreationTokens += result.Unbudgeted.Creation
	if reviewUsageNonZero(usage) {
		if uErr := s.AccumulateSubAgentUsage(ctx, t.ID, store.SandboxActivityReview, usage); uErr != nil {
			logger.Handler.Warn("review: accumulate usage", "task", t.ID, "error", uErr)
		}
		if uErr := s.AppendTurnUsage(t.ID, store.TurnUsageRecord{
			Turn: t.Turns, Timestamp: time.Now().UTC(), SubAgent: store.SandboxActivityReview,
			InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
			CacheReadInputTokens: usage.CacheReadInputTokens, CacheCreationTokens: usage.CacheCreationTokens,
			CostUSD: usage.CostUSD,
		}); uErr != nil {
			logger.Handler.Warn("review: record when it was spent", "task", t.ID, "error", uErr)
		}
	}

	if result.Stopped != "" && result.Unresolved == 0 {
		reason, ok := reviewStopReasons[result.Stopped]
		if !ok {
			reason = reviewFailed
		}
		h.insertEventOrLog(ctx, s, t.ID, store.EventTypeSystem, map[string]string{
			"result": "The review was not finished. " + reason,
		})
		return h.storeUnfinishedReview(ctx, s, t.ID, reason, result.SessionDir)
	}
	if !stillWaiting(ctx, s, t.ID) {
		return nil
	}
	if err := s.UpdateTaskReview(ctx, t.ID, result.Unresolved, result.Headline, result.SessionDir); err != nil {
		return err
	}

	// Only a clean outcome lets autoimplement submit the task. With an open
	// attack the task stays in waiting until a person confirms the work or
	// resumes it, which clears the outcome and leads to a new review.
	if result.Unresolved == 0 {
		h.insertEventOrLog(ctx, s, t.ID, store.EventTypeSystem, map[string]string{
			"result": "The review found no problems.",
		})
	} else {
		h.insertEventOrLog(ctx, s, t.ID, store.EventTypeSystem, map[string]string{
			"result": fmt.Sprintf("The review found %s. Reply to the agent, or finish the task as it is.", counted(result.Unresolved, "problem")),
		})
	}
	return nil
}

const reviewFailed = "A reviewer could not be run or stopped with an error. The timeline of the task has the details."

// reviewStopReasons say to the person who reads the task why a review ended
// before the critics were done.
var reviewStopReasons = map[wadversarial.StopReason]string{
	wadversarial.StoppedByCostCap:   "The token limit for reviews was reached before the reviewers were done.",
	wadversarial.StoppedByBadOutput: "A reviewer did not answer in the expected form.",
	wadversarial.StoppedByInterrupt: "The review was interrupted.",
}

func (h *Handler) storeUnfinishedReview(ctx context.Context, s *store.Store, id uuid.UUID, reason, sessionDir string) error {
	if !stillWaiting(ctx, s, id) {
		return nil
	}
	return s.UpdateTaskReviewUnfinished(ctx, id, reason, sessionDir)
}

// stillWaiting reports whether the task has stayed in waiting during a review.
// Once it was resumed, submitted or removed the review speaks of work that has
// moved on, and its outcome is dropped.
func stillWaiting(ctx context.Context, s *store.Store, id uuid.UUID) bool {
	t, err := s.GetTask(ctx, id)
	return err == nil && t.Status == store.TaskStatusWaiting
}
