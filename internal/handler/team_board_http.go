// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/coordinator"
	failures "latere.ai/x/wallfacer/internal/failure"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failTeamAway = newFailure(http.StatusServiceUnavailable, "team_server_unavailable",
		"The server of your team does not answer. Try again in a moment.")
	failTeamOld = newFailure(http.StatusConflict, "team_server_outdated",
		"The server of your team has an older version, which has no shared boards. Update it, then try again.")
	failNoTeamBoard = newFailure(http.StatusNotFound, "team_board_not_shown",
		"This workspace shows no board of a team.")
	failTeamBoardShown = newFailure(http.StatusConflict, "team_board_shown",
		"This workspace shows a board of a team already.")
	failTeamBoardNotFound = newFailure(http.StatusNotFound, "team_board_not_found",
		"This board does not exist any more, or you have no access to it.")
	failTeamTaskNotFound = newFailure(http.StatusNotFound, "team_task_not_found",
		"This task is not on the board any more.")
	failTeamFolderNoHost = newFailure(http.StatusConflict, "team_board_folder_without_host",
		"A folder of this workspace has no remote at a host. A team can share a board only when all of its folders are repositories that the others can get.")
	failTeamBoardKey = newFailure(http.StatusConflict, "team_board_key_refused",
		"A small reference could not be pushed to one of the repositories. It shows who has access to the code, so a board needs it. Check that you can push there, then try again.")
	failTeamFoldersMissing = newFailure(http.StatusConflict, "team_board_folders_missing",
		"Some repositories of this board are not on this computer yet. Choose the folder of each.")
	failTeamFolderOther = newFailure(http.StatusConflict, "team_board_folder_of_other_repository",
		"This folder is not a copy of a repository of the board.")
	failTeamFolders = newFailure(http.StatusConflict, "team_board_folders_fixed",
		"The team shares this board for the repositories that it has now. Choose folders of the same ones.")
	failHandOver = newFailure(http.StatusConflict, "task_not_handed_over",
		"The work on this task could not be pushed, so the task is still yours. The server log has the reason.")
	failHandOverHalf = newFailure(http.StatusConflict, "task_work_half_done",
		"The agent has left a rebase or a merge half way. Ask it to finish that, then hand the task over.")
	failHandOverNested = newFailure(http.StatusConflict, "task_work_nested",
		"The agent has made a Git repository inside the working copy, and its files would get lost. Ask it to remove the .git folder there, then hand the task over.")
	failHandOverLanded = newFailure(http.StatusConflict, "task_work_landed",
		"The work on this task is landing or has landed, so it cannot be handed over.")
)

// failTeam answers a request for which the server of the team was asked. What that has
// refused is told in its own words, and other is the failure when none of this is the reason.
func failTeam(w http.ResponseWriter, r *http.Request, err error, other failure) {
	if refusal, ok := errors.AsType[*joining.Refusal](err); ok && refusal.Status < http.StatusInternalServerError {
		httpjson.WriteError(w, refusal.Status, httpjson.Error{Code: refusal.Code, Message: refusal.Message})
		return
	}
	if key, ok := errors.AsType[*teamboards.KeyError](err); ok {
		failWith(w, r, failTeamBoardKey, err, map[string]any{"repository": key.Repository})
		return
	}
	_, away := errors.AsType[*joining.Away](err)
	_, broken := errors.AsType[*joining.Refusal](err)
	_, half := errors.AsType[*runner.Unfinished](err)
	_, nested := errors.AsType[*runner.Nested](err)
	switch {
	case errors.Is(err, teamboards.ErrNoServer), errors.Is(err, joining.ErrGone):
		fail(w, r, failNoTeam, err)
	case errors.Is(err, teamboards.ErrOld):
		fail(w, r, failTeamOld, err)
	case away, broken:
		fail(w, r, failTeamAway, err)
	case half:
		fail(w, r, failHandOverHalf, err)
	case nested:
		fail(w, r, failHandOverNested, err)
	case errors.Is(err, errAlreadyLanded):
		fail(w, r, failHandOverLanded, err)
	default:
		fail(w, r, other, err)
	}
}

// teamDesk returns the desk of the board that the workspace shows, or answers that there is
// none.
func (b *Board) teamDesk(w http.ResponseWriter, r *http.Request) (*desk.Desk, bool) {
	d := b.desk.Load()
	if d == nil {
		fail(w, r, failNoTeamBoard, nil)
	}
	return d, d != nil
}

// ShareWorkspace makes a board of the workspace that the team shares. All tasks that are not
// over are on it from then on.
func (b *Board) ShareWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Name string `json:"name"` // empty for that of the workspace
	}](w, r)
	if !ok {
		return
	}
	ws := b.record()
	at := b.boardsOf(ws.Organization)
	switch {
	case b.joined(ws.Organization) == nil:
		fail(w, r, failNoTeam, nil)
		return
	case ws.TeamBoard != nil:
		fail(w, r, failTeamBoardShown, nil)
		return
	}
	folders := repositoriesOf(ws.Folders)
	for _, folder := range ws.Folders {
		if coordinator.RepoKey(folder) == "" {
			failWith(w, r, failTeamFolderNoHost, nil, map[string]any{"folder": folder})
			return
		}
	}
	// What has begun is finished, also when the browser has gone.
	ctx := context.WithoutCancel(r.Context())
	id, err := at.Share(ctx, cmp.Or(req.Name, ws.Label()), folders)
	if err != nil {
		failTeam(w, r, err, failTeamAway)
		return
	}
	ws, err = b.workspace.Update(b.id, func(ws *workspace.Workspace) error {
		ws.Shown, ws.TeamBoard = false, &workspace.TeamBoard{ID: id, Repositories: slices.Sorted(maps.Keys(folders))}
		return nil
	})
	if err != nil {
		// Without it, a board that nobody shows would stay at the server.
		if err := at.TakeDown(ctx, id, folders); err != nil {
			logger.Handler.WarnContext(ctx, "a board of the team that no workspace shows is still at the server", "board", id, "error", err)
		}
		fail(w, r, failWorkspaceNotSaved, err)
		return
	}
	b.readTeamBoard()
	b.syncTeam(ctx, b.desk.Load(), true)
	b.boards.changed.Publish(struct{}{})
	reply.JSON(w, http.StatusOK, b.workspaceDTO(r, ws))
}

// ChangeTeamBoard gives the board another name or another owner.
func (b *Board) ChangeTeamBoard(w http.ResponseWriter, r *http.Request) { b.passToTeam(w, r, "") }

// TakeDownTeamBoard ends that the team shares the board. The tasks here stay, as those of
// the person alone.
func (b *Board) TakeDownTeamBoard(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	err := b.boardsOf(b.record().Organization).TakeDown(ctx, d.Board(), repositoriesOf(b.Folders()))
	if err != nil && !teamboards.IsRefused(err, "not_found") {
		failTeam(w, r, err, failTeamAway)
		return
	}
	b.leaveTeamBoard(w, r, d)
}

// LeaveTeamBoard has the workspace show the tasks of the person alone again. Those that are
// theirs on the board go back to the team.
func (b *Board) LeaveTeamBoard(w http.ResponseWriter, r *http.Request) {
	if d, ok := b.teamDesk(w, r); ok {
		b.leaveTeamBoard(w, r, d)
	}
}

func (b *Board) leaveTeamBoard(w http.ResponseWriter, r *http.Request, d *desk.Desk) {
	if err := d.Leave(context.WithoutCancel(r.Context())); err != nil {
		failTeam(w, r, err, failTaskNotSaved)
		return
	}
	ws, err := b.workspace.Update(b.id, func(ws *workspace.Workspace) error { ws.TeamBoard = nil; return nil })
	if err != nil {
		fail(w, r, failWorkspaceNotSaved, err)
		return
	}
	b.readTeamBoard()
	b.boards.changed.Publish(struct{}{})
	reply.JSON(w, http.StatusOK, b.workspaceDTO(r, ws))
}

// passToTeam makes the request of the page at the server, whose answer is that of this one,
// and brings the workspace up to date when it has changed something. path is what the
// address has behind the board.
func (b *Board) passToTeam(w http.ResponseWriter, r *http.Request, path string) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	body, ok := failures.ReadBody(w, r)
	if !ok {
		return
	}
	b.askTeam(w, r, d, path, body)
}

// tellTeam is passToTeam for a request that this computer has read itself.
func (b *Board) tellTeam(w http.ResponseWriter, r *http.Request, d *desk.Desk, path string, req any) {
	body, err := json.Marshal(req, jsonopt.Write)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	b.askTeam(w, r, d, path, body)
}

func (b *Board) askTeam(w http.ResponseWriter, r *http.Request, d *desk.Desk, path string, body []byte) {
	status, answer, err := b.boardsOf(b.record().Organization).Pass(r.Context(), r.Method, "/"+d.Board()+path, body)
	if err == nil && status >= http.StatusInternalServerError {
		err = &joining.Refusal{Status: status}
	}
	if err != nil {
		failTeam(w, r, err, failTeamAway)
		return
	}
	if r.Method != http.MethodGet {
		// Also when it was refused: what the page shows may be old.
		b.syncTeam(context.WithoutCancel(r.Context()), d, true)
	}
	if len(answer) == 0 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(answer); err != nil {
		logger.Handler.DebugContext(r.Context(), "the page has gone before it had its answer", "error", err)
	}
}

// passTask is passToTeam for a request about one task.
func (b *Board) passTask(w http.ResponseWriter, r *http.Request, rest string) {
	if id, ok := teamTask(w, r); ok {
		b.passToTeam(w, r, "/tasks/"+id+rest)
	}
}

// teamTask returns the task of the board that the address names.
func teamTask(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, err := uuid.Parse(r.PathValue("task"))
	if err != nil {
		fail(w, r, failTeamTaskNotFound, err)
	}
	return id.String(), err == nil
}

// WriteTeamTask puts a task on the board that nobody has yet.
func (b *Board) WriteTeamTask(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	if n, ok := decodeBody[teamboard.NewTask](w, r); ok && giveTeamFiles(w, r, d, "", n.Text) {
		b.tellTeam(w, r, d, "/tasks", n)
	}
}

// giveTeamFiles has the server keep the files that were added to a text on this computer, or
// answers why it cannot.
func giveTeamFiles(w http.ResponseWriter, r *http.Request, d *desk.Desk, task string, text teamboard.Text) bool {
	err := d.GiveFiles(r.Context(), task, text.Files)
	if err != nil {
		failTeam(w, r, err, failGivenFileUnreadable)
	}
	return err == nil
}

// ServeTeamFile answers with a file that a text on the board names.
func (b *Board) ServeTeamFile(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("file"))
	if err != nil {
		fail(w, r, failInvalidID, err)
		return
	}
	file, err := d.File(r.Context(), id)
	if err != nil && !errors.Is(err, attachment.ErrGone) {
		failTeam(w, r, err, failGivenFileUnreadable)
		return
	}
	serveFile(w, r, file, err)
}

// GetTeamTask returns all of a task of the board.
func (b *Board) GetTeamTask(w http.ResponseWriter, r *http.Request) { b.passTask(w, r, "") }

// EditTeamTask changes the text of a task of the board.
func (b *Board) EditTeamTask(w http.ResponseWriter, r *http.Request) {
	id, ok := teamTask(w, r)
	if !ok {
		return
	}
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	if change, ok := decodeBody[teamboard.TextChange](w, r); ok && giveTeamFiles(w, r, d, id, change.Text) {
		b.tellTeam(w, r, d, "/tasks/"+id, change)
	}
}

// WithdrawTeamTask takes a task from the board.
func (b *Board) WithdrawTeamTask(w http.ResponseWriter, r *http.Request) { b.passTask(w, r, "") }

// MoveTeamTask gives a task another place in the backlog.
func (b *Board) MoveTeamTask(w http.ResponseWriter, r *http.Request) { b.passTask(w, r, "/move") }

// SayOnTeamTask puts a message on a task of the board.
func (b *Board) SayOnTeamTask(w http.ResponseWriter, r *http.Request) {
	b.passTask(w, r, "/messages")
}

// ChangeTeamTaskOwner does something about who carries a task. One that is given back goes
// with the work that was done here, which is pushed first.
func (b *Board) ChangeTeamTaskOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := teamTask(w, r)
	if !ok {
		return
	}
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	change, ok := decodeBody[teamboard.OwnerChange](w, r)
	if !ok {
		return
	}
	if change.Do != teamboard.GiveBack {
		b.tellTeam(w, r, d, "/tasks/"+id+"/owner", change)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	err := d.GiveBack(ctx, id, change.To)
	b.syncTeam(ctx, d, true)
	if err != nil {
		failTeam(w, r, err, failHandOver)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SeeTaskText says that the person has read a text that somebody else has changed.
func (b *Board) SeeTaskText(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := b.store.TextSeen(r.Context(), id); err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// teamBoardHere is a board of the team as this computer has it.
//
//ts:export TeamBoardHere
type teamBoardHere struct {
	teamboard.Board
	Organization string `json:"organization"` // the ID of the one that shares it
	Workspace    string `json:"workspace"`    // the ID of the one here that shows it, or empty
	// Missing are the repositories of which no workspace here has a folder.
	Missing []string `json:"missing"`
}

// teamBoardsHere are those that the person sees.
//
//ts:export TeamBoardsHere
type teamBoardsHere struct {
	Boards []teamBoardHere `json:"boards"`
}

// ListTeamBoards returns the boards that the organizations of the person share and that the
// person sees. There are none at a server that knows no boards.
func (h *Handler) ListTeamBoards(w http.ResponseWriter, r *http.Request) {
	out := teamBoardsHere{Boards: []teamBoardHere{}}
	boards, err := h.sharedBoards(r.Context())
	if err != nil {
		failTeam(w, r, err, failTeamAway)
		return
	}
	list, err := h.workspace.ListWorkspaces(h.caller(r))
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	folders := repositoriesOf(foldersOf(list))
	for _, board := range boards {
		here := teamBoardHere{Board: board.Board, Organization: board.organization, Missing: []string{}}
		if ws := showing(list, board.ID); ws != nil {
			here.Workspace = ws.ID
		} else {
			here.Missing = missingFrom(folders, board.Repositories)
		}
		out.Boards = append(out.Boards, here)
	}
	reply.JSON(w, http.StatusOK, out)
}

// ofTeam is a board of an organization.
type ofTeam struct {
	teamboard.Board
	organization string
}

// sharedBoards asks all organizations for the boards that the person sees. One that does not
// answer keeps those of the others from nobody, so there is an error only when none does.
func (h *Handler) sharedBoards(ctx context.Context) ([]ofTeam, error) {
	teams := h.teams.Joined()
	said, failed := make([][]teamboard.Board, len(teams)), make([]error, len(teams))
	var asked sync.WaitGroup
	for i, t := range teams {
		asked.Go(func() { said[i], failed[i] = h.boardsOf(t.ID).List(ctx) })
	}
	asked.Wait()
	var all []ofTeam
	var refused error
	answered := false
	for i, t := range teams {
		switch err := failed[i]; {
		case err == nil, errors.Is(err, teamboards.ErrNoServer), errors.Is(err, teamboards.ErrOld):
			answered = true
		default:
			logger.Handler.InfoContext(ctx, "the boards of an organization are not known", "organization", t.Name, "error", err)
			refused = cmp.Or(refused, err)
		}
		for _, board := range said[i] {
			all = append(all, ofTeam{board, t.ID})
		}
	}
	if answered {
		refused = nil
	}
	return all, refused
}

// OpenTeamBoard returns the workspace that shows a board of the team, and makes one when
// there is none. Its folders are those that other workspaces have of the same repositories,
// and otherwise the ones that the request names.
func (h *Handler) OpenTeamBoard(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeOptionalBody[struct {
		Folders []string `json:"folders"`
	}](w, r)
	if !ok {
		return
	}
	list, err := h.workspace.ListWorkspaces(h.caller(r))
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	id := r.PathValue("board")
	if ws := showing(list, id); ws != nil {
		reply.JSON(w, http.StatusOK, h.workspaceDTO(r, *ws))
		return
	}
	boards, err := h.sharedBoards(r.Context())
	if err != nil {
		failTeam(w, r, err, failTeamAway)
		return
	}
	i := slices.IndexFunc(boards, func(b ofTeam) bool { return b.ID == id })
	if i < 0 {
		fail(w, r, failTeamBoardNotFound, nil)
		return
	}
	board := boards[i]
	for _, folder := range req.Folders {
		if !slices.Contains(board.Repositories, coordinator.RepoKey(workspace.FromHome(folder))) {
			failWith(w, r, failTeamFolderOther, nil, map[string]any{"folder": folder})
			return
		}
	}
	known := repositoriesOf(append(req.Folders, foldersOf(list)...))
	if missing := missingFrom(known, board.Repositories); len(missing) > 0 {
		failWith(w, r, failTeamFoldersMissing, nil, map[string]any{"repositories": missing})
		return
	}
	var folders []string
	for _, repository := range board.Repositories {
		folders = append(folders, known[repository])
	}
	ws, err := h.workspace.Create(board.Name, folders, h.caller(r), func(ws *workspace.Workspace) error {
		ws.Organization, ws.TeamBoard = board.organization, &workspace.TeamBoard{ID: id, Repositories: board.Repositories}
		return nil
	})
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, h.workspaceDTO(r, ws))
}

// showing returns the workspace that shows a board, or nil.
func showing(list []workspace.Workspace, board string) *workspace.Workspace {
	i := slices.IndexFunc(list, func(ws workspace.Workspace) bool { return ws.TeamBoard != nil && ws.TeamBoard.ID == board })
	if i < 0 {
		return nil
	}
	return &list[i]
}

func foldersOf(list []workspace.Workspace) []string {
	var folders []string
	for _, ws := range list {
		if !ws.Dormant {
			folders = append(folders, ws.Folders...)
		}
	}
	return folders
}

// missingFrom returns the repositories for which there is no folder.
func missingFrom(folders map[string]string, repositories []string) []string {
	return slices.DeleteFunc(slices.Clone(repositories), func(repository string) bool { return folders[repository] != "" })
}

// leaving is how long the server may take when a workspace is deleted. What it does not hear
// of by then stays the person's on the board, where its owner can take it from them.
const leaving = 10 * time.Second

// giveTeamItsTasks gives the tasks back that the person has on the board of the team, before
// their workspace is deleted.
func (h *Handler) giveTeamItsTasks(ctx context.Context, ws workspace.Workspace) {
	if ws.TeamBoard == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, leaving)
	defer cancel()
	if err := h.AtWorkspace(ws.ID, func(b *Board) error {
		if d := b.desk.Load(); d != nil {
			return d.Leave(ctx)
		}
		return nil
	}); err != nil {
		logger.Handler.WarnContext(ctx, "the board of the team still names the person as the owner of tasks that are deleted here", "workspace", ws.ID, "error", err)
	}
}
