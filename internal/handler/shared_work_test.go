// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// team is an organization at a server, and what it was sent.
type team struct {
	*handler.Team
	of        *memberOf
	mu        sync.Mutex
	away      bool
	frames    []coordinator.SharedWork
	connected chan struct{}
	leave     func()
	// ships answers how the organization ships.
	ships func(context.Context) (shipchoice.Shipping, bool, error)
}

// chessClub is another organization, of which nothing is known here.
var chessClub = &handler.Team{ID: "chess", Name: "Chess club", SharesComments: func() bool { return false }}

// joins has the computer be one of an organization that it is connected to.
func (a *api) joins(t *testing.T) *team {
	t.Helper()
	ctx, leave := context.WithCancel(t.Context())
	others := &team{of: new(memberOf), connected: make(chan struct{}, 1), leave: leave}
	others.Team = &handler.Team{
		ID: "acme", Name: "Acme",
		Show: func(w coordinator.SharedWork) error {
			others.mu.Lock()
			defer others.mu.Unlock()
			if others.away {
				return errors.New("no connection")
			}
			others.frames = append(others.frames, w)
			return nil
		},
		Connected: others.connected,
		Shipping:  func(ctx context.Context) (shipchoice.Shipping, bool, error) { return others.ships(ctx) },
		// These tests are not about comments.
		SharesComments: func() bool { return false },
	}
	a.h.SetTeams(others.of)
	a.becomes(t, others.of, others.Team)
	a.h.FollowTeam(ctx, others.Team)
	others.connected <- struct{}{}
	return others
}

func (o *team) set(change func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	change()
}

// got returns what they were sent since it was asked last.
func (o *team) got() (frames []coordinator.SharedWork) {
	time.Sleep(aMoment)
	o.set(func() { frames, o.frames = o.frames, nil })
	return frames
}

// one expects a single frame.
func (o *team) one(t *testing.T) coordinator.SharedWork {
	t.Helper()
	frames := o.got()
	if len(frames) != 1 {
		t.Fatalf("they were sent %d times: %+v", len(frames), frames)
	}
	return frames[0]
}

func (o *team) nothing(t *testing.T, when string) {
	t.Helper()
	if frames := o.got(); len(frames) != 0 {
		t.Errorf("%s, others are sent %+v", when, frames)
	}
}

func (a *api) show(t *testing.T, shown string) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"shown":`+shown+`}`), http.StatusOK, `"shown":`+shown)
}

func shows(t *testing.T, test func(t *testing.T, a *api, others *team)) {
	t.Helper()
	listensAndShows(t, `{}`, func(t *testing.T, a *api, others *team, _ func() []notice.Notice) { test(t, a, others) })
}

// listensAndShows is shows for a person who wants to be told what the settings name.
func listensAndShows(t *testing.T, settings string, test func(t *testing.T, a *api, others *team, told func() []notice.Notice)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		told := a.listens(t, settings)
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"name":"parser"}`), http.StatusOK, `"shown":false`)
		others := a.joins(t)
		a.automate(t)
		test(t, a, others, told)
	})
}

// Nobody sees a workspace before its person says so, nor after they have taken it
// back, nor once it is deleted.
func TestSharedWork_IsAChoice(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		a.makes(t, "add a parser", store.TaskStatusWaiting)
		others.nothing(t, "without a word of the person")
		a.show(t, "true")
		if w := others.one(t); w.Type != coordinator.FrameWork || w.Workspace != a.ws || w.Name != "parser" || !w.Shown || len(w.Tasks) != 1 {
			t.Errorf("others are sent %+v", w)
		}
		others.nothing(t, "while nothing changes")
		a.show(t, "false")
		if w := others.one(t); w.Shown || w.Workspace != a.ws || len(w.Tasks) != 0 {
			t.Errorf("they are sent %+v", w)
		}
		a.makes(t, "a secret", store.TaskStatusWaiting)
		others.nothing(t, "once it is taken back")
		a.show(t, "true")
		others.one(t)
		wantReply(t, a.do(http.MethodDelete, "/api/workspaces/"+a.ws, ""), http.StatusOK, "")
		if w := others.one(t); w.Shown {
			t.Errorf("they still see %+v", w)
		}
	})
}

// What is taken back while it is read for others does not reach them.
func TestSharedWork_TakenBackMeanwhile(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		before := a.joins(t)
		a.show(t, "true")
		before.one(t)
		before.leave()

		a = a.restart(t)
		open, reading, taken := a.m.OpenStore, make(chan struct{}), make(chan struct{})
		a.m.OpenStore = func(dir string) (*store.Store, error) {
			close(reading)
			<-taken
			return open(dir)
		}
		others := a.joins(t)
		<-reading
		a.show(t, "false")
		close(taken)
		others.nothing(t, "once it is taken back")
	})
}

func TestSharedWork_FollowsTheTasks(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		a.show(t, "true")
		if w := others.one(t); !w.Shown || len(w.Tasks) != 0 {
			t.Errorf("others see %+v", w)
		}
		folder := a.folders(t)[0]
		id := a.makes(t, "add a parser", store.TaskStatusBacklog)
		see := func(status store.TaskStatus, needsPerson bool) coordinator.SharedTask {
			t.Helper()
			w := others.one(t)
			if len(w.Tasks) != 1 || w.Tasks[0].Status != string(status) || w.Tasks[0].NeedsPerson != needsPerson {
				t.Fatalf("others see %+v, want one that is %s", w, status)
			}
			return w.Tasks[0]
		}
		if task := see(store.TaskStatusBacklog, false); task.ID != id.String() || !task.Since.Equal(a.task(t, id).CreatedAt) {
			t.Errorf("they see %+v", task)
		}
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
		if task := see(store.TaskStatusInProgress, false); !task.Since.Equal(*a.task(t, id).StartedAt) {
			t.Errorf("they see %+v", task)
		}
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
		see(store.TaskStatusWaiting, true)
		must(t, a.s.SetPull(t.Context(), id, folder, store.PullRef{ID: "P7", Number: 7, URL: "https://github.com/acme/app/pull/7"}))
		if task := see(store.TaskStatusWaiting, true); !slices.Equal(task.Pulls, []string{"https://github.com/acme/app/pull/7"}) {
			t.Errorf("its pull requests are %v", task.Pulls)
		}

		must(t, a.s.Accept(t.Context(), id, store.Acceptance{By: store.TriggerUser}))
		see(store.TaskStatusCommitting, false)
		must(t, a.s.LandedIn(t.Context(), id, folder, store.LandedCommits{Base: "a1", Tip: "b2"}))
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusDone))
		if task := see(store.TaskStatusDone, false); len(task.Pulls) != 1 {
			t.Errorf("its pull requests are %v", task.Pulls)
		}
		must(t, a.s.SetTaskArchived(t.Context(), id, true))
		others.nothing(t, "when landed work is archived")
		time.Sleep(7 * 24 * time.Hour)
		if w := others.one(t); len(w.Tasks) != 0 {
			t.Errorf("a week later they see %+v", w)
		}
	})
}

// A task says a lot that is for its person alone. Whatever is added to it later must
// not get out either.
func TestSharedWork_LeavesTheRestHere(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		const secret = "Zanzibar"
		folder := a.folders(t)[0]
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
			Prompt: "Tell " + secret + "\nabout it", Criteria: secret, Tags: []string{secret}, CustomPassPatterns: []string{secret},
		})
		must(t, err)
		must(t, a.s.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{folder: "/" + secret}, "task/"+secret))
		must(t, a.s.UpdateTaskResult(t.Context(), task.ID, secret, secret, "end_turn", 1))
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCommitting))
		must(t, a.s.StopLanding(t.Context(), task.ID, store.LandingStop{Problem: store.ProblemRefused, Text: secret}))
		must(t, a.s.SetPull(t.Context(), task.ID, "/"+secret, store.PullRef{ID: secret, Number: 7, URL: "https://example.com/7", Branch: secret}))
		a.show(t, "true")
		text, err := json.Marshal(others.one(t), jsonopt.Write)
		must(t, err)
		if !strings.Contains(string(text), `"title":""`) || strings.Contains(string(text), secret) || strings.Contains(string(text), folder) {
			t.Errorf("others are sent %s", text)
		}
		must(t, a.s.UpdateTaskTitle(t.Context(), task.ID, "Tell them"))
		if w := others.one(t); w.Tasks[0].Title != "Tell them" {
			t.Errorf("the title is %q", w.Tasks[0].Title)
		}
	})
}

// A workspace is there for whoever can read all of its repositories. So all of them go along,
// or none when nobody can be asked about one.
func TestSharedWork_SaysWhoseItIs(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		folder := func(origin string) string {
			dir := testrepo.New(t, "a.txt", "A")
			if origin != "" {
				git(t, dir, "remote", "add", "origin", origin)
			}
			return dir
		}
		has := func(folders ...string) {
			t.Helper()
			list, err := json.Marshal(folders, jsonopt.Write)
			must(t, err)
			wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"folders":`+string(list)+`}`), http.StatusOK, "")
		}
		says := func(when string, want ...string) coordinator.SharedWork {
			t.Helper()
			w := others.one(t)
			if !slices.Equal(w.Repositories, want) {
				t.Errorf("%s, others are told of %v, want %v", when, w.Repositories, want)
			}
			return w
		}
		app, again, secret := folder("git@github.com:acme/app.git"), folder("https://github.com/acme/app"), folder("https://example.com/acme/secret.git")
		a.show(t, "true")
		says("with a folder without a repository")
		has(app, again, secret)
		says("with three folders of two", "example.com/acme/secret", "github.com/acme/app")
		id := a.makes(t, "keep it secret", store.TaskStatusWaiting)
		must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{app: "/srv/app", secret: "/srv/secret"}, "task/1"))
		if frames := others.got(); len(frames) == 0 || len(frames[len(frames)-1].Tasks) != 1 {
			t.Errorf("with work in both, others are sent %+v", frames)
		}

		// Whoever can read the one that is left may not read the other.
		has(app)
		if w := says("without the second", "github.com/acme/app"); len(w.Tasks) != 0 {
			t.Errorf("others see the work in a folder that is not in the workspace any more: %+v", w.Tasks)
		}
		has(app, folder(""))
		says("with a folder that has no address")

		has(app)
		says("without it", "github.com/acme/app")
		git(t, app, "remote", "set-url", "origin", "https://example.com/acme/secret")
		time.Sleep(15 * time.Minute)
		says("a while after the folder got another address", "example.com/acme/secret")
	})
}

// What was said over a connection is gone with it.
func TestSharedWork_IsSaidAgainOverANewConnection(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		a.makes(t, "add a parser", store.TaskStatusBacklog)
		a.show(t, "true")
		others.one(t)
		others.set(func() { others.away = true })
		a.makes(t, "add a printer", store.TaskStatusBacklog)
		// Nobody looks at the workspace for long, and nothing is at work there.
		time.Sleep(2 * constants.BoardIdleTimeout)
		others.nothing(t, "without a connection")
		others.set(func() { others.away = false })
		others.connected <- struct{}{}
		if w := others.one(t); len(w.Tasks) != 2 {
			t.Errorf("others see %+v", w)
		}
	})
}

// A workspace was shown to one organization, and not to the next one that the
// computer joins.
func TestSharedWork_IsForOneOrganization(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		a.show(t, "true")
		others.one(t)
		a.becomes(t, others.of, chessClub)
		wantReply(t, a.do(http.MethodGet, "/api/workspaces", ""), http.StatusOK, `"shown":false`)
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"shown":true}`), http.StatusConflict, `"server_not_joined"`)
		a.becomes(t, others.of)
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"shown":true}`), http.StatusConflict, `"server_not_joined"`)
		a.becomes(t, others.of, others.Team)
		a.makes(t, "add a parser", store.TaskStatusBacklog)
		if w := others.one(t); len(w.Tasks) != 1 {
			t.Errorf("the first one sees %+v", w)
		}
	})
}

// What others see is looked at again each minute. A workspace that closed in between
// would open and close all day.
func TestSharedWork_KeepsTheWorkspaceOpen(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		other := a.in(a.createWorkspace(t, "printer", t.TempDir()))
		other.show(t, "true")
		others.one(t)
		open := func() *store.Store {
			t.Helper()
			for _, w := range a.m.Opened() {
				if w.WorkspaceID == other.ws {
					return w.Store
				}
			}
			t.Fatal("the workspace is closed")
			return nil
		}
		before := open()
		time.Sleep(5 * constants.BoardIdleTimeout)
		if open() != before {
			t.Error("the workspace was closed and opened again")
		}
	})
}

// A shown workspace is there for others also after a restart, when nobody has opened
// it here yet.
func TestSharedWork_IsThereAfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		others := a.joins(t)
		a.makes(t, "add a parser", store.TaskStatusBacklog)
		a.show(t, "true")
		others.one(t)
		others.leave()
		if w := a.restart(t).joins(t).one(t); len(w.Tasks) != 1 {
			t.Errorf("others see %+v", w)
		}
	})
}

// How the organization ships is proposed where it sees the work, and nothing changes
// before the person takes it.
func TestShippingProposals_OfTheOrganization(t *testing.T) {
	shows(t, func(t *testing.T, a *api, others *team) {
		proposals := func(want string) {
			t.Helper()
			wantReply(t, a.do(http.MethodGet, "/shipping/proposals", ""), http.StatusOK, want)
		}
		chooses := func(s string) {
			t.Helper()
			wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"shipping":`+s+`}`), http.StatusOK, `"shipping":`+s)
		}
		const none = `{"proposals":[]}`
		way := shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseTag, Command: "make release V={version}"}
		others.ships = func(context.Context) (shipchoice.Shipping, bool, error) { return way, true, nil }
		proposals(`{"proposals":[],"undecided":true}`) // the organization does not see this workspace
		a.show(t, "true")

		const own = `{"land":"push","check":"make check","release":"none","command":""}`
		chooses(own)
		// The organization names no check, so the one of the workspace stays.
		const taken = `{"land":"pull","check":"make check","release":"tag","command":"make release V={version}"}`
		proposals(`{"proposals":[{"folder":"","name":"","shipping":` + taken + `,"reasons":["organization"]}]}`)
		wantReply(t, a.do(http.MethodGet, "", ""), http.StatusOK, `"shipping":`+own)
		chooses(taken)
		proposals(none)

		way.Land = shipchoice.LandPush
		proposals(`"land":"push","check":"make check"`)
		others.ships = func(context.Context) (shipchoice.Shipping, bool, error) { return shipchoice.Shipping{}, false, nil }
		proposals(none)
		others.ships = func(ctx context.Context) (shipchoice.Shipping, bool, error) {
			<-ctx.Done()
			return shipchoice.Shipping{}, false, ctx.Err()
		}
		asked := time.Now()
		proposals(none)
		if waited := time.Since(asked); waited != 3*time.Second {
			t.Errorf("a person waits %v for a server that does not answer", waited)
		}
	})
}
