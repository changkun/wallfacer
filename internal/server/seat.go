// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// A seat is the place of a computer that is connected. The board has the lock for it.
type seat struct {
	board       *teamBoard
	computer    string
	org, person string
	work        map[string]*TeamWorkspace // by its ID; none is changed once it is here
	reads       []string                  // the repositories that the person can read

	news, keys notice // for the boards that the team shares, see teamboard.Notice
	rules      notice // for what the organization requires

	send func(frame any) error // nil until the computer can be reached
	told map[string]chan bool  // the remarks that it has not answered yet, by their ID
	left chan struct{}         // closed when the connection has ended
}

// nameOf is the ID of a workspace on the board: two computers can call theirs the same.
func (s *seat) nameOf(workspace string) string { return s.computer + "/" + workspace }

func (s *seat) Reach(send func(frame any) error) {
	s.board.change(func() { s.send = send })
	go s.passNotices(send)
}

// A notice is one that a computer gets once, however often it was called for before.
type notice chan struct{}

func (n notice) call() {
	select {
	case n <- struct{}{}:
	default: // it is on its way already
	}
}

// passNotices sends the notices until the computer leaves or cannot be reached any more. A
// computer that takes them slowly holds nobody else up.
func (s *seat) passNotices(send func(frame any) error) {
	for {
		about := teamboard.Notice{}
		select {
		case <-s.left:
			return
		case <-s.news:
			about.Type = teamboard.FrameNews
		case <-s.keys:
			about.Type = teamboard.FrameKeys
		case <-s.rules:
			about.Type = rules.FrameRules
		}
		if send(about) != nil {
			return
		}
	}
}

func (s *seat) Reads(repositories []string) { s.board.change(func() { s.reads = repositories }) }

func (s *seat) Show(w coordinator.SharedWork) {
	id := s.nameOf(w.Workspace)
	s.board.change(func() {
		if !w.Shown {
			delete(s.work, id)
		} else if s.work[id] != nil || len(s.work) < mostWorkspaces {
			s.work[id] = &TeamWorkspace{ID: id, Name: w.Name, Person: s.person, Tasks: w.Tasks, repositories: w.Repositories}
		}
	})
}

func (s *seat) Took(r coordinator.RemarkTaken) {
	s.board.mu.Lock()
	defer s.board.mu.Unlock()
	if answer := s.told[r.ID]; answer != nil {
		delete(s.told, r.ID) // a second answer finds nobody
		answer <- r.Taken
	}
}

func (s *seat) leave() {
	close(s.left)
	s.board.change(func() {
		if s.board.seats[s.computer] == s {
			delete(s.board.seats, s.computer)
			s.board.left[s.computer] = reading{s.org, s.person, s.reads, time.Now().Add(readsAfter)}
		}
	})
}

// Why a remark did not get to a task.
var (
	errNotShown   = errors.New("the task is not shown")
	errNotArrived = errors.New("the computer has not answered")
)

// answersWithin is how long a computer has to say that it has a remark.
const answersWithin = 10 * time.Second

// tell brings what a member of an organization says about a task to the computer that
// shows it, and returns once that has it.
func (b *teamBoard) tell(ctx context.Context, org, workspace string, r coordinator.TaskRemark) error {
	s := b.seatOf(org, workspace, r.Task, r.Person)
	if s == nil {
		return errNotShown
	}
	if r.Person == s.person {
		r.Person, r.Name = "", ""
	}
	r.Type, r.ID = coordinator.FrameRemark, uuid.NewString()
	r.Workspace = strings.TrimPrefix(workspace, s.nameOf(""))
	answer := make(chan bool, 1)
	b.mu.Lock()
	s.told[r.ID] = answer
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(s.told, r.ID)
	}()

	ctx, cancel := context.WithTimeout(ctx, answersWithin)
	defer cancel()
	// A computer that takes nothing holds the write up for as long as it is connected.
	sent := make(chan error, 1)
	go func() { sent <- s.send(r) }()
	for {
		select {
		case taken := <-answer:
			if !taken {
				return errNotShown
			}
			return nil
		case err := <-sent:
			if err != nil {
				return errors.Join(errNotArrived, err)
			}
			sent = nil
		case <-s.left:
			return errNotArrived
		case <-ctx.Done():
			return errNotArrived
		}
	}
}

// seatOf returns the computer in an organization that shows a task to a member and can be
// reached, or nil.
func (b *teamBoard) seatOf(org, workspace, task, viewer string) *seat {
	b.mu.Lock()
	defer b.mu.Unlock()
	reads := b.readableTo(org, viewer)
	for _, s := range b.seats {
		if w := s.work[workspace]; s.org == org && s.send != nil && w != nil && w.isSeenBy(viewer, reads) && slices.ContainsFunc(w.Tasks, func(t coordinator.SharedTask) bool { return t.ID == task }) {
			return s
		}
	}
	return nil
}

// remark brings what somebody says about a task to the person whose task it is. It is on
// the board once their computer shows it there.
func (s *Server) remark(w http.ResponseWriter, r *http.Request, who directory.Person) {
	place, err := s.dir.Enter(r.Context(), who.ID, r.PathValue("org"))
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	req, ok := failure.Decode[struct {
		Workspace string `json:"workspace"`
		Task      string `json:"task"`
		Text      string `json:"text"`
	}](w, r)
	if !ok {
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" || utf8.RuneCountInString(text) > coordinator.LongestRemark {
		failRemark.Answer(w, r, nil)
		return
	}
	switch err := s.board.tell(r.Context(), place.ID, req.Workspace, coordinator.TaskRemark{Task: req.Task, Person: who.ID, Name: who.Name, Text: text}); {
	case errors.Is(err, errNotShown):
		failNotShown.Answer(w, r, nil)
	case err != nil:
		failNotArrived.AnswerStranger(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
