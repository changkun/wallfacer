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

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/store"
)

// BoardManifest is the JSON structure written to board.json for each agent that works on a task,
// and for that of a chat. It shows the agent the tasks of its project.
type BoardManifest struct {
	GeneratedAt time.Time   `json:"generated_at"`
	SelfTaskID  string      `json:"self_task_id,omitempty"` // empty for a chat
	Tasks       []BoardTask `json:"tasks"`
	// Elsewhere are the open tasks of the other projects.
	Elsewhere []ElsewhereTask `json:"other_projects,omitempty"`
}

// ElsewhereTask is all that an agent sees of a task in another project: to whom it can write.
type ElsewhereTask struct {
	ShortID string `json:"short_id"`
	Title   string `json:"title"`
	Project string `json:"project"`
}

// BoardTask is a sanitized view of a single task exposed in board.json.
// SessionID is deliberately absent to prevent session hijacking.
type BoardTask struct {
	ID         string           `json:"id"`
	ShortID    string           `json:"short_id"`
	Title      string           `json:"title,omitempty"`
	Prompt     string           `json:"prompt"`
	Status     store.TaskStatus `json:"status"`
	IsSelf     bool             `json:"is_self"`
	Turns      int              `json:"turns"`
	Result     *string          `json:"result"`
	StopReason *string          `json:"stop_reason"`
	Usage      store.TaskUsage  `json:"usage"`
	BranchName string           `json:"branch_name,omitempty"`
	// WorktreeMount is the folder of the sibling's first repository. All of them
	// are in the list of sibling worktrees that the agent gets as well.
	WorktreeMount *string `json:"worktree_mount"`
	// WaitsFor are the short ids of the tasks that have to be done first, or that
	// this one has asked something.
	WaitsFor []string `json:"waits_for,omitempty"`
	// Files are those that the task has changed and that are not merged, up to
	// maxBoardFiles of them. MoreFiles is the number of the others.
	Files     []string `json:"files,omitempty"`
	MoreFiles int      `json:"more_files,omitzero"`
	// Merged is, by the name of the folder, the last commit of the work that has
	// landed.
	Merged    map[string]string `json:"merged,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// maxBoardFiles is how many files of a task the board names.
const maxBoardFiles = 100

// neighbours returns the tasks that the owner of a task may see, itself included.
// A task without an owner was made while nobody was signed in.
func neighbours(ctx context.Context, s *store.Store, self uuid.UUID, archived bool) []store.Task {
	var owner *store.Principal
	if t, ok := s.FindTask(ctx, nil, self); ok && (t.CreatedBy != "" || t.OrgID != "") {
		owner = &store.Principal{Sub: t.CreatedBy, OrgID: t.OrgID}
	}
	return s.TasksForPrincipal(ctx, owner, archived)
}

// isOpen reports whether somebody works on a task, or will, so that it reads messages.
func isOpen(t *store.Task) bool {
	return !t.IsRoutine() && !t.Status.IsFinished()
}

// inOtherProjects takes the tasks that are not in the project of self out of a list, and
// returns what an agent sees of those that are open. Without a self it takes none out.
func inOtherProjects(s *store.Store, self uuid.UUID, tasks []store.Task) (its []store.Task, others []ElsewhereTask) {
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == self })
	if i < 0 {
		return tasks, nil
	}
	return ofProject(s, tasks[i].Project, tasks)
}

// ofProject returns the tasks of a list that are in a project, and what an agent sees of the
// open ones that are in another.
func ofProject(s *store.Store, project string, tasks []store.Task) (its []store.Task, others []ElsewhereTask) {
	for _, t := range tasks {
		if t.Project == project {
			its = append(its, t)
		} else if isOpen(&t) {
			others = append(others, ElsewhereTask{ShortID: t.ID.String()[:8], Title: t.Label(), Project: s.Projects().Name(t.Project)})
		}
	}
	return its, others
}

// waitsFor returns the short ids of the tasks that a task waits for.
func waitsFor(t *store.Task, all []store.Task) (ids []string) {
	if t.Status == store.TaskStatusBacklog {
		for _, id := range t.DependsOn {
			if !slices.ContainsFunc(all, func(t store.Task) bool { return t.ID.String() == id && t.HasLanded() }) {
				ids = append(ids, id[:min(8, len(id))]) // utf8-safe: a UUID
			}
		}
	}
	for _, q := range t.Asked {
		ids = append(ids, q.Task.String()[:8])
	}
	return ids
}

// merged returns the commits of the work that has landed, by the name of the
// folder.
func merged(t *store.Task) map[string]string {
	commits := map[string]string{}
	for folder, commit := range t.LandedCommits() {
		commits[filepath.Base(folder)] = commit
	}
	return commits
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
	case store.TaskStatusWaiting, store.TaskStatusFailed, store.TaskStatusDone:
		// Only when files are there: they can be put away, or have landed.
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

// generateBoardContextAndMounts returns the board.json of the agent of a task, and the worktrees
// of the other tasks that it may read, from a single read of the store.
//
// Size-limiting design:
//   - The self-task entry receives its full Prompt and Result.
//   - Sibling task entries have Prompt truncated to 500 chars and Result to 1000.
//   - After marshaling, if the manifest exceeds 64 KB a warning is logged.
func (r *Runner) generateBoardContextAndMounts(h home, selfTaskID uuid.UUID, mountWorktrees bool) ([]byte, map[string]map[string]string, error) {
	if h.store == nil {
		return nil, nil, nil
	}
	all := neighbours(r.shutdownCtx, h.store, selfTaskID, false)
	tasks, elsewhere := inOtherProjects(h.store, selfTaskID, all)
	return r.boardOf(r.shutdownCtx, h, boardView{self: selfTaskID.String(), tasks: tasks, all: all, elsewhere: elsewhere, worktrees: mountWorktrees})
}

// BoardForChat returns the board.json of the agent of a chat: the tasks of a project of the
// workspace with this key that the person who has written may see.
func (r *Runner) BoardForChat(ctx context.Context, key, project string, person *store.Principal) ([]byte, error) {
	h := r.homeAt(key)
	all := h.store.TasksForPrincipal(ctx, person, false)
	tasks, elsewhere := ofProject(h.store, project, all)
	board, _, err := r.boardOf(ctx, h, boardView{tasks: tasks, all: all, elsewhere: elsewhere, worktrees: true})
	return board, err
}

// A boardView is what an agent sees of a board.
type boardView struct {
	self      string // the ID of its own task, or empty
	tasks     []store.Task
	all       []store.Task // with those that the tasks can wait for
	elsewhere []ElsewhereTask
	worktrees bool // whether it reads the files of the other tasks
}

func (r *Runner) boardOf(ctx context.Context, h home, v boardView) ([]byte, map[string]map[string]string, error) {
	// Build the set of workspace repo paths the self task is operating on.
	// Siblings are only visible if they share at least one workspace.
	selfWorkspaces := map[string]struct{}{}
	for _, t := range v.tasks {
		if t.ID.String() == v.self {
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

	boardTasks := make([]BoardTask, 0, len(v.tasks))
	mounts := make(map[string]map[string]string)
	for i := range v.tasks {
		t := &v.tasks[i]
		isSelf := t.ID.String() == v.self
		shortID := t.ID.String()[:8]

		// Skip siblings that do not share any workspace with the self task.
		if !isSelf && len(selfWorkspaces) > 0 && !sharesWorkspace(t.WorktreePaths, selfWorkspaces) {
			continue
		}

		var worktreeMount *string
		if v.worktrees && !isSelf && canMountWorktree(t.Status, t.WorktreePaths) && len(t.WorktreePaths) > 0 {
			first := t.WorktreePaths[slices.Min(slices.Collect(maps.Keys(t.WorktreePaths)))]
			worktreeMount = &first
			mounts[shortID] = make(map[string]string, len(t.WorktreePaths))
			maps.Copy(mounts[shortID], t.WorktreePaths)
		}

		prompt := t.Prompt
		result := t.Result
		turns := t.Turns

		if !isSelf {
			// Limit sibling task text fields to keep board.json compact.
			prompt = sanitize.Truncate(t.Prompt, 500)
			if result != nil {
				s := sanitize.Truncate(*result, 1000)
				result = &s
			}
			// Sibling turn counts are not useful for cross-task awareness;
			// omit them to reduce noise.
			turns = 0
		}

		files, more := r.filesOf(ctx, h, t, false), 0
		if len(files) > maxBoardFiles {
			files, more = files[:maxBoardFiles], len(files)-maxBoardFiles // utf8-safe: element slice, not a string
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
			WaitsFor:      waitsFor(t, v.all),
			Files:         files,
			MoreFiles:     more,
			Merged:        merged(t),
			CreatedAt:     t.CreatedAt,
			UpdatedAt:     t.UpdatedAt,
		})
	}

	if len(mounts) == 0 {
		mounts = nil
	}

	manifest := BoardManifest{
		GeneratedAt: time.Now(),
		SelfTaskID:  v.self,
		Tasks:       boardTasks,
		Elsewhere:   v.elsewhere,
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

// boardEnv tells an agent where the board and the worktrees of the other tasks
// are described, as far as they are.
func boardEnv(f taskFolder, siblings map[string]map[string]string) map[string]string {
	env := map[string]string{}
	if _, err := os.Stat(f.board()); err != nil {
		return env
	}
	env["WALLFACER_BOARD_JSON"] = f.board()
	manifest, err := writeSiblingManifest(string(f), siblings)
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
	if err := wholefile.Write(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}
