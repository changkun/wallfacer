// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	// FailTeamAway is a server of a team that does not answer.
	FailTeamAway = failure.New(failure.Unavailable, "team_server_unavailable",
		"The team server is not responding. Try again in a moment.")
	failTeamOld = failure.New(failure.Conflict, "team_server_outdated",
		"The team server is too old for shared boards. Update it and try again.")
	failTeamBoardKey = failure.New(failure.Conflict, "team_board_key_refused",
		"Wallfacer could not push to one of the repositories, which a team board needs to check access. Check your push access and try again.")
	failHandOverHalf = failure.New(failure.Conflict, "task_work_half_done",
		"The working copy has an unfinished rebase or merge. Ask the agent to finish it, then assign the task.")
	failHandOverNested = failure.New(failure.Conflict, "task_work_nested",
		"The working copy contains another Git repository, whose files would be lost. Ask the agent to remove its .git folder, then assign the task.")
	failHandOverLanded = failure.New(failure.Conflict, "task_work_landed",
		"This work is merged or about to be, so the task cannot be handed over.")
)

// A workspace can show a board that a team shares. Its tasks are those that the person works
// on, and the desk of the Board keeps them in step with the server, which has all others.

// hearOfTeam tells the boards that there may be news at the server of a team, until ctx ends.
func (a *App) hearOfTeam(ctx context.Context, team *Team) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-team.News:
			a.boards.news.Ring()
		}
	}
}

// readTeamBoard has the board follow which board of a team the workspace shows now.
func (b *Board) readTeamBoard() {
	ws := b.Record()
	if ws.TeamBoard == nil {
		b.desk.Store(nil)
		return
	}
	b.desk.Store(desk.New(ws.TeamBoard.ID, b.BoardsOfTeam(ws.Organization), b.Store, teamSide{b}))
}

// Desk returns the desk of the board of a team that the workspace shows, and nil without one.
func (b *Board) Desk() *desk.Desk { return b.desk.Load() }

// ShowTeamBoard has the workspace show a board of its team, or with nil the tasks of the person
// alone. All tasks that are not over are on the board from then on.
func (b *Board) ShowTeamBoard(ctx context.Context, board *workspace.TeamBoard) (workspace.Workspace, error) {
	ws, err := b.Workspaces.Update(b.id, func(ws *workspace.Workspace) error {
		ws.Shown, ws.TeamBoard = ws.Shown && board == nil, board
		return nil
	})
	if err != nil {
		return ws, err
	}
	b.readTeamBoard()
	if d := b.Desk(); d != nil {
		b.SyncTeam(ctx, d, true)
	}
	b.WorkspaceChanged()
	return ws, nil
}

// followTeam keeps the tasks in step with the board of a team until the board closes, while
// the workspace shows one.
func (b *Board) followTeam() {
	changes, stopChanges := b.Store.Watch()
	news, stopNews := b.boards.news.Watch()
	others, stopOthers := b.WatchBoards() // rings for the projects
	b.watchers.Go(func() {
		defer stopChanges()
		defer stopNews()
		defer stopOthers()
		tick := time.NewTicker(constants.TeamBoardInterval)
		defer tick.Stop()
		for ask := true; ; {
			if d := b.Desk(); d != nil {
				b.SyncTeam(b.open, d, ask)
			}
			// An agent at work changes its task many times a second.
			if wait.Sleep(b.open, time.Second) != nil {
				return
			}
			select {
			case <-b.open.Done():
				return
			case <-changes:
				ask = false
			case <-others:
				ask = false
			case <-news:
				ask = true
			case <-tick.C:
				ask = true
			}
		}
	})
}

// SyncTeam brings the workspace and the board of the team together. What goes wrong is part
// of what the page is told, and is tried again later.
func (b *Board) SyncTeam(ctx context.Context, d *desk.Desk, ask bool) {
	if t := b.team(); t != nil && t.ID != "" {
		d.Prove(t.Proven())
	}
	if err := d.Sync(ctx, ask); err != nil {
		logger.Core.DebugContext(ctx, "a workspace and the board of the team are not in step", "workspace", b.id, "error", err)
	}
}

// teamSide is the workspace as its desk sees it.
type teamSide struct{ *Board }

var _ desk.Workspace = teamSide{}

func (s teamSide) Repositories() map[string]string { return s.RepositoriesOf(s.Folders()) }

func (s teamSide) SharesSpecs(folder string) bool { return !s.keepsSpecs(folder) }

func (s teamSide) Stands(ctx context.Context, t *store.Task) teamboard.Standing {
	return s.standing(ctx, t, time.Now())
}

// Changed wakes what shows the board, what starts tasks, because one can have waited for
// that of somebody else, and what tells the person of news.
func (s teamSide) Changed() {
	s.BoardsChanged()
	if s.crier != nil {
		s.startPasses(s.lookForNeeds)
	}
}

// standing says how a task stands, for others.
func (b *Board) standing(ctx context.Context, t *store.Task, now time.Time) teamboard.Standing {
	stands, status := b.whyItNeedsPerson(ctx, t), t.Status
	if t.WaitsForParts() {
		status = store.TaskStatusInProgress // others know of no parts
	}
	return teamboard.Standing{
		Status: teamboard.Status(status), Since: standsSince(t), Pulls: pullsOf(t),
		NeedsPerson: stands.why != "" && now.Sub(t.UpdatedAt) >= stands.after,
	}
}

// Begin makes a task of one that the person has taken on the board. Whether an agent starts
// is up to the switches of the workspace.
func (s teamSide) Begin(ctx context.Context, opts store.TaskCreateOptions, done []teamboard.Work) error {
	ws := s.Record()
	opts.CreatedBy = ws.CreatedBy
	handed := s.byFolder(done)
	var lost []string
	if len(handed) > 0 {
		var err error
		if opts.Work, lost, err = s.Runner.TakeUp(ctx, opts.ID, s.Folders(), handed); err != nil {
			return fmt.Errorf("go on with the work of somebody else: %w", err)
		}
	}
	if _, err := s.createWithWork(ctx, work.Wait, opts); err != nil {
		return err
	}
	if len(done) > 0 {
		s.tellOfHandOver(ctx, opts.ID, len(handed)-len(lost), len(done))
	}
	for folder, w := range handed {
		if !slices.Contains(lost, folder) {
			s.Runner.DropBranch(ctx, folder, w)
		}
	}
	return nil
}

// byFolder returns the work that is for the folders of the workspace.
func (b *Board) byFolder(work []teamboard.Work) map[string]teamboard.Work {
	handed := map[string]teamboard.Work{}
	for repository, folder := range b.RepositoriesOf(b.Folders()) {
		i := slices.IndexFunc(work, func(w teamboard.Work) bool { return w.Repository == repository && w.IsSound() })
		if i >= 0 {
			handed[folder] = work[i]
		}
	}
	return handed
}

// RepositoryOf returns the repository that a folder is checked out from, as coordinator.RepoKey names
// it. It is empty for a folder without an address at a host. A person can have written the folder, with
// "~" for the one of their home.
func (a *App) RepositoryOf(folder string) string {
	return coordinator.RepoKey(a.place.Repository(workspace.FromHome(folder)))
}

// RepositoriesOf returns the folders by the repository that they are checked out from. One
// without an address at a host is missing.
func (a *App) RepositoriesOf(folders []string) map[string]string {
	of := map[string]string{}
	for _, folder := range slices.Backward(folders) {
		if repository := a.RepositoryOf(folder); repository != "" {
			of[repository] = folder
		}
	}
	return of
}

// tellOfHandOver tells the agent that somebody has begun with the task, and the person when
// some of that is gone.
func (b *Board) tellOfHandOver(ctx context.Context, id uuid.UUID, got, of int) {
	if got < of {
		b.InsertEventOrLog(ctx, b.Store, id, store.EventTypeSystem, map[string]string{
			"result": "Someone else worked on this task before, but part of their work is no longer on the remote. The task starts without it.",
		})
	}
	if got == 0 {
		return
	}
	if _, err := b.Store.Post(ctx, id, store.Message{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutHandOver,
		Text: "Somebody else has begun with this task. Your branch has their commits, which may not be finished. Read them first, then go on from there.",
	}); err != nil {
		logger.Core.WarnContext(ctx, "an agent is not told that somebody has begun with its task", "task", id, "error", err)
	}
}

// errAlreadyLanded says that a task cannot be handed over, because others have its work.
var errAlreadyLanded = errors.New("the work has landed or is about to")

// agentStops is how long an agent may take to end when its task goes to somebody else.
const agentStops = 30 * time.Second

// HandOver ends what works on the task and pushes what there is. A task with open parts stays,
// because only this computer knows of them.
func (s teamSide) HandOver(ctx context.Context, t *store.Task) ([]teamboard.Work, error) {
	if t.Parts.Open() > 0 {
		return nil, work.ErrPartsOpen
	}
	if t.Status == store.TaskStatusCommitting {
		if err := s.Runner.TakeOut(ctx, t.ID); err != nil {
			return nil, errors.Join(errAlreadyLanded, err)
		}
	}
	if t.Status == store.TaskStatusInProgress {
		if err := s.stopAgent(ctx, t.ID); err != nil {
			return nil, err
		}
	}
	now, err := s.Store.GetTask(ctx, t.ID) // the last turn can have changed it
	if err != nil {
		return nil, err
	}
	handed, err := s.Runner.HandOver(ctx, now)
	if err != nil {
		return nil, err
	}
	work := []teamboard.Work{}
	for repository, folder := range s.RepositoriesOf(s.Folders()) {
		if w, ok := handed[folder]; ok {
			w.Repository = repository
			work = append(work, w)
		}
	}
	slices.SortFunc(work, func(a, b teamboard.Work) int { return cmp.Compare(a.Repository, b.Repository) })
	return work, nil
}

// stopAgent ends the turn of a task and returns when no agent works on it.
func (b *Board) stopAgent(ctx context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeoutCause(ctx, agentStops, errors.New("the agent does not stop"))
	defer cancel()
	changes, stop := b.Store.Watch()
	defer stop()
	b.Runner.StopAgents(id)
	for {
		t, err := b.Store.GetTask(ctx, id)
		if err != nil || t.Status != store.TaskStatusInProgress {
			return err
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-changes:
		}
	}
}

// LetGo deletes a task that is somebody else's, unless there is work of the person that
// only this computer has. That one stays, and nothing goes on with it by itself.
func (s teamSide) LetGo(ctx context.Context, t *store.Task, handedOver bool) error {
	t, err := s.Store.GetTask(ctx, t.ID) // handing it over can have ended what it was at
	if err != nil {
		return err
	}
	if t.Parts.Going > 0 {
		if err := s.Work.Stop(ctx, t.ID); err != nil && !errors.Is(err, store.ErrNotWorking) {
			return err
		}
	}
	switch t.Status {
	case store.TaskStatusDone, store.TaskStatusCancelled:
		return nil
	case store.TaskStatusCommitting:
		if err := s.Runner.TakeOut(ctx, t.ID); err != nil {
			logger.Core.WarnContext(ctx, "the work of a task that is somebody else's lands all the same", "task", t.ID, "error", err)
			return nil
		}
	case store.TaskStatusInProgress:
		s.Runner.StopAgents(t.ID)
	}
	if !handedOver && len(t.WorktreePaths) > 0 {
		return nil
	}
	return s.Work.Discard(ctx, t.ID, "")
}

// onTeamBoard returns what is on the board of the team. ok is false while that is not known.
func (b *Board) onTeamBoard() (d *desk.Desk, view teamboard.View, ok bool) {
	if d = b.Desk(); d == nil {
		return nil, view, false
	}
	news, _ := d.News(0)
	return d, news.View, news.View.You != "" && news.State != desk.Gone && news.State != desk.Left
}

// newsOfTeam returns what others have said or done on the board of the team with tasks that the
// person has asked for. They wait for nobody, so the person is told and has them not in the Inbox.
func (b *Board) newsOfTeam() map[string]*need {
	d, view, ok := b.onTeamBoard()
	if !ok {
		return nil
	}
	needs, you := map[string]*need{}, view.You
	for _, k := range view.Tasks {
		n := &need{Kind: InboxTeam, Title: k.Title, Path: "/board?team=" + k.ID, by: saidByTeam}
		if k.Reporter != you || k.Owner == you {
			continue
		}
		if k.Status == teamboard.Done {
			done := *n
			done.why, done.At = cmp.Or(d.Person(k.Owner), "Someone")+" completed it", k.Since
			needs["done:"+k.ID] = &done
		}
		if k.Messages > 0 && k.LastBy != you {
			n.why, n.At = cmp.Or(d.Person(k.LastBy), "Someone")+" commented on it", k.LastAt
			needs["said:"+k.ID+k.LastAt.Format(time.RFC3339Nano)] = n
		}
	}
	return needs
}

// asksOfTeam returns the tasks of the team that somebody would like the person to take.
func (b *Board) asksOfTeam() map[string]*need {
	needs := map[string]*need{}
	d := b.Desk()
	if d == nil {
		return needs
	}
	news, _ := d.News(0)
	for _, k := range news.View.Tasks {
		if k.Asked != "" && k.Asked == news.View.You {
			needs["asked:"+k.ID] = &need{
				Kind: InboxTeam, Title: k.Title, why: cmp.Or(d.Person(k.AskedBy), "Someone") + " asked you to take it", At: k.Since, Path: "/board?team=" + k.ID, by: saidByTeam,
			}
		}
	}
	return needs
}

// isHeldByTeam reports whether a task does not start by itself because of the board of the
// team: it waits for that of somebody else, or the person has not seen what it says now. One
// that they have queued does not wait for others, as when they start it.
func (b *Board) isHeldByTeam(t *store.Task) bool {
	if t.Shared == nil {
		return false
	}
	d := b.Desk()
	return t.HasLeft() || t.Shared.ChangedBy != "" || t.QueuedAt == nil && d != nil && d.WaitsForOthers(t)
}

// whoChanged returns who has changed the text of a task that would start by itself, or
// nothing when the person has seen it or decides anyway.
func (b *Board) whoChanged(t *store.Task) string {
	if t.Status != store.TaskStatusBacklog || t.Shared == nil || t.Shared.ChangedBy == "" || !b.startsByItself(t) {
		return ""
	}
	if d := b.Desk(); d != nil {
		return cmp.Or(d.Person(t.Shared.ChangedBy), "Someone")
	}
	return "Someone"
}

// TeamRefusal is why something was not done for which the server of the team was asked. What that
// has refused is told in its own words, and other is the failure when none of this is the reason.
func TeamRefusal(err error, other failure.Failure) *Refusal {
	theirs, refused := errors.AsType[*joining.Refusal](err)
	if refused && !theirs.OfServer() {
		return &Refusal{Failure: other, Cause: err, Theirs: theirs}
	}
	if key, ok := errors.AsType[*teamboards.KeyError](err); ok {
		return &Refusal{Failure: failTeamBoardKey, Cause: err, Details: map[string]any{"repository": key.Repository}}
	}
	_, away := errors.AsType[*joining.Away](err)
	_, half := errors.AsType[*place.Unfinished](err)
	_, nested := errors.AsType[*place.Nested](err)
	switch {
	case errors.Is(err, teamboards.ErrNoServer), errors.Is(err, joining.ErrGone):
		return &Refusal{Failure: FailNoTeam, Cause: err}
	case errors.Is(err, teamboards.ErrOld):
		return &Refusal{Failure: failTeamOld, Cause: err}
	case away, refused:
		return &Refusal{Failure: FailTeamAway, Cause: err}
	case half:
		return &Refusal{Failure: failHandOverHalf, Cause: err}
	case nested:
		return &Refusal{Failure: failHandOverNested, Cause: err}
	case errors.Is(err, work.ErrPartsOpen):
		return &Refusal{Failure: failTaskPartsOpen}
	case errors.Is(err, errAlreadyLanded):
		return &Refusal{Failure: failHandOverLanded, Cause: err}
	default:
		return &Refusal{Failure: other, Cause: err}
	}
}
