// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strconv"
	"time"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/teamboard"
)

var (
	failBoardOwner = failure.New(http.StatusForbidden, "board_owner_required",
		"Only the owner of the board can do this.")
	failProjectLead = failure.New(http.StatusForbidden, "project_lead_required",
		"Only the lead of the project and the owner of the board can do this.")
	failBoardFull = failure.New(http.StatusConflict, "board_full",
		"The board is full. Nothing was added.")
	failBoardNoRoom = failure.New(http.StatusConflict, "board_files_full",
		"The board has no space left for files. Remove some from other tasks first.")
	failTaskText = failure.New(http.StatusBadRequest, "task_text_invalid",
		"Enter a description of at most 50,000 characters. A title can have 200, a tag 50.")
	failTaskTaken = failure.New(http.StatusConflict, "task_taken",
		"Someone else already took this task.")
	failTaskNotYours = failure.New(http.StatusForbidden, "task_not_yours",
		"This task is assigned to someone else.")
	failTaskAtWork = failure.New(http.StatusConflict, "task_at_work",
		"The work on this task has already started or finished.")
	failTaskElsewhere = failure.New(http.StatusConflict, "task_elsewhere",
		"This task is running on another one of your computers. Do this there.")
	failTaskMoved = failure.New(http.StatusConflict, "task_changed_since",
		"Someone changed this task while you were editing.")
	failNoPlace = failure.New(http.StatusConflict, "task_to_follow_gone",
		"The task before it is no longer in the backlog. Choose another place.")
	failCannotSee = failure.New(http.StatusConflict, "person_cannot_see_board",
		"This person has no access to the board. They need access to all of its repositories.")
	failCircle = failure.New(http.StatusConflict, "tasks_wait_for_each_other",
		"These tasks would block each other.")
	failProject = failure.New(http.StatusBadRequest, "project_invalid",
		"The project needs a name, or its name or goal is too long.")
	failNote = failure.New(http.StatusBadRequest, "note_invalid",
		"The note is too long to share.")
	failOvertaken = failure.New(http.StatusConflict, "changed_since",
		"Someone else changed this while you were editing.")
	failNotShared = failure.New(http.StatusForbidden, "note_not_shared_by_you",
		"Only the person who shared this note, the lead of its project and the owner of the board can stop sharing it.")
)

// boardReasons are the answers to what the boards refuse.
var boardReasons = []reason{
	{boards.ErrInvalid, failure.InvalidBody},
	{boards.ErrText, failTaskText},
	{boards.ErrMessage, failRemark},
	{boards.ErrNotOwner, failBoardOwner},
	{boards.ErrNotLead, failProjectLead},
	{boards.ErrTooMany, failBoardFull},
	{boards.ErrNoRoom, failBoardNoRoom},
	{boards.ErrTaken, failTaskTaken},
	{boards.ErrNotYours, failTaskNotYours},
	{boards.ErrAtWork, failTaskAtWork},
	{boards.ErrElsewhere, failTaskElsewhere},
	{boards.ErrMoved, failTaskMoved},
	{boards.ErrNoPlace, failNoPlace},
	{boards.ErrCannotSee, failCannotSee},
	{boards.ErrCircle, failCircle},
	{boards.ErrProject, failProject},
	{boards.ErrNote, failNote},
	{boards.ErrOvertaken, failOvertaken},
	{boards.ErrNotShared, failNotShared},
}

// largestText is more than the longest text and criteria of a task need, in any script.
const largestText = 512 << 10

// largestNote is more than the longest note needs, in any script.
const largestNote = 2 << 20

// ofBoards answers a member of an organization, who asks in a browser or on a computer.
type ofBoards func(http.ResponseWriter, *http.Request, boards.Caller)

// boardEndpoint is the endpoint of a route that people in a browser and computers have, at
// two addresses, because each says in its own way who asks.
type boardEndpoint struct {
	serve     ofBoards
	bodyLimit int64
}

// boardEndpoints returns the endpoints of the routes about the boards that a team shares.
func (s *Server) boardEndpoints() map[string]endpoint {
	table := map[string]endpoint{
		"StreamBoard": {serve: s.member(s.streamSharedBoard)},

		"ShareBoard":         {serve: s.computer(s.shareBoard)},
		"ShowBoardKeys":      {serve: s.computer(s.showKeys)},
		"RenewBoardKeys":     {serve: s.computer(s.renewKeys)},
		"ReportBoardTask":    {serve: s.computer(s.reportTask)},
		"PutBoardProject":    {serve: s.computer(s.putProject)},
		"HandOnBoardProject": {serve: s.computer(s.handOnProject)},
		"ListBoardNotes":     {serve: s.computer(s.listNotes)},
		"GetBoardNote":       {serve: s.computer(s.showNote)},
		"PutBoardNote":       {serve: s.computer(s.putNote), bodyLimit: largestNote},
		"TakeBoardNoteBack":  {serve: s.computer(s.takeNoteBack)},
	}
	for name, p := range map[string]boardEndpoint{
		"ListBoards":           {serve: s.listBoards},
		"GetBoard":             {serve: s.showBoard},
		"ChangeBoard":          {serve: s.changeBoard},
		"TakeBoardDown":        {serve: s.takeBoardDown},
		"WriteBoardTask":       {serve: s.writeTask},
		"GetBoardTask":         {serve: s.showTask},
		"EditBoardTask":        {serve: s.editTask},
		"WithdrawBoardTask":    {serve: s.withdrawTask},
		"ChangeBoardTaskOwner": {serve: s.changeTaskOwner},
		"MoveBoardTask":        {serve: s.moveTask},
		"SayOnBoardTask":       {serve: s.sayOnTask},
		"KeepBoardFile":        {serve: s.keepFile, bodyLimit: attachment.MostBytes},
		"ServeBoardFile":       {serve: s.showFile},
	} {
		table[name] = endpoint{serve: s.member(p.serve), bodyLimit: p.bodyLimit}
		table[apicontract.FromComputer(name)] = endpoint{serve: s.computer(p.serve), bodyLimit: p.bodyLimit}
	}
	for name, p := range table {
		p.bodyLimit = cmp.Or(p.bodyLimit, largestText)
		table[name] = p
	}
	return table
}

func (s *Server) member(handle ofBoards) http.HandlerFunc {
	return s.person(func(w http.ResponseWriter, r *http.Request, who directory.Person) {
		place, err := s.dir.Enter(r.Context(), who.ID, r.PathValue("org"))
		if err != nil {
			refuse(w, r, err, failNotFound)
			return
		}
		handle(w, r, boards.Caller{Org: place.ID, Person: who.ID})
	})
}

func (s *Server) computer(handle ofBoards) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e, err := s.edge(r)
		if err != nil {
			refuse(w, r, err, failTokenInvalid)
			return
		}
		handle(w, r, boards.Caller{Org: e.Org.ID, Person: e.Person.ID, Computer: e.ID})
	}
}

// give sends v, or says why there is none.
func give(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	reply.JSON(w, status, v)
}

func (s *Server) listBoards(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	list, err := s.boards.List(r.Context(), c)
	give(w, r, http.StatusOK, teamboard.Boards{Boards: list}, err)
}

func (s *Server) showBoard(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		after = 0 // which asks for all of it
	}
	v, err := s.boards.Look(r.Context(), c, r.PathValue("board"), after)
	give(w, r, http.StatusOK, v, err)
}

func (s *Server) changeBoard(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	req, ok := failure.Decode[teamboard.BoardChange](w, r)
	if !ok {
		return
	}
	var err error
	if req.Name != "" {
		err = s.boards.Rename(r.Context(), c, r.PathValue("board"), req.Name)
	}
	if err == nil && req.Owner != "" {
		err = s.boards.HandOn(r.Context(), c, r.PathValue("board"), req.Owner)
	}
	done(w, r, err)
}

func (s *Server) takeBoardDown(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	done(w, r, s.boards.TakeDown(r.Context(), c, r.PathValue("board")))
}

func (s *Server) writeTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.NewTask](w, r); ok {
		k, err := s.boards.Write(r.Context(), c, r.PathValue("board"), *req)
		give(w, r, http.StatusCreated, k, err)
	}
}

func (s *Server) showTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	d, err := s.boards.Task(r.Context(), c, r.PathValue("board"), r.PathValue("task"))
	give(w, r, http.StatusOK, d, err)
}

func (s *Server) editTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.TextChange](w, r); ok {
		k, err := s.boards.Edit(r.Context(), c, r.PathValue("board"), r.PathValue("task"), *req)
		give(w, r, http.StatusOK, k, err)
	}
}

func (s *Server) withdrawTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	done(w, r, s.boards.Withdraw(r.Context(), c, r.PathValue("board"), r.PathValue("task")))
}

func (s *Server) changeTaskOwner(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.OwnerChange](w, r); ok {
		k, err := s.boards.Own(r.Context(), c, r.PathValue("board"), r.PathValue("task"), *req)
		give(w, r, http.StatusOK, k, err)
	}
}

func (s *Server) moveTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.Place](w, r); ok {
		done(w, r, s.boards.Move(r.Context(), c, r.PathValue("board"), r.PathValue("task"), req.After))
	}
}

func (s *Server) sayOnTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.Message](w, r); ok {
		done(w, r, s.boards.Say(r.Context(), c, r.PathValue("board"), r.PathValue("task"), req.Text))
	}
}

func (s *Server) reportTask(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.Standing](w, r); ok {
		done(w, r, s.boards.Report(r.Context(), c, r.PathValue("board"), r.PathValue("task"), *req))
	}
}

// shareBoard makes a board. The other computers of the organization ask the hosts for its
// keys then, instead of within the next hour.
func (s *Server) shareBoard(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	req, ok := failure.Decode[teamboard.NewBoard](w, r)
	if !ok {
		return
	}
	err := s.boards.Share(r.Context(), c, *req)
	if err == nil {
		s.board.each(func(seat *seat) {
			if seat.org == c.Org && seat.computer != c.Computer {
				seat.keys.call()
			}
		})
	}
	done(w, r, err)
}

func (s *Server) showKeys(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.Found](w, r); ok {
		list, err := s.boards.Show(r.Context(), c, *req)
		give(w, r, http.StatusOK, teamboard.Boards{Boards: list}, err)
	}
}

func (s *Server) renewKeys(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.NewKeys](w, r); ok {
		done(w, r, s.boards.Renew(r.Context(), c, r.PathValue("board"), req.Keys))
	}
}

// passBoardNews tells the computers of those who see a board that it has changed, until
// the server stops.
func (s *Server) passBoardNews() {
	changes, end := s.boards.Subscribe()
	defer end()
	for {
		select {
		case <-s.open.Done():
			return
		case change := <-changes:
			s.board.each(func(seat *seat) {
				if seat.org == change.Value.Org && change.Value.People[seat.person] {
					seat.news.call()
				}
			})
		}
	}
}

// streamSharedBoard sends a board to the person who asks, as server-sent events:
//
//	board      all of it, and from then on what has changed, see [teamboard.View]
//	gone       the person does not see it any more, or it was taken down
//	heartbeat  nothing has happened
//
// It ends with gone, and when the person is signed out or leaves the organization.
func (s *Server) streamSharedBoard(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	ctx, id := r.Context(), r.PathValue("board")
	// Before the first look, so that no change falls in between.
	changes, end := s.boards.Subscribe()
	defer end()
	now, err := s.boards.Look(ctx, c, id, 0)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	out, err := sse.New(w)
	if err != nil {
		failure.Internal.AnswerStranger(w, r, err)
		return
	}
	if out.JSON("board", now) != nil {
		return
	}
	again := time.NewTicker(askAgain)
	defer again.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.open.Done():
			return
		case change := <-changes:
			if change.Value.Board != id {
				continue
			}
		case <-again.C: // Who sees it changes without a word, too.
			if out.Heartbeat() != nil || !s.stillMember(r) {
				return
			}
		}
		before := now
		now, err = s.boards.Look(ctx, c, id, before.Revision)
		if errors.Is(err, boards.ErrNotFound) {
			_ = out.JSON("gone", struct{}{}) // it is the last word, whether somebody hears it or not
			return
		}
		if err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "the stream of a board ends, because the board cannot be read", "error", err)
			}
			return
		}
		if now.Revision == before.Revision && reflect.DeepEqual(now.People, before.People) {
			continue
		}
		if out.JSON("board", now) != nil {
			return
		}
	}
}

// stillMember reports whether the person who sent r is signed in and in the organization.
// A database that is away for a moment ends no stream.
func (s *Server) stillMember(r *http.Request) bool {
	who, err := s.signedIn(r)
	if err == nil {
		_, err = s.dir.Enter(r.Context(), who.ID, r.PathValue("org"))
	}
	return !errors.Is(err, directory.ErrNotFound)
}
