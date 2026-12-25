// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// BoardManifest is the JSON structure written to board.json inside each
// task container, giving Claude visibility into sibling tasks on the board.
type BoardManifest struct {
	GeneratedAt time.Time   `json:"generated_at"`
	SelfTaskID  string      `json:"self_task_id"`
	Tasks       []BoardTask `json:"tasks"`
}

// BoardTask is a sanitized view of a single task exposed in board.json.
// SessionID is deliberately absent to prevent session hijacking.
type BoardTask struct {
	ID            string           `json:"id"`
	ShortID       string           `json:"short_id"`
	Title         string           `json:"title,omitempty"`
	Prompt        string           `json:"prompt"`
	Status        store.TaskStatus `json:"status"`
	IsSelf        bool             `json:"is_self"`
	Turns         int              `json:"turns"`
	Result        *string          `json:"result"`
	StopReason    *string          `json:"stop_reason"`
	Usage         store.TaskUsage  `json:"usage"`
	BranchName    string           `json:"branch_name,omitempty"`
	WorktreeMount *string          `json:"worktree_mount"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// sharesWorkspace reports whether a task's worktree paths overlap with any of
// the self task's workspace paths. Tasks with no worktrees (e.g. backlog) are
// considered to share all workspaces so they appear in board context.
func sharesWorkspace(worktreePaths map[string]string, selfWorkspaces map[string]struct{}) bool {
	if len(worktreePaths) == 0 {
		return true // backlog tasks have no worktrees; include them
	}
	for repoPath := range worktreePaths {
		if _, ok := selfWorkspaces[repoPath]; ok {
			return true
		}
	}
	return false
}

// canMountWorktree reports whether a sibling task's worktrees are eligible
// for read-only mounting based on its status.
func canMountWorktree(status store.TaskStatus, worktreePaths map[string]string) bool {
	switch status {
	case store.TaskStatusWaiting, store.TaskStatusFailed:
		return true
	case store.TaskStatusDone:
		// Only if at least one worktree directory still exists on disk.
		for _, wt := range worktreePaths {
			if info, err := os.Stat(wt); err == nil && info.IsDir() {
				return true
			}
		}
		return false
	default:
		// backlog (no worktree), in_progress (actively modified),
		// cancelled/archived (worktrees cleaned up).
		return false
	}
}

// generateBoardContextAndMounts is the fused board-context generator.
// It produces both the board.json bytes and the sibling-mount map in a single
// store.ListTasks call.
//
// Size-limiting design:
//   - The self-task entry receives its full Prompt and Result.
//   - Sibling task entries have Prompt truncated to 500 chars and Result to 1000.
//   - After marshaling, if the manifest exceeds 64 KB a warning is logged.
func (r *Runner) generateBoardContextAndMounts(selfTaskID uuid.UUID, mountWorktrees bool) ([]byte, map[string]map[string]string, error) {
	h := r.homeOf(selfTaskID)
	if h.store == nil {
		return nil, nil, nil
	}
	tasks, err := h.store.ListTasks(r.shutdownCtx, false)
	if err != nil {
		return nil, nil, err
	}

	// Build the set of workspace repo paths the self task is operating on.
	// Siblings are only visible if they share at least one workspace.
	selfWorkspaces := map[string]struct{}{}
	for _, t := range tasks {
		if t.ID == selfTaskID {
			for repoPath := range t.WorktreePaths {
				selfWorkspaces[repoPath] = struct{}{}
			}
			break
		}
	}
	// If the self task has no worktrees (e.g. backlog), fall back to the
	// folders of its workspace so board context is still useful.
	workspaces := h.folders
	if len(selfWorkspaces) == 0 && len(workspaces) > 0 {
		for _, ws := range workspaces {
			ws = strings.TrimSpace(ws)
			if ws != "" {
				selfWorkspaces[ws] = struct{}{}
			}
		}
	}

	boardTasks := make([]BoardTask, 0, len(tasks))
	mounts := make(map[string]map[string]string)
	for _, t := range tasks {
		isSelf := t.ID == selfTaskID
		shortID := t.ID.String()[:8]

		// Skip siblings that do not share any workspace with the self task.
		if !isSelf && len(selfWorkspaces) > 0 && !sharesWorkspace(t.WorktreePaths, selfWorkspaces) {
			continue
		}

		var worktreeMount *string
		if mountWorktrees && !isSelf && canMountWorktree(t.Status, t.WorktreePaths) && len(t.WorktreePaths) > 0 {
			// Compute the container mount path for the first workspace.
			// All sibling worktrees are mounted under /workspace/.tasks/worktrees/<short-id>/.
			for repoPath := range t.WorktreePaths {
				basename := filepath.Base(repoPath)
				p := "/workspace/.tasks/worktrees/" + shortID + "/" + basename
				worktreeMount = &p
				break // just indicate the mount root; multiple repos follow the same pattern
			}
			// Record host-side mount paths for sibling worktrees.
			mounts[shortID] = make(map[string]string, len(t.WorktreePaths))
			maps.Copy(mounts[shortID], t.WorktreePaths)
		}

		prompt := t.Prompt
		result := t.Result
		turns := t.Turns

		if !isSelf {
			// Limit sibling task text fields to keep board.json compact.
			prompt = truncate(t.Prompt, 500)
			if result != nil {
				s := truncate(*result, 1000)
				result = &s
			}
			// Sibling turn counts are not useful for cross-task awareness;
			// omit them to reduce noise.
			turns = 0
		}

		boardTasks = append(boardTasks, BoardTask{
			ID:            t.ID.String(),
			ShortID:       shortID,
			Title:         t.Title,
			Prompt:        prompt,
			Status:        t.Status,
			IsSelf:        isSelf,
			Turns:         turns,
			Result:        result,
			StopReason:    t.StopReason,
			Usage:         t.Usage,
			BranchName:    t.BranchName,
			WorktreeMount: worktreeMount,
			CreatedAt:     t.CreatedAt,
			UpdatedAt:     t.UpdatedAt,
		})
	}

	if len(mounts) == 0 {
		mounts = nil
	}

	manifest := BoardManifest{
		GeneratedAt: time.Now(),
		SelfTaskID:  selfTaskID.String(),
		Tasks:       boardTasks,
	}

	jsonBytes, err := json.Marshal(manifest, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return nil, nil, err
	}

	// Manifest size guard: warn when the file would exceed 64 KB so that
	// operators are notified before token costs become significant.
	if len(jsonBytes) > constants.MaxBoardManifestBytes {
		sizes := make([]struct {
			id    string
			bytes int
		}, 0, len(boardTasks))
		for _, bt := range boardTasks {
			if b, merr := json.Marshal(bt, jsonopt.Write); merr == nil {
				sizes = append(sizes, struct {
					id    string
					bytes int
				}{id: bt.ShortID, bytes: len(b)})
			}
		}
		logBoardManifestSizeWarning(sizes, len(jsonBytes))
	}

	return jsonBytes, mounts, nil
}

// GenerateBoardManifest builds the board manifest for selfTaskID.
// Pass uuid.Nil when there is no self-task (e.g. the debug endpoint).
// Pass mountWorktrees=false when worktree paths are not needed.
func (r *Runner) GenerateBoardManifest(ctx context.Context, selfTaskID uuid.UUID, mountWorktrees bool) (*BoardManifest, error) {
	_ = ctx // context not forwarded; generateBoardContextAndMounts uses background context internally
	jsonBytes, _, err := r.generateBoardContextAndMounts(selfTaskID, mountWorktrees)
	if err != nil {
		return nil, err
	}
	var m BoardManifest
	if err := json.Unmarshal(jsonBytes, &m, jsonopt.Read); err != nil {
		return nil, err
	}
	return &m, nil
}

// logBoardManifestSizeWarning logs a warning that board.json has grown large,
// and lists the top-5 tasks by estimated serialized size to help operators
// pinpoint the source of the bloat. sizes contains pre-computed per-task byte
// counts collected by the caller during serialization.
func logBoardManifestSizeWarning(sizes []struct {
	id    string
	bytes int
}, totalBytes int) {
	slices.SortFunc(sizes, func(a, b struct {
		id    string
		bytes int
	}) int {
		return cmp.Compare(b.bytes, a.bytes)
	})

	top := sizes
	if len(top) > 5 {
		top = top[:5] // utf8-safe: element slice, not a string
	}

	args := []any{"total_bytes", totalBytes}
	for i, ts := range top {
		args = append(args, fmt.Sprintf("task%d", i+1), fmt.Sprintf("%s (%d B)", ts.id, ts.bytes))
	}
	logger.Runner.Warn("board manifest is large", args...)
}

// writeBoardDir writes board.json to a new temp directory under baseDir and
// returns the directory path. The caller must defer os.RemoveAll(dir).
// baseDir must be a path accessible to Docker bind mounts (e.g. under $HOME).
// When baseDir is empty, os.TempDir() is used as the fallback.
func writeBoardDir(data []byte, baseDir string) (string, error) {
	dir, err := os.MkdirTemp(baseDir, "wallfacer-board-*")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "board.json"), data, 0644); err != nil {
		_ = os.RemoveAll(dir)

		return "", err
	}
	return dir, nil
}

// boardEnv tells an agent where the board and the worktrees of the other tasks
// are described. dir is the folder of the board; without one there is neither.
func boardEnv(dir string, siblings map[string]map[string]string) map[string]string {
	env := map[string]string{}
	if dir == "" {
		return env
	}
	board := filepath.Join(dir, "board.json")
	if _, err := os.Stat(board); err == nil {
		env["WALLFACER_BOARD_JSON"] = board
	}
	manifest, err := writeSiblingManifest(dir, siblings)
	if err != nil {
		logger.Runner.Warn("write the list of sibling worktrees", "error", err)
	}
	if manifest != "" {
		env["WALLFACER_SIBLING_WORKTREES_JSON"] = manifest
	}
	return env
}

// writeSiblingManifest serializes the siblingMounts map to
// boardDir/sibling_worktrees.json. Returns the absolute path and nil on
// success, or "" and nil when the map is empty (nothing to write).
func writeSiblingManifest(boardDir string, siblingMounts map[string]map[string]string) (string, error) {
	if len(siblingMounts) == 0 {
		return "", nil
	}
	path := filepath.Join(boardDir, "sibling_worktrees.json")
	data, err := json.Marshal(siblingMounts, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return "", err
	}
	if err := atomicfile.Write(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}
