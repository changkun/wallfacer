// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failNoTeamBoard = failure.New(failure.NotFound, "team_board_not_shown",
		"This workspace has no team board.")
	failTeamBoardShown = failure.New(failure.Conflict, "team_board_shown",
		"This workspace already has a team board.")
	failTeamBoardNotFound = failure.New(failure.NotFound, "team_board_not_found",
		"This board no longer exists, or you have no access to it.")
	failTeamTaskNotFound = failure.New(failure.NotFound, "team_task_not_found",
		"This task is no longer on the board.")
	failTeamFolderNoHost = failure.New(failure.Conflict, "team_board_folder_without_host",
		"A folder of this workspace has no remote repository. A team board needs one for every folder.")
	failTeamFoldersMissing = failure.New(failure.Conflict, "team_board_folders_missing",
		"Some repositories of this board are missing on this computer. Choose a folder for each.")
	failTeamFolderOther = failure.New(failure.Conflict, "team_board_folder_of_other_repository",
		"This folder is not a clone of a repository of this board.")
	failTeamFolders = failure.New(failure.Conflict, "team_board_folders_fixed",
		"The repositories of a team board cannot be changed here. Choose folders of the same ones.")
	failHandOver = failure.New(failure.Conflict, "task_not_handed_over",
		"The work could not be pushed, so the task was not handed over. See the server log.")
)

// failTeam answers a request for which the server of the team was asked, see [core.TeamRefusal].
func failTeam(w http.ResponseWriter, r *http.Request, err error, other failure.Failure) {
	refuse(w, r, core.TeamRefusal(err, other))
}

// teamDesk returns the desk of the board that the workspace shows, or answers that there is
// none.
func (b *Board) teamDesk(w http.ResponseWriter, r *http.Request) (*desk.Desk, bool) {
	d := b.Desk()
	if d == nil {
		fail(w, r, failNoTeamBoard, nil)
	}
	return d, d != nil
}

// ShareWorkspace makes a board of the workspace that the team shares. All tasks that are not
// over are on it from then on.
func (b *Board) ShareWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Name string `json:"name,omitzero"` // empty for that of the workspace
	}](w, r)
	if !ok {
		return
	}
	ws := b.Record()
	at := b.BoardsOfTeam(ws.Organization)
	switch {
	case b.TeamByID(ws.Organization) == nil:
		fail(w, r, core.FailNoTeam, nil)
		return
	case ws.TeamBoard != nil:
		fail(w, r, failTeamBoardShown, nil)
		return
	}
	folders := core.RepositoriesOf(ws.Folders)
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
		failTeam(w, r, err, core.FailTeamAway)
		return
	}
	ws, err = b.ShowTeamBoard(ctx, &workspace.TeamBoard{ID: id, Repositories: slices.Sorted(maps.Keys(folders))})
	if err != nil {
		// Without it, a board that nobody shows would stay at the server.
		if err := at.TakeDown(ctx, id, folders); err != nil {
			logger.Handler.WarnContext(ctx, "a board of the team that no workspace shows is still at the server", "board", id, "error", err)
		}
		fail(w, r, failWorkspaceNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, b.ShownWorkspace(ws))
}

// ChangeTeamBoard gives the board another name or another owner.
func (b *Board) ChangeTeamBoard(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	if change, ok := decodeBody[teamboard.BoardChange](w, r); ok {
		b.tellTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) error { return at.Change(ctx, d.Board(), *change) })
	}
}

// TakeDownTeamBoard ends that the team shares the board. The tasks here stay, as those of
// the person alone.
func (b *Board) TakeDownTeamBoard(w http.ResponseWriter, r *http.Request) {
	d, ok := b.teamDesk(w, r)
	if !ok {
		return
	}
	ctx := context.WithoutCancel(r.Context())
	err := b.BoardsOfTeam(b.Record().Organization).TakeDown(ctx, d.Board(), core.RepositoriesOf(b.Folders()))
	if err != nil && !teamboards.IsRefused(err, "not_found") {
		failTeam(w, r, err, core.FailTeamAway)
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
		failTeam(w, r, err, core.FailTaskNotSaved)
		return
	}
	ws, err := b.ShowTeamBoard(r.Context(), nil)
	if err != nil {
		fail(w, r, failWorkspaceNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, b.ShownWorkspace(ws))
}

// askTeam does something at the server of the team, or answers why it was not done. When that
// is a change, the workspace is brought up to date, also when it was refused: what the page
// shows may be old then.
func (b *Board) askTeam(w http.ResponseWriter, r *http.Request, d *desk.Desk, do func(ctx context.Context, at *teamboards.Client) error) bool {
	err := do(r.Context(), b.BoardsOfTeam(b.Record().Organization))
	if r.Method != http.MethodGet {
		b.SyncTeam(context.WithoutCancel(r.Context()), d, true)
	}
	if err != nil {
		failTeam(w, r, err, core.FailTeamAway)
	}
	return err == nil
}

// tellTeam is askTeam for a request that is answered without a word.
func (b *Board) tellTeam(w http.ResponseWriter, r *http.Request, d *desk.Desk, do func(ctx context.Context, at *teamboards.Client) error) {
	if b.askTeam(w, r, d, do) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// deskTask returns the task that the address names, and the desk of its board.
func (b *Board) deskTask(w http.ResponseWriter, r *http.Request) (*desk.Desk, string, bool) {
	id, ok := teamTask(w, r)
	if !ok {
		return nil, "", false
	}
	d, ok := b.teamDesk(w, r)
	return d, id, ok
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
	n, ok := decodeBody[teamboard.NewTask](w, r)
	if !ok || !giveTeamFiles(w, r, d, "", n.Text) {
		return
	}
	var written teamboard.Task
	if b.askTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) (err error) {
		written, err = at.Write(ctx, d.Board(), *n)
		return err
	}) {
		reply.JSON(w, http.StatusCreated, written)
	}
}

// giveTeamFiles has the server keep the files that were added to a text on this computer, or
// answers why it cannot.
func giveTeamFiles(w http.ResponseWriter, r *http.Request, d *desk.Desk, task string, text teamboard.Text) bool {
	err := d.GiveFiles(r.Context(), task, text.Files)
	if err != nil {
		failTeam(w, r, err, core.FailGivenFileUnreadable)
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
		fail(w, r, core.FailInvalidID, err)
		return
	}
	file, err := d.File(r.Context(), id)
	if err != nil && !errors.Is(err, attachment.ErrGone) {
		failTeam(w, r, err, core.FailGivenFileUnreadable)
		return
	}
	serveFile(w, r, file, err)
}

// GetTeamTask returns all of a task of the board.
func (b *Board) GetTeamTask(w http.ResponseWriter, r *http.Request) {
	d, id, ok := b.deskTask(w, r)
	if !ok {
		return
	}
	var all teamboard.Detail
	if b.askTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) (err error) {
		all, err = at.Task(ctx, d.Board(), id)
		return err
	}) {
		reply.JSON(w, http.StatusOK, all)
	}
}

// EditTeamTask changes the text of a task of the board.
func (b *Board) EditTeamTask(w http.ResponseWriter, r *http.Request) {
	d, id, ok := b.deskTask(w, r)
	if !ok {
		return
	}
	change, ok := decodeBody[teamboard.TextChange](w, r)
	if !ok || !giveTeamFiles(w, r, d, id, change.Text) {
		return
	}
	var changed teamboard.Task
	if b.askTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) (err error) {
		changed, err = at.Edit(ctx, d.Board(), id, *change)
		return err
	}) {
		reply.JSON(w, http.StatusOK, changed)
	}
}

// WithdrawTeamTask takes a task from the board.
func (b *Board) WithdrawTeamTask(w http.ResponseWriter, r *http.Request) {
	if d, id, ok := b.deskTask(w, r); ok {
		b.tellTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) error { return at.Withdraw(ctx, d.Board(), id) })
	}
}

// MoveTeamTask gives a task another place in the backlog.
func (b *Board) MoveTeamTask(w http.ResponseWriter, r *http.Request) {
	d, id, ok := b.deskTask(w, r)
	if !ok {
		return
	}
	if place, ok := decodeBody[teamboard.Place](w, r); ok {
		b.tellTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) error {
			return at.Move(ctx, d.Board(), id, place.After)
		})
	}
}

// SayOnTeamTask puts a message on a task of the board.
func (b *Board) SayOnTeamTask(w http.ResponseWriter, r *http.Request) {
	d, id, ok := b.deskTask(w, r)
	if !ok {
		return
	}
	if message, ok := decodeBody[teamboard.Message](w, r); ok {
		b.tellTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) error {
			return at.Say(ctx, d.Board(), id, message.Text)
		})
	}
}

// ChangeTeamTaskOwner does something about who carries a task. One that is given back goes
// with the work that was done here, which is pushed first.
func (b *Board) ChangeTeamTaskOwner(w http.ResponseWriter, r *http.Request) {
	d, id, ok := b.deskTask(w, r)
	if !ok {
		return
	}
	change, ok := decodeBody[teamboard.OwnerChange](w, r)
	if !ok {
		return
	}
	if change.Do != teamboard.GiveBack {
		var changed teamboard.Task
		if b.askTeam(w, r, d, func(ctx context.Context, at *teamboards.Client) (err error) {
			changed, err = at.Own(ctx, d.Board(), id, *change)
			return err
		}) {
			reply.JSON(w, http.StatusOK, changed)
		}
		return
	}
	ctx := context.WithoutCancel(r.Context())
	err := d.GiveBack(ctx, id, change.To)
	b.SyncTeam(ctx, d, true)
	if err != nil {
		failTeam(w, r, err, failHandOver)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SeeTaskText says that the person has read a text that somebody else has changed.
func (b *Board) SeeTaskText(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := b.Store.TextSeen(r.Context(), id); err != nil {
		fail(w, r, core.FailTaskNotSaved, err)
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
	boards, err := h.SharedBoards(r.Context())
	if err != nil {
		failTeam(w, r, err, core.FailTeamAway)
		return
	}
	list, err := h.Workspaces.ListWorkspaces()
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	folders := core.RepositoriesOf(foldersOf(list))
	for _, board := range boards {
		here := teamBoardHere{Board: board.Board, Organization: board.Organization, Missing: []string{}}
		if ws := showing(list, board.ID); ws != nil {
			here.Workspace = ws.ID
		} else {
			here.Missing = missingFrom(folders, board.Repositories)
		}
		out.Boards = append(out.Boards, here)
	}
	reply.JSON(w, http.StatusOK, out)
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
	list, err := h.Workspaces.ListWorkspaces()
	if err != nil {
		fail(w, r, failWorkspaceNotRead, err)
		return
	}
	id := r.PathValue("board")
	if ws := showing(list, id); ws != nil {
		reply.JSON(w, http.StatusOK, h.ShownWorkspace(*ws))
		return
	}
	boards, err := h.SharedBoards(r.Context())
	if err != nil {
		failTeam(w, r, err, core.FailTeamAway)
		return
	}
	i := slices.IndexFunc(boards, func(b core.BoardOfTeam) bool { return b.ID == id })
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
	known := core.RepositoriesOf(append(req.Folders, foldersOf(list)...))
	if missing := missingFrom(known, board.Repositories); len(missing) > 0 {
		failWith(w, r, failTeamFoldersMissing, nil, map[string]any{"repositories": missing})
		return
	}
	var folders []string
	for _, repository := range board.Repositories {
		folders = append(folders, known[repository])
	}
	ws, err := h.Workspaces.Create(board.Name, folders, core.PersonIn(r.Context()), func(ws *workspace.Workspace) error {
		ws.Organization, ws.TeamBoard = board.Organization, &workspace.TeamBoard{ID: id, Repositories: board.Repositories}
		return nil
	})
	if err != nil {
		failWorkspace(w, r, err, nil, failWorkspaceNotSaved)
		return
	}
	reply.JSON(w, http.StatusCreated, h.ShownWorkspace(ws))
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
