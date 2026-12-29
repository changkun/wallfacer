// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// about is what a member writes about a task.
type about struct {
	Workspace string `json:"workspace"`
	Task      string `json:"task"`
	Text      string `json:"text"`
}

// writes sends a message while the test plays the computer that gets it.
func (b *browser) writes(org string, m about) <-chan answer {
	sent := make(chan answer, 1)
	go func() { sent <- b.ask("POST", "/api/o/"+org+"/board/remarks", m) }()
	return sent
}

func (s *sharing) gets() coordinator.TaskRemark {
	s.t.Helper()
	r, err := readFrom[coordinator.TaskRemark](s)
	if err != nil || r.Type != coordinator.FrameRemark || r.ID == "" {
		s.t.Fatalf("the computer gets %+v (%v)", r, err)
	}
	return r
}

func (s *sharing) took(r coordinator.TaskRemark, taken bool) {
	s.t.Helper()
	s.send(coordinator.RemarkTaken{Type: coordinator.FrameRemarkTaken, ID: r.ID, Taken: taken})
}

// What a member says about a task goes to the computer that shows it, by their name as
// the server knows it, and comes to the others with what that computer shows next.
func TestBoard_BringsWhatIsSaidToTheTask(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	w.join(t, ada, org).connect()
	open := w.join(t, bob, org).connect()
	view := ada.watch(org)
	view.people("ada* bob*")
	open.show("App", coordinator.SharedTask{ID: "a", Title: "Add a parser", Status: "waiting"})
	at := expect[TeamWorkspace](view, "workspace").ID

	sent := ada.writes(org, about{at, "a", "  Does it read **tabs**?\n"})
	r := open.gets()
	if r.Workspace != "one" || r.Task != "a" || r.Person != ada.me().ID || r.Name != "ada" || r.Text != "Does it read **tabs**?" {
		t.Errorf("the computer gets %+v", r)
	}
	open.took(r, true)
	(<-sent).ok()
	open.show("App", coordinator.SharedTask{ID: "a", Title: "Add a parser", Status: "waiting", Remarks: []coordinator.SharedRemark{{Person: r.Person, Name: r.Name, Text: r.Text}}})
	if got := expect[TeamWorkspace](view, "workspace").Tasks[0].Remarks; len(got) != 1 || got[0].Name != "ada" || got[0].Text != r.Text {
		t.Errorf("the others see %+v", got)
	}

	// The person whose task it is can answer from any browser.
	sent = bob.writes(org, about{at, "a", "Yes."})
	if r = open.gets(); r.Person != "" || r.Name != "" || r.Text != "Yes." {
		t.Errorf("the computer gets %+v", r)
	}
	// It has thrown the task away in the meantime.
	open.took(r, false)
	(<-sent).refused(http.StatusNotFound, "task_not_shown")
}

func TestBoard_RefusesWhatCannotBeSaid(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	w.join(t, ada, org).connect()
	open := w.join(t, bob, org).connect()
	view := ada.watch(org)
	view.people("ada* bob*")
	open.show("App", coordinator.SharedTask{ID: "a", Title: "Add a parser", Status: "waiting"})
	at := expect[TeamWorkspace](view, "workspace").ID
	for _, c := range []struct {
		who    *browser
		org    string
		m      about
		status int
		code   string
	}{
		{ada, org, about{at, "a", " \n"}, http.StatusBadRequest, "message_invalid"},
		{ada, org, about{at, "a", strings.Repeat("ä", 2001)}, http.StatusBadRequest, "message_invalid"},
		{ada, org, about{at, "b", "Hello"}, http.StatusNotFound, "task_not_shown"},
		{ada, org, about{"one", "a", "Hello"}, http.StatusNotFound, "task_not_shown"},
		// Of another organization, once as a stranger and once in the own one.
		{carol, org, about{at, "a", "Hello"}, http.StatusNotFound, "not_found"},
		{carol, carol.me().Open, about{at, "a", "Hello"}, http.StatusNotFound, "task_not_shown"},
	} {
		c.who.ask("POST", "/api/o/"+c.org+"/board/remarks", c.m).refused(c.status, c.code)
	}

	// The first that arrives is one that can be said.
	sent := ada.writes(org, about{at, "a", strings.Repeat("ä", 2000)})
	open.took(open.gets(), true)
	(<-sent).ok()

	// A connection that ends takes the hope for an answer with it.
	sent = ada.writes(org, about{at, "a", "Are you there?"})
	open.gets()
	_ = open.conn.CloseNow()
	(<-sent).refused(http.StatusGatewayTimeout, "message_not_arrived")
}

// sending is the way to a computer, with what becomes of a frame.
type sending func() error

func (s sending) Send(any) error              { return s() }
func (s sending) Deliver(...any) func() error { return s }

// A computer can be connected and say nothing. When it goes away, there is nothing more to
// wait for.
func TestTeamBoard_WaitsForAnAnswerOnlySoLong(t *testing.T) {
	for name, c := range map[string]struct {
		send func(*seat) error
		wait time.Duration
	}{
		"says nothing": {func(*seat) error { return nil }, 10 * time.Second},
		"goes away":    {func(s *seat) error { time.Sleep(time.Second); s.leave(); return nil }, time.Second},
		"is gone":      {func(*seat) error { return errors.New("closed") }, 0},
	} {
		synctest.Test(t, func(t *testing.T) {
			b := newTeamBoard()
			s := b.join(directory.Edge{ID: "laptop", Person: directory.Person{ID: "bob"}, Org: directory.Organization{ID: "acme"}})
			s.Reach(sending(func() error { return c.send(s) }))
			s.Show(coordinator.SharedWork{Workspace: "one", Shown: true, Repositories: []string{repo}, Tasks: []coordinator.SharedTask{{ID: "a"}}})
			b.join(directory.Edge{ID: "desk", Person: directory.Person{ID: "ada"}, Org: directory.Organization{ID: "acme"}}).Reads([]string{repo})
			begun := time.Now()
			err := b.tell(t.Context(), "acme", "laptop/one", coordinator.TaskRemark{Task: "a", Person: "ada", Text: "Hello"})
			if took := time.Since(begun); !errors.Is(err, errNotArrived) || took != c.wait {
				t.Errorf("%s: %v after %s", name, err, took)
			}
			select {
			case <-s.left:
			default:
				s.leave()
			}
		})
	}
}

// slowly is the way to a computer that takes a frame when the test does.
type slowly chan any

func (s slowly) Send(any) error { return nil }
func (s slowly) Deliver(frames ...any) func() error {
	return func() error { s <- frames[0]; return nil }
}

// While a computer takes a notice, all that changes is one more.
func TestTeamBoard_OneNoticeForWhatHasChangedMeanwhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, to := newTeamBoard(), make(slowly)
		s := b.join(directory.Edge{ID: "laptop", Person: directory.Person{ID: "bob"}, Org: directory.Organization{ID: "acme"}})
		defer s.leave()
		s.Reach(to)
		for range 10 {
			b.each(func(s *seat) { s.news.call() })
			synctest.Wait()
		}
		<-to
		<-to
		synctest.Wait()
		select {
		case more := <-to:
			t.Errorf("after ten changes there is a third notice, %+v", more)
		default:
		}
	})
}
