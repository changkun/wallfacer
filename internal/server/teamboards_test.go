// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// share has the computer make a board of repo, and returns its ID.
func (e *edge) share(name string) string {
	e.t.Helper()
	id := uuid.NewString()
	e.ask("POST", "/api/edge/boards", teamboard.NewBoard{ID: id, Name: name, Keys: map[string]string{repo: "the key of " + id}}).ok()
	return id
}

// opens has the computer show the keys of boards, and returns how many it sees then.
func (e *edge) opens(boards ...string) int {
	e.t.Helper()
	keys := map[string]string{}
	for _, id := range boards {
		keys[id] = "the key of " + id
	}
	return len(read[teamboard.Boards](e.ask("PUT", "/api/edge/boards/keys", teamboard.Found{Keys: map[string]map[string]string{repo: keys}})).Boards)
}

func said(text string) teamboard.Text { return teamboard.Text{Text: text} }

// A task goes from the browser of one to the computer of another and is done there, and
// everybody who sees the board follows it.
func TestSharedBoard_FromWritingToDone(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	hers, his := w.join(t, ada, org), w.join(t, bob, org)
	board := hers.share("App")
	at := "/api/o/" + org + "/boards/" + board
	bob.ask("GET", at, nil).refused(http.StatusNotFound, "not_found")
	if his.opens(board) != 1 {
		t.Fatal("the key opens nothing")
	}

	view := bob.follow(at + "/live")
	if v := expect[teamboard.View](view, "board"); !v.Whole || v.Board.Name != "App" || v.You != bob.me().ID || len(v.People) != 2 || len(v.Tasks) != 0 {
		t.Errorf("the board is %+v", v)
	}
	next := func() teamboard.Task {
		t.Helper()
		v := expect[teamboard.View](view, "board")
		if v.Whole || len(v.Tasks) != 1 {
			t.Fatalf("the change is %+v", v)
		}
		return v.Tasks[0]
	}
	k := read[teamboard.Task](ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: said("Add a parser"), Ask: bob.me().ID}))
	if got := next(); got.ID != k.ID || got.Asked != bob.me().ID || got.Status != teamboard.Backlog {
		t.Errorf("he is asked to take %+v", got)
	}
	task := "/boards/" + board + "/tasks/" + k.ID
	bob.ask("PATCH", at+"/tasks/"+k.ID, teamboard.TextChange{Text: said("Add a small parser"), Version: 1}).ok()
	next()
	bob.ask("POST", at+"/tasks/"+k.ID+"/messages", teamboard.Message{Text: "On it"}).ok()
	next()
	bob.ask("POST", at+"/tasks/"+k.ID+"/move", teamboard.Place{}).ok()
	next()
	bob.ask("POST", at+"/tasks/"+k.ID+"/owner", teamboard.OwnerChange{Do: teamboard.Take}).ok()
	if got := next(); got.Owner != bob.me().ID || got.Carried != teamboard.Nowhere {
		t.Errorf("he has taken %+v", got)
	}
	if got := read[teamboard.Task](his.ask("POST", "/api/edge"+task+"/owner", teamboard.OwnerChange{Do: teamboard.Carry})); got.Carried != teamboard.Here {
		t.Errorf("his computer carries %+v", got)
	}
	if got := next(); got.Carried != teamboard.Elsewhere {
		t.Errorf("he sees in the browser %+v", got)
	}
	his.ask("PUT", "/api/edge"+task+"/status", teamboard.Standing{Status: teamboard.Done, Since: time.Now(), Pulls: []string{"https://example.com/1"}}).ok()
	if got := next(); got.Status != teamboard.Done || len(got.Pulls) != 1 {
		t.Errorf("it is done: %+v", got)
	}

	d := read[teamboard.Detail](ada.ask("GET", at+"/tasks/"+k.ID, nil))
	if d.Wrote.Text != "Add a small parser" || len(d.Entries) != 6 {
		t.Errorf("all of it is %+v", d)
	}
	if v := read[teamboard.View](his.ask("GET", "/api/edge/boards/"+board+"?after=1", nil)); v.Whole || len(v.Tasks) != 1 {
		t.Errorf("his computer reads %+v", v)
	}

	// Another board says nothing here.
	hers.share("Site")
	ada.ask("PATCH", at, teamboard.BoardChange{Name: "Our app", Owner: bob.me().ID}).ok()
	for name := ""; name != "Our app"; {
		name = expect[teamboard.View](view, "board").Board.Name
	}
	bob.ask("DELETE", at, nil).ok()
	for name := ""; name != "gone"; {
		name, _, _ = view.next()
	}
	if _, _, open := view.next(); open {
		t.Error("the stream of a board that is gone goes on")
	}
}

func TestSharedBoard_WhatIsRefused(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	hers, his := w.join(t, ada, org), w.join(t, bob, org)
	board := hers.share("App")
	at := "/api/o/" + org + "/boards/" + board
	his.opens(board)
	write := func(needs ...string) string {
		t.Helper()
		return read[teamboard.Task](ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: teamboard.Text{Text: "Something", Needs: needs}})).ID
	}
	first := write()
	second := write(first)
	k := at + "/tasks/" + first
	change := func(text string, version int64, needs ...string) teamboard.TextChange {
		return teamboard.TextChange{Text: teamboard.Text{Text: text, Needs: needs}, Version: version}
	}
	for _, c := range []struct {
		got    answer
		status int
		code   string
	}{
		{bob.ask("PATCH", at, teamboard.BoardChange{Name: "Mine"}), http.StatusForbidden, "board_owner_required"},
		{ada.ask("PATCH", at, teamboard.BoardChange{Owner: "nobody"}), http.StatusConflict, "person_cannot_see_board"},
		{ada.ask("PATCH", at, teamboard.BoardChange{Name: strings.Repeat("x", 81)}), http.StatusBadRequest, "name_invalid"},
		{ada.ask("POST", at+"/tasks", teamboard.NewTask{}), http.StatusBadRequest, "task_text_invalid"},
		{ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: teamboard.Text{Text: "a", Needs: []string{"none"}}}), http.StatusBadRequest, "invalid_body"},
		{ada.ask("POST", k+"/messages", teamboard.Message{}), http.StatusBadRequest, "message_invalid"},
		{ada.ask("PATCH", k, change("Something", 1, second)), http.StatusConflict, "tasks_wait_for_each_other"},
		{ada.ask("PATCH", k, change("Something", 7)), http.StatusConflict, "task_changed_since"},
		{bob.ask("DELETE", k, nil), http.StatusForbidden, "task_not_yours"},
		{bob.ask("GET", at+"/tasks/none", nil), http.StatusNotFound, "not_found"},
		{his.ask("PUT", "/api/edge/boards/"+board+"/keys", teamboard.NewKeys{Keys: map[string]string{repo: "new"}}), http.StatusForbidden, "board_owner_required"},
	} {
		c.got.refused(c.status, c.code)
	}
	his.ask("POST", "/api/edge/boards/"+board+"/tasks/"+first+"/owner", teamboard.OwnerChange{Do: teamboard.Take}).ok()
	ada.ask("POST", k+"/owner", teamboard.OwnerChange{Do: teamboard.Take}).refused(http.StatusConflict, "task_taken")
	bob.ask("POST", k+"/owner", teamboard.OwnerChange{Do: teamboard.GiveBack}).refused(http.StatusConflict, "task_elsewhere")
	his.ask("PUT", "/api/edge/boards/"+board+"/tasks/"+first+"/status", teamboard.Standing{Status: "in_progress"}).ok()
	bob.ask("POST", k+"/move", teamboard.Place{}).refused(http.StatusConflict, "task_at_work")
	ada.ask("DELETE", at+"/tasks/"+second, nil).ok()
	hers.ask("PUT", "/api/edge/boards/"+board+"/keys", teamboard.NewKeys{Keys: map[string]string{repo: "new"}}).ok()

	// A text in any script fits, and what is far larger is not read.
	ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: teamboard.Text{Text: strings.Repeat("語", 50_000), Criteria: strings.Repeat("語", 50_000)}}).ok()
	ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: said(strings.Repeat("x", largestText))}).refused(http.StatusRequestEntityTooLarge, "body_too_large")
	if list := read[teamboard.Boards](bob.ask("GET", "/api/o/"+org+"/boards", nil)).Boards; len(list) != 1 || list[0].Name != "App" {
		t.Errorf("the boards are %+v", list)
	}
}

// A computer is told that there is something to ask for, when its person may ask for it.
func TestSharedBoard_ComputersHearOfNews(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	hers, his, stranger := w.join(t, ada, org), w.join(t, bob, org), w.join(t, carol, carol.me().Open)
	adas, bobs, carols := hers.connect(), his.connect(), stranger.connect()
	gets := func(s *sharing, want string) {
		t.Helper()
		if got, err := readFrom[teamboard.Notice](s); err != nil || got.Type != want {
			t.Fatalf("the notice is %+v, %v, want %s", got, err, want)
		}
	}
	board := hers.share("App")
	gets(bobs, teamboard.FrameKeys)
	at := "/api/o/" + org + "/boards/" + board
	ada.ask("POST", at+"/tasks", teamboard.NewTask{Text: said("Something")}).ok()
	gets(adas, teamboard.FrameNews)

	// Had Bob heard of the task, it would have come before this one.
	bobs.comment("why?")
	bobs.says(bob.me().ID, "why?")
	his.opens(board)
	gets(bobs, teamboard.FrameNews)
	ada.ask("DELETE", at, nil).ok()
	gets(bobs, teamboard.FrameNews)

	carols.comment("mine")
	carols.says(carol.me().ID, "mine")
}

// The stream ends for somebody who does not see the board any more, although nothing on it
// has changed, and for somebody who is signed out.
func TestSharedBoard_EndsWithTheAccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := newOffice(t)
		ada, bob, org := o.team()
		slug := strings.TrimPrefix(org, "/api/o/")
		computer := func(session string) string {
			offer := read[joining.Offer](o.asEdge("", "POST", "/api/edge/join", `{"name": "laptop"}`))
			o.ask(session, "POST", "/api/connect/"+offer.Code, `{"organization": "`+slug+`"}`).ok()
			return read[joining.Grant](o.asEdge("", "POST", "/api/edge/token", `{"secret": "`+offer.Secret+`"}`)).Token
		}
		hers, his := computer(ada), computer(bob)
		id := uuid.NewString()
		o.asEdge(hers, "POST", "/api/edge/boards", `{"id": "`+id+`", "name": "App", "keys": {"`+repo+`": "key"}}`).ok()
		show := func(token string) {
			o.asEdge(token, "PUT", "/api/edge/boards/keys", `{"keys": {"`+repo+`": {"`+id+`": "key"}}, "refused": []}`).ok()
		}
		show(his)
		live := org + "/boards/" + id + "/live"
		adas, bobs := o.watch(ada, live), o.watch(bob, live)
		time.Sleep(23 * time.Hour)
		show(hers)
		synctest.Wait()
		if adas.Load() != nil || bobs.Load() != nil {
			t.Fatal("the stream ends while they see the board")
		}
		time.Sleep(time.Hour + askAgain)
		synctest.Wait()
		if adas.Load() != nil || bobs.Load() == nil {
			t.Fatal("the stream ends for who sees the board, or not for who does not any more")
		}
		if text := string(bobs.Load().body); !strings.Contains(text, "event: gone") {
			t.Errorf("the last word is %s", text)
		}
		o.ask(ada, "POST", "/api/signout", "").ok()
		time.Sleep(askAgain)
		synctest.Wait()
		if adas.Load() == nil {
			t.Fatal("the stream goes on for somebody who is signed out")
		}
		// The board was sent at first, and when Bob did not see it any more.
		if n := strings.Count(string(adas.Load().body), "event: board"); n != 2 {
			t.Errorf("the board was sent %d times", n)
		}
	})
}
