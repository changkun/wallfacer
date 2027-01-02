// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/core"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	teamboards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

const (
	teamRepo   = "example.com/acme/app"
	teamRemote = "git@example.com:acme/app.git"
	someCommit = "c0ffee00c0ffee00c0ffee00c0ffee00c0ffee00"
)

// office is a team of Ada and Bob, who each have a computer with a clone of the repository.
type office struct {
	*servertest.Team
	host      string
	hers, his *mate
}

// A mate is a member with the wallfacer of their computer.
type mate struct {
	*api
	servertest.Member
	t      *testing.T
	folder string
	at     *teamboards.Client
	news   chan struct{}
	of     memberOf
	proven atomic.Pointer[time.Time] // when the server has seen the keys last
	asks   func()                    // is called before the server is asked something, if it is set
	sends  line                      // to the server
}

func newOffice(t *testing.T) *office {
	t.Helper()
	t.Parallel()
	return openOffice(t)
}

func openOffice(t *testing.T) *office {
	t.Helper()
	team, ada := servertest.New(t)
	o := &office{Team: team, host: testrepo.New(t, "a.md", "A")}
	o.hers = o.mate(t, ada)
	o.his = o.mate(t, team.Add("Bob"))
	return o
}

func (o *office) mate(t *testing.T, of servertest.Member) *mate {
	t.Helper()
	m := &mate{Member: of, t: t, folder: o.clone(t), news: make(chan struct{}, 1)}
	m.api = newManagedAPI(t, m.folder)
	c, server := of.Computer(), m.sends.to(t, &o.URL)
	at := func() (joining.Server, string, bool) {
		if m.asks != nil {
			m.asks()
		}
		return joining.Server(server), c.Token, true
	}
	m.at = teamboards.New(at, computer.New())
	m.proven.Store(new(time.Time))
	ctx, leave := context.WithCancel(t.Context())
	t.Cleanup(leave)
	team := &core.Team{
		ID: "acme", Name: "Acme", Server: at, News: m.news,
		Proven:         func() time.Time { return *m.proven.Load() },
		SharesComments: func() bool { return false },
		Show:           func(coordinator.SharedWork) error { return errors.New("no connection") },
		Shipping: func(context.Context) (shipchoice.Suggested, bool, error) {
			return shipchoice.Suggested{Land: shipchoice.LandPull, Release: shipchoice.ReleaseNone}, true, nil
		},
	}
	m.app.SetTeams(&m.of)
	m.becomes(t, &m.of, team)
	m.app.FollowTeam(ctx, team)
	return m
}

// clone returns a folder with the repository of the team.
func (o *office) clone(t *testing.T) string {
	t.Helper()
	folder := testrepo.New(t, "a.md", "A")
	testrepo.Behind(t, folder, teamRemote, o.host, testrepo.Write)
	return folder
}

// share has Ada share her workspace, and returns the ID of the board.
func (o *office) share() string {
	o.hers.t.Helper()
	rec := o.hers.do(http.MethodPost, "/team", `{"name":"App"}`)
	wantReply(o.hers.t, rec, http.StatusOK, `"team_board":"`)
	return decode[struct {
		TeamBoard string `json:"team_board"`
	}](o.hers.t, rec).TeamBoard
}

// shareWithBob is share, after which Bob has a workspace that shows the board.
func (o *office) shareWithBob() string {
	o.hers.t.Helper()
	id := o.share()
	o.his.proves()
	o.his.opens(id)
	return id
}

// proves shows the server the keys that the computer finds.
func (m *mate) proves() {
	m.t.Helper()
	found, err := boardkey.Find(m.t.Context(), computer.New().Repository(m.folder))
	must(m.t, err)
	_, err = m.at.Show(m.t.Context(), teamboard.Found{Keys: map[string]map[string]string{teamRepo: found.Boards}})
	must(m.t, err)
	m.proven.Store(new(time.Now()))
	m.news <- struct{}{}
}

func (m *mate) opens(board string) {
	m.t.Helper()
	rec := m.do(http.MethodPost, "/api/team/boards/"+board+"/open", "")
	wantReply(m.t, rec, http.StatusCreated, `"team_board":"`+board+`"`)
	m.moveTo(decode[workspaceReply](m.t, rec).ID)
}

// moveTo has the requests be about another workspace.
func (m *mate) moveTo(ws string) {
	m.t.Helper()
	opened, leave, err := m.m.Open(ws)
	must(m.t, err)
	m.t.Cleanup(leave)
	m.ws, m.s = ws, opened.Store
}

// news is what a page is told of the board.
type teamNews struct {
	State string         `json:"state"`
	View  teamboard.View `json:"view"`
}

// board returns the board as the server has it for the person.
func (m *mate) board(id string) teamboard.View {
	m.t.Helper()
	var v teamboard.View
	if status := m.Ask(http.MethodGet, "/boards/"+id, nil, &v); status != http.StatusOK {
		m.t.Fatalf("%s is answered %d for the board", m.Name, status)
	}
	return v
}

// card waits for a task of the board with this title that is as wanted.
func (m *mate) card(board, title string, is func(teamboard.Task) bool) (k teamboard.Task) {
	m.t.Helper()
	testwait.For(m.t, func() bool {
		for _, k = range m.board(board).Tasks {
			if k.Title == title && is(k) {
				return true
			}
		}
		return false
	})
	return k
}

// nextOfTeam returns what the page of a workspace is told next about the board.
func (c *boardClient) nextOfTeam(t *testing.T) string {
	t.Helper()
	select {
	case data := <-c.team:
		return data
	case <-time.After(waitLimit):
		t.Fatal("the page hears nothing of the board")
		return ""
	}
}

// hearsOfTeam waits until the page is told something with this text.
func (c *boardClient) hearsOfTeam(t *testing.T, text string) string {
	t.Helper()
	for {
		if data := c.nextOfTeam(t); strings.Contains(data, text) {
			return data
		}
	}
}

func anyCard(teamboard.Task) bool { return true }

// has waits for a task here with this text that is as wanted.
func (m *mate) has(prompt string, is func(*store.Task) bool) (t *store.Task) {
	m.t.Helper()
	testwait.For(m.t, func() bool {
		for _, task := range m.s.ListTasks(m.t.Context(), true) {
			if task.Prompt == prompt && is(&task) {
				t = &task
				return true
			}
		}
		return false
	})
	return t
}

func anyTask(*store.Task) bool { return true }

// implements has the tasks of the backlog start by themselves, several at once.
func (m *mate) implements() {
	m.t.Helper()
	m.automate(m.t)
	wantReply(m.t, m.do(http.MethodPut, "/api/workspaces/"+m.ws, `{"max_parallel":5}`), http.StatusOK, "")
	wantReply(m.t, m.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, "")
}

// writes puts a task on the board for whoever takes it, or for somebody who is asked.
func (m *mate) writes(title, ask string) teamboard.Task {
	m.t.Helper()
	rec := m.do(http.MethodPost, "/team/tasks", toJSON(m.t, teamboard.NewTask{Text: teamboard.Text{Title: title, Text: title}, Ask: ask}))
	wantReply(m.t, rec, http.StatusCreated, "")
	return decode[teamboard.Task](m.t, rec)
}

// owns does something about the owner of a task.
func (m *mate) owns(id, change string, status int, text string) {
	m.t.Helper()
	wantReply(m.t, m.do(http.MethodPost, "/team/tasks/"+id+"/owner", change), status, text)
}

func TestTeamBoard_Share(t *testing.T) {
	o := newOffice(t)
	ada := o.hers
	begun := ada.makes(t, "add a parser", store.TaskStatusWaiting)
	ada.makes(t, "long done", store.TaskStatusDone)
	wantReply(t, ada.do(http.MethodPut, "/api/workspaces/"+ada.ws, `{"shown":true}`), http.StatusOK, `"shown":true`)

	id := o.share()
	v := ada.board(id)
	if v.Board.Name != "App" || !slices.Equal(v.Board.Repositories, []string{teamRepo}) || len(v.Tasks) != 1 || v.Tasks[0].ID != begun.String() || v.Tasks[0].Owner != ada.ID {
		t.Errorf("the board is %+v", v)
	}
	wantReply(t, ada.do(http.MethodPost, "/team", `{}`), http.StatusConflict, `team_board_shown`)
	// It is not shown in the other way too, nor from now on.
	wantReply(t, ada.do(http.MethodPut, "/api/workspaces/"+ada.ws, `{"shown":true}`), http.StatusOK, `"shown":false`)

	// The team has agreed on the repositories, and not on where they are on a computer.
	other := testrepo.New(t, "a.md", "A")
	testrepo.AtHost(t, other, "git@example.com:acme/other.git", true)
	folders := func(f ...string) string { return toJSON(t, map[string]any{"folders": f}) }
	wantReply(t, ada.do(http.MethodPut, "/api/workspaces/"+ada.ws, folders(ada.folder, other)), http.StatusConflict, `team_board_folders_fixed`)
	wantReply(t, ada.do(http.MethodPut, "/api/workspaces/"+ada.ws, folders(o.clone(t))), http.StatusOK, id)

	// A new task is on it by itself, and one that ends says so.
	ada.createTask(t, "add a formatter")
	ada.card(id, "add a formatter", anyCard)
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), begun, store.TaskStatusDone))
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.Done })
}

func TestTeamBoard_ShareIsRefused(t *testing.T) {
	o := newOffice(t)
	ada := o.hers
	alone := ada.in(ada.createWorkspace(t, "alone", testrepo.New(t, "a.md", "A")))
	wantReply(t, alone.do(http.MethodPost, "/team", `{}`), http.StatusConflict, `team_board_folder_without_host`)

	testrepo.Behind(t, ada.folder, teamRemote, o.host, testrepo.Read)
	wantReply(t, ada.do(http.MethodPost, "/team", `{}`), http.StatusConflict, `team_board_key_refused`)
	testrepo.Behind(t, ada.folder, teamRemote, o.host, testrepo.Write)

	o.Down(true)
	wantReply(t, ada.do(http.MethodPost, "/team", `{}`), http.StatusServiceUnavailable, `team_server_unavailable`)
	wantReply(t, ada.do(http.MethodGet, "/api/team/boards", ""), http.StatusServiceUnavailable, `team_server_unavailable`)
	o.Down(false)

	for _, path := range []string{"/team/leave", "/team/tasks"} {
		wantReply(t, ada.do(http.MethodPost, path, `{}`), http.StatusNotFound, `team_board_not_shown`)
	}
	wantReply(t, ada.do(http.MethodDelete, "/team", ""), http.StatusNotFound, `team_board_not_shown`)
	ada.owns(uuid.NewString(), `{"do":"take"}`, http.StatusNotFound, `team_board_not_shown`)

	ada.becomes(t, &ada.of)
	wantReply(t, ada.do(http.MethodPost, "/team", `{}`), http.StatusConflict, `server_not_joined`)
	wantReply(t, ada.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `{"boards":[]}`)
	wantReply(t, ada.do(http.MethodPost, "/api/team/boards/"+uuid.NewString()+"/open", ""), http.StatusNotFound, `team_board_not_found`)
}

// A computer can be updated before the server.
func TestTeamBoard_ServerFromBefore(t *testing.T) {
	o := newOffice(t)
	before := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteError(w, http.StatusNotFound, httpjson.Error{Code: "unknown_endpoint", Message: "There is nothing here."})
	}))
	t.Cleanup(before.Close)
	o.URL = before.URL
	wantReply(t, o.hers.do(http.MethodPost, "/team", `{}`), http.StatusConflict, `team_server_outdated`)
	wantReply(t, o.hers.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `{"boards":[]}`)
	keys, err := boardkey.Find(t.Context(), computer.New().Repository(o.hers.folder))
	must(t, err)
	if len(keys.Boards) > 0 {
		t.Errorf("the repository keeps the key of a board that there is not: %v", keys)
	}
}

// The way in which the organization ships is offered where its members work together.
func TestTeamBoard_ShipsLikeTheOrganization(t *testing.T) {
	o := newOffice(t)
	const ofOrganization = `"reasons":["organization"]`
	if rec := o.hers.do(http.MethodGet, "/shipping/proposals", ""); strings.Contains(rec.Body.String(), ofOrganization) {
		t.Errorf("a workspace of the person alone is offered %s", rec.Body)
	}
	o.share()
	wantReply(t, o.hers.do(http.MethodGet, "/shipping/proposals", ""), http.StatusOK, ofOrganization)
}

// A board that no workspace shows does not stay at the server.
func TestTeamBoard_ShareIsNotStored(t *testing.T) {
	o := newOffice(t)
	ada := o.hers
	file := filepath.Join(ada.config, "workspaces.json")
	ada.asks = func() { // after the request has read the workspace
		ada.asks = nil
		must(t, os.Rename(file, file+".aside"))
		must(t, os.Mkdir(file, 0o700))
	}
	wantReply(t, ada.do(http.MethodPost, "/team", `{}`), http.StatusInternalServerError, `workspace_not_saved`)
	must(t, os.Remove(file))
	must(t, os.Rename(file+".aside", file))
	wantReply(t, ada.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `{"boards":[]}`)
}

// A board of the team is opened with the folders that are here already, or with one that
// the person chooses.
func TestTeamBoard_Open(t *testing.T) {
	o := newOffice(t)
	bob := o.his
	id := o.share()
	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `{"boards":[]}`)
	wantReply(t, bob.do(http.MethodPost, "/api/team/boards/"+id+"/open", ""), http.StatusNotFound, `team_board_not_found`)
	bob.proves()

	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `"workspace":"","missing":[]`)
	wantReply(t, bob.do(http.MethodDelete, "/api/workspaces/"+bob.ws, ""), http.StatusOK, "")
	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `"missing":["`+teamRepo+`"]`)
	open := func(folders ...string) string { return toJSON(t, map[string]any{"folders": folders}) }
	path := "/api/team/boards/" + id + "/open"
	wantReply(t, bob.do(http.MethodPost, path, ""), http.StatusConflict, `team_board_folders_missing`)
	wantReply(t, bob.do(http.MethodPost, path, open(t.TempDir())), http.StatusConflict, `team_board_folder_of_other_repository`)

	rec := bob.do(http.MethodPost, path, open(bob.folder))
	wantReply(t, rec, http.StatusCreated, `"name":"App"`)
	ws := decode[workspaceReply](t, rec)
	if !slices.Equal(ws.Folders, []string{bob.folder}) {
		t.Errorf("the folders are %v", ws.Folders)
	}
	wantReply(t, bob.do(http.MethodPost, path, ""), http.StatusOK, ws.ID)
	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `"workspace":"`+ws.ID+`","missing":[]`)
}

// The folder of a board can be written with "~" for the home folder, when it is opened and later.
func TestTeamBoard_OpenFromHome(t *testing.T) {
	folder := filepath.Join(home(t), "app")
	o := openOffice(t)
	id := o.share()
	o.his.proves()
	wantReply(t, o.his.do(http.MethodDelete, "/api/workspaces/"+o.his.ws, ""), http.StatusOK, "")
	must(t, os.Rename(o.his.folder, folder))
	written := toJSON(t, map[string]any{"folders": []string{"~/app"}})
	rec := o.his.do(http.MethodPost, "/api/team/boards/"+id+"/open", written)
	wantReply(t, rec, http.StatusCreated, `"name":"App"`)
	ws := decode[workspaceReply](t, rec)
	if !slices.Equal(ws.Folders, []string{folder}) {
		t.Errorf("the folders are %v, want %s", ws.Folders, folder)
	}
	wantReply(t, o.his.do(http.MethodPut, "/api/workspaces/"+ws.ID, written), http.StatusOK, "")
}

// Somebody takes a task that another has written, and both see how it goes.
func TestTeamBoard_Take(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his

	k := ada.writes("add a parser", "")
	if len(ada.s.ListTasks(t.Context(), true)) != 0 {
		t.Error("a task for whoever takes it is on the computer of who wrote it")
	}
	wantReply(t, bob.do(http.MethodGet, "/team/tasks/"+k.ID, ""), http.StatusOK, `"add a parser"`)
	wantReply(t, bob.do(http.MethodGet, "/team/tasks/nothing", ""), http.StatusNotFound, `team_task_not_found`)
	_, err := bob.m.Update(bob.ws, func(ws *workspace.Workspace) error { ws.CreatedBy = "bob"; return nil })
	must(t, err)
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, k.ID)
	task := bob.has("add a parser", anyTask) // without waiting for the next look
	if task.CreatedBy != "bob" {
		t.Errorf("the task is of %q, and not of whom the workspace is", task.CreatedBy)
	}
	_, err = bob.m.Update(bob.ws, func(ws *workspace.Workspace) error { ws.CreatedBy = ""; return nil })
	must(t, err)
	if task.ID.String() != k.ID || task.Status != store.TaskStatusBacklog {
		t.Errorf("the task here is %+v", task)
	}
	ada.owns(k.ID, `{"do":"take"}`, http.StatusConflict, `task_taken`)

	// What they say to each other is on the task here, for both.
	wantReply(t, ada.do(http.MethodPost, "/team/tasks/"+k.ID+"/messages", `{"text":"Mind the tabs."}`), http.StatusNoContent, "")
	bob.news <- struct{}{}
	bob.has("add a parser", func(t *store.Task) bool { return t.UnreadRemark() != nil && t.UnreadRemark().Name == "Ada" })
	wantReply(t, bob.post(task.ID, "/remarks", `{"text":"I do."}`), http.StatusNoContent, "")
	if n := len(bob.task(t, task.ID).Remarks); n != 2 {
		t.Errorf("the task here has %d messages", n)
	}
	wantReply(t, ada.do(http.MethodGet, "/team/tasks/"+k.ID, ""), http.StatusOK, `"I do."`)
	o.Down(true)
	wantReply(t, bob.post(task.ID, "/remarks", `{"text":"And you?"}`), http.StatusServiceUnavailable, `team_server_unavailable`)
	o.Down(false)

	must(t, bob.s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting))
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.Waiting && k.NeedsPerson })
}

// A task whose text somebody else has changed does not start by itself until its person
// has read it.
func TestTeamBoard_ChangedText(t *testing.T) {
	o := newOffice(t)
	o.shareWithBob()
	ada, bob := o.hers, o.his
	k := ada.writes("add a parser", "")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	edit := func(version int64, text string) {
		t.Helper()
		change := teamboard.TextChange{Text: teamboard.Text{Title: k.Title, Text: text}, Version: version}
		wantReply(t, ada.do(http.MethodPatch, "/team/tasks/"+k.ID, toJSON(t, change)), http.StatusOK, "")
		bob.news <- struct{}{}
		bob.has(text, func(t *store.Task) bool { return t.Shared.ChangedBy == ada.ID })
	}
	edit(bob.has("add a parser", anyTask).Shared.Version, "add two parsers")
	task := bob.has("add two parsers", anyTask)

	if body := bob.do(http.MethodGet, "/api/inbox", "").Body.String(); strings.Contains(body, "Ada edited the task") {
		t.Errorf("Bob starts his tasks himself and is told: %s", body)
	}
	bob.implements()
	free := bob.createTask(t, "add a formatter")
	testwait.For(t, func() bool { _, runs := bob.r.run(free); return runs })
	if _, runs := bob.r.run(task.ID); runs {
		t.Error("it starts with a text that its person has not read")
	}
	wantReply(t, bob.do(http.MethodGet, "/api/inbox", ""), http.StatusOK, "Ada edited the task")

	wantReply(t, bob.post(task.ID, "/seen", ""), http.StatusNoContent, "")
	testwait.For(t, func() bool { _, runs := bob.r.run(task.ID); return runs })
}

// Whoever starts a task by hand has read it.
func TestTeamBoard_StartByHand(t *testing.T) {
	o := newOffice(t)
	o.shareWithBob()
	ada, bob := o.hers, o.his
	k := ada.writes("add a parser", "")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	task := bob.has("add a parser", anyTask)
	shared := *task.Shared
	shared.ChangedBy = ada.ID
	must(t, bob.s.SetShared(t.Context(), task.ID, &shared))
	wantReply(t, bob.patch(task.ID, `{"status":"in_progress"}`), http.StatusOK, "")
	if by := bob.task(t, task.ID).Shared.ChangedBy; by != "" {
		t.Errorf("the change of %s is still to be read", by)
	}
}

// A task waits for one of somebody else.
func TestTeamBoard_WaitsForOthers(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	first := ada.createTask(t, "add a parser")
	on := ada.card(id, "add a parser", anyCard).ID
	rec := ada.do(http.MethodPost, "/team/tasks", toJSON(t, teamboard.NewTask{Text: teamboard.Text{Title: "add a formatter", Text: "add a formatter", Needs: []string{on}}}))
	wantReply(t, rec, http.StatusCreated, "")
	bob.owns(decode[teamboard.Task](t, rec).ID, `{"do":"take"}`, http.StatusOK, "")
	second := bob.has("add a formatter", anyTask)

	bob.implements()
	free := bob.createTask(t, "add a linter")
	testwait.For(t, func() bool { _, runs := bob.r.run(free); return runs })
	if _, runs := bob.r.run(second.ID); runs {
		t.Error("it does not wait for the task of Ada")
	}
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), first, store.TaskStatusDone))
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.Done })
	bob.news <- struct{}{}
	testwait.For(t, func() bool { _, runs := bob.r.run(second.ID); return runs })
}

// The backlog has the same order for everybody, whoever moves a task.
func TestTeamBoard_Move(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	mine := map[string]uuid.UUID{}
	for _, title := range []string{"one", "two", "three"} {
		mine[title] = ada.createTask(t, title)
		ada.card(id, title, anyCard)
	}
	onBoard := func() (titles []string) {
		tasks := bob.board(id).Tasks
		slices.SortFunc(tasks, func(a, b teamboard.Task) int { return int(a.Position - b.Position) })
		for _, k := range tasks {
			titles = append(titles, k.Title)
		}
		return titles
	}
	here := func() (titles []string) {
		for _, task := range ada.s.ListTasksByStatus(t.Context(), store.TaskStatusBacklog) {
			titles = append(titles, task.Prompt)
		}
		return titles
	}
	order := func(want ...string) {
		t.Helper()
		testwait.For(t, func() bool { return slices.Equal(onBoard(), want) && slices.Equal(here(), want) })
	}
	first := onBoard()
	order(first...)
	wantReply(t, ada.post(mine[first[2]], "/move", `{"after":null}`), http.StatusOK, "")
	order(first[2], first[0], first[1])
	wantReply(t, ada.post(mine[first[2]], "/move", toJSON(t, map[string]any{"after": mine[first[0]]})), http.StatusOK, "")
	order(first[0], first[2], first[1])
	wantReply(t, bob.do(http.MethodPost, "/team/tasks/"+mine[first[1]].String()+"/move", `{"after":""}`), http.StatusNoContent, "")
	ada.news <- struct{}{}
	order(first[1], first[0], first[2])

	// Work on a task here has begun, and the board does not know yet.
	begun := ada.createTask(t, "begun")
	ada.card(id, "begun", anyCard)
	o.Down(true)
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), begun, store.TaskStatusWaiting))
	wantReply(t, ada.post(mine["one"], "/move", toJSON(t, map[string]any{"after": begun})), http.StatusConflict, "is no longer in the backlog")
	wantReply(t, ada.post(begun, "/move", `{"after":null}`), http.StatusConflict, "is no longer in the backlog")
}

// Whoever has written a task takes it back while nobody has it.
func TestTeamBoard_Withdraw(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada := o.hers
	k := ada.writes("add a parser", "")
	wantReply(t, ada.do(http.MethodDelete, "/team/tasks/"+k.ID, ""), http.StatusNoContent, "")
	if tasks := ada.board(id).Tasks; len(tasks) != 0 && !tasks[0].Gone {
		t.Errorf("the board still has %+v", tasks)
	}
}

// The work that has begun goes with a task that is given to somebody else.
func TestTeamBoard_HandOver(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	begun := ada.createTask(t, "add a parser")
	ada.card(id, "add a parser", anyCard)
	must(t, ada.s.UpdateTaskWorktrees(t.Context(), begun, map[string]string{ada.folder: t.TempDir()}, "task/x"))
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), begun, store.TaskStatusInProgress))
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.InProgress })
	ada.r.onStop = func(uuid.UUID) { _ = ada.s.ForceUpdateTaskStatus(context.Background(), begun, store.TaskStatusWaiting) }

	branch := "task/" + begun.String()[:8] + "-" + someCommit[:8]
	ada.r.Handed = map[string]teamboard.Work{ada.folder: {Branch: branch, Commit: someCommit, Target: "main"}}
	give := toJSON(t, teamboard.OwnerChange{Do: teamboard.GiveBack, To: bob.ID})
	for _, broken := range []struct {
		err  error
		code string
	}{
		{&place.Unfinished{Command: "rebase", Folder: ada.folder}, "task_work_half_done"},
		{&gitremote.Refused{}, "task_not_handed_over"},
	} {
		ada.r.HandOverErr = broken.err
		ada.owns(begun.String(), give, http.StatusConflict, broken.code)
		if now := ada.task(t, begun); now.HasLeft() || !now.IsOn(id) {
			t.Errorf("after %s, the task is %+v", broken.code, now.Shared)
		}
	}
	ada.r.HandOverErr = nil
	ada.owns(begun.String(), give, http.StatusNoContent, "")
	if left := ada.s.ListTasks(t.Context(), true); len(left) != 0 || slices.Contains(ada.r.handedOver, store.TaskStatusInProgress) {
		t.Errorf("Ada still has %+v, and the work was handed over from %v", left, ada.r.handedOver)
	}

	bob.news <- struct{}{}
	k := bob.board(id).Tasks[0]
	if k.Asked != bob.ID || !k.HasWork {
		t.Fatalf("Bob is not asked to take it: %+v", k)
	}
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	task := bob.has("add a parser", anyTask)
	if taken := bob.r.TakenUp; len(taken) != 1 || taken[0][bob.folder].Commit != someCommit || !slices.Equal(bob.r.Dropped, []string{branch}) {
		t.Errorf("Bob goes on with %+v and drops %v", taken, bob.r.Dropped)
	}
	if task.BranchName == "" || !slices.ContainsFunc(task.WaitingMessages(), func(m store.Message) bool { return m.About == store.AboutHandOver }) {
		t.Errorf("the agent of Bob does not know that somebody has begun: %+v", task)
	}
}

// A commit that is not at the host any more is no reason to have no task.
func TestTeamBoard_LostWork(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	begun := ada.createTask(t, "add a parser")
	ada.card(id, "add a parser", anyCard)
	ada.r.Handed = map[string]teamboard.Work{ada.folder: {Branch: "task/01234567-c0ffee00", Commit: someCommit, Target: "main"}}
	ada.owns(begun.String(), `{"do":"give_back"}`, http.StatusNoContent, "")

	bob.r.Lost = []string{bob.folder}
	bob.news <- struct{}{}
	bob.owns(begun.String(), `{"do":"take"}`, http.StatusOK, "")
	task := bob.has("add a parser", anyTask)
	if len(task.WaitingMessages()) != 0 || len(bob.r.Dropped) != 0 || !bob.hasEvent(t, task.ID, store.EventTypeSystem, "part of their work is no longer") {
		t.Errorf("Bob is told of %+v and drops %v", task.WaitingMessages(), bob.r.Dropped)
	}
}

// The landing of a task ends when it goes to somebody else, unless it has landed by then.
func TestTeamBoard_HandOverWhileItLands(t *testing.T) {
	o := newOffice(t)
	id := o.share()
	ada := o.hers
	lands := ada.makes(t, "add a parser", store.TaskStatusCommitting)
	ada.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.Committing })
	ada.r.takeOutErr = store.ErrPublished
	ada.owns(lands.String(), `{"do":"give_back"}`, http.StatusConflict, `task_work_landed`)
	ada.r.takeOutErr = nil
	ada.r.onTakeOut = func(id uuid.UUID) { must(t, ada.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting)) }
	ada.owns(lands.String(), `{"do":"give_back"}`, http.StatusNoContent, "")
	if left := ada.s.ListTasks(t.Context(), true); len(left) != 0 {
		t.Errorf("Ada still has %+v", left)
	}
}

// Work that only this computer has stays, also when somebody else has the task.
func TestTeamBoard_TakenAway(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his // the board is Ada's
	k := ada.writes("add a parser", "")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	other := ada.writes("add a formatter", "")
	bob.owns(other.ID, `{"do":"take"}`, http.StatusOK, "")
	begun := bob.has("add a parser", anyTask).ID
	must(t, bob.s.UpdateTaskWorktrees(t.Context(), begun, map[string]string{bob.folder: t.TempDir()}, "task/x"))
	must(t, bob.s.ForceUpdateTaskStatus(t.Context(), begun, store.TaskStatusInProgress))
	bob.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.InProgress })

	done := ada.writes("add a linter", "")
	bob.owns(done.ID, `{"do":"take"}`, http.StatusOK, "")

	from := func() string { return toJSON(t, teamboard.OwnerChange{Do: teamboard.Take, From: bob.ID}) }
	ada.owns(k.ID, from(), http.StatusOK, "")
	ada.owns(other.ID, from(), http.StatusOK, "")
	ada.owns(done.ID, from(), http.StatusOK, "")
	// Bob has not heard of it when he finishes one of them.
	must(t, bob.s.ForceUpdateTaskStatus(t.Context(), bob.has("add a linter", anyTask).ID, store.TaskStatusDone))
	bob.has("add a linter", func(t *store.Task) bool { return t.Status == store.TaskStatusDone })
	bob.news <- struct{}{}
	bob.has("add a parser", (*store.Task).HasLeft)
	bob.has("add a linter", (*store.Task).HasLeft)
	testwait.For(t, func() bool { return len(bob.s.ListTasks(t.Context(), true)) == 2 })
	// The agent is stopped once it is stored that the task has left.
	testwait.For(t, func() bool { return slices.Contains(bob.r.KillCalls(), begun) })
}

// A workspace shows the tasks of the person alone again.
func TestTeamBoard_Leave(t *testing.T) {
	o := newOffice(t)
	wantReply(t, o.hers.do(http.MethodPut, "/api/workspaces/"+o.hers.ws, `{"shown":true}`), http.StatusOK, `"shown":true`)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	k := ada.writes("add a parser", "")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")

	wantReply(t, bob.do(http.MethodDelete, "/team", ""), http.StatusForbidden, `board_owner_required`)
	o.Down(true)
	wantReply(t, bob.do(http.MethodPost, "/team/leave", ""), http.StatusServiceUnavailable, `team_server_unavailable`)
	o.Down(false)
	wantReply(t, bob.do(http.MethodPost, "/team/leave", ""), http.StatusOK, `"team_board":""`)
	if task := bob.has("add a parser", anyTask); task.Shared != nil {
		t.Errorf("the task is still on the board: %+v", task.Shared)
	}
	if owner := ada.board(id).Tasks[0].Owner; owner != "" {
		t.Errorf("the task is still of %s", owner)
	}

	mine := ada.createTask(t, "add a formatter")
	ada.card(id, "add a formatter", anyCard)
	wantReply(t, bob.do(http.MethodGet, "/api/workspaces", ""), http.StatusOK, `"team_board":""`)
	wantReply(t, ada.do(http.MethodPatch, "/team", `{"name":"The app"}`), http.StatusNoContent, "")
	wantReply(t, ada.do(http.MethodDelete, "/team", ""), http.StatusOK, `"shown":false,"team_board":""`)
	if task := ada.task(t, mine); task.Shared != nil {
		t.Errorf("the task is still on the board: %+v", task.Shared)
	}
	if status := bob.Ask(http.MethodGet, "/boards/"+id, nil, nil); status != http.StatusNotFound {
		t.Errorf("the board that was taken down is answered with %d", status)
	}
	if found, err := boardkey.Find(t.Context(), computer.New().Repository(ada.folder)); err != nil || len(found.Boards) != 0 {
		t.Errorf("the repository still has the keys %v, %v", found, err)
	}
}

// Nobody has a task for ever because their workspace was deleted.
func TestTeamBoard_DeleteWorkspace(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	k := ada.writes("add a parser", "")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	wantReply(t, bob.do(http.MethodDelete, "/api/workspaces/"+bob.ws, ""), http.StatusOK, "")
	if owner := ada.board(id).Tasks[0].Owner; owner != "" {
		t.Errorf("the task is still of %s", owner)
	}
}

// The page of a workspace is told what is new on the board of the team.
func TestTeamBoard_Stream(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	page := bob.connect(t, "", "")
	next := func() teamNews {
		t.Helper()
		var n teamNews
		must(t, json.Unmarshal([]byte(page.nextOfTeam(t)), &n, jsonopt.Read))
		return n
	}
	n := next()
	for n.State != "here" { // until the server has answered
		n = next()
	}
	if !n.View.Whole || n.View.Board.ID != id || n.View.You != bob.ID {
		t.Errorf("the page has %+v", n)
	}
	counts := len(page.counts)
	bob.makes(t, "only here", store.TaskStatusInProgress) // no news of the board
	testwait.For(t, func() bool { return len(page.counts) > counts })
	bob.has("only here", func(t *store.Task) bool { return t.Shared != nil })
	for n = next(); len(n.View.Tasks) == 0; n = next() {
		t.Errorf("the page is told of nothing: %+v", n)
	}
	ada.writes("add a parser", "")
	bob.news <- struct{}{}
	n = next()
	if n.View.Whole || len(n.View.Tasks) != 1 || n.View.Tasks[0].Title != "add a parser" {
		t.Errorf("the page hears of %+v", n)
	}
	wantReply(t, bob.do(http.MethodPost, "/team/leave", ""), http.StatusOK, "")
	page.hearsOfTeam(t, "null")
}

// The person hears of what others do with the tasks that they have written. The Inbox lists only
// what asks something of them.
func TestTeamBoard_Notices(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	told := ada.listens(t, `{"notify_waiting":true}`)
	ada.automate(t)
	hears := func(title, text string, waits bool) {
		t.Helper()
		ada.news <- struct{}{}
		testwait.For(t, func() bool {
			for _, n := range told() {
				if strings.Contains(n.Text, "Ada has") {
					t.Errorf("Ada is told what she has done: %+v", n)
				}
				if n.Title == title && strings.HasPrefix(n.Text, text) {
					if n.Waits != waits {
						t.Errorf("the notice says %t to whether it is in the Inbox: %+v", n.Waits, n)
					}
					return true
				}
			}
			return false
		})
	}
	k := ada.writes("add a parser", bob.ID)
	bob.news <- struct{}{}
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	wantReply(t, bob.do(http.MethodPost, "/team/tasks/"+k.ID+"/messages", `{"text":"Which one?"}`), http.StatusNoContent, "")
	hears("add a parser", "Bob commented on it", false)
	must(t, bob.s.ForceUpdateTaskStatus(t.Context(), bob.has("add a parser", anyTask).ID, store.TaskStatusDone))
	bob.card(id, "add a parser", func(k teamboard.Task) bool { return k.Status == teamboard.Done })
	hears("add a parser", "Bob completed it", false)
	own := ada.writes("add a linter", "")
	ada.owns(own.ID, `{"do":"take"}`, http.StatusOK, "")
	must(t, ada.s.ForceUpdateTaskStatus(t.Context(), ada.has("add a linter", anyTask).ID, store.TaskStatusDone))
	ada.card(id, "add a linter", func(k teamboard.Task) bool { return k.Status == teamboard.Done })
	bob.writes("add a formatter", ada.ID)
	hears("add a formatter", "Bob asked you to take it", true)
	wantReply(t, ada.do(http.MethodGet, "/api/inbox", ""), http.StatusOK, "Bob asked you to take it")
}

// What others have done before the program starts is no news, also when the server answers
// only later.
func TestTeamBoard_NoOldNotices(t *testing.T) {
	o := newOffice(t)
	id := o.share()
	ada, bob := o.hers, o.his
	bob.proves()
	write := func(title string) (k teamboard.Task) {
		t.Helper()
		if status := bob.Ask(http.MethodPost, "/boards/"+id+"/tasks", teamboard.NewTask{Text: teamboard.Text{Title: title, Text: title}}, &k); status != http.StatusCreated {
			t.Fatalf("status = %d", status)
		}
		return k
	}
	finish := func(k teamboard.Task) {
		t.Helper()
		ada.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
		must(t, ada.s.ForceUpdateTaskStatus(t.Context(), ada.has(k.Title, anyTask).ID, store.TaskStatusDone))
		ada.card(id, k.Title, func(k teamboard.Task) bool { return k.Status == teamboard.Done })
	}
	before, after := write("before"), write("after")
	finish(before)
	bob.opens(id)
	o.Down(true)
	told := bob.listens(t, `{"notify_waiting":true}`)
	bob.automate(t)
	page := bob.connect(t, "", "")
	page.hearsOfTeam(t, `"state":"away"`)
	o.Down(false)
	bob.news <- struct{}{}
	page.hearsOfTeam(t, `"state":"here"`)
	time.Sleep(time.Second)
	finish(after)
	bob.news <- struct{}{}
	var all []notice.Notice
	testwait.For(t, func() bool { all = append(all, told()...); return len(all) > 0 })
	if len(all) != 1 || all[0].Title != "after" {
		t.Errorf("Bob is told %+v", all)
	}
}

// Whoever has no access any more sees nothing of the board, and keeps their own tasks.
func TestTeamBoard_Gone(t *testing.T) {
	o := newOffice(t)
	id := o.shareWithBob()
	ada, bob := o.hers, o.his
	ada.writes("add a parser", "")
	mine := bob.createTask(t, "add a formatter")
	bob.card(id, "add a formatter", anyCard)
	page := bob.connect(t, "", "")
	wantReply(t, ada.do(http.MethodDelete, "/team", ""), http.StatusOK, "")
	bob.news <- struct{}{}
	last := page.hearsOfTeam(t, `"state":"gone"`)
	if strings.Contains(last, "parser") || bob.task(t, mine).HasLeft() {
		t.Errorf("Bob is told %s and has %+v", last, bob.task(t, mine).Shared)
	}
}
