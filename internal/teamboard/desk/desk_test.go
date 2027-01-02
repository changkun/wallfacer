// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	thiscomputer "latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/teamboard/desk"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A computer has a workspace that shows a board.
type computer struct {
	*desk.Desk
	t     *testing.T
	at    *client.Client
	tasks *store.Store

	joined  bool
	work    []teamboard.Work // of the task that began last
	letGo   []string         // the prompts of the tasks that are somebody else's now
	told    int
	broken  error // why no task can begin here
	begins  func()
	places  map[string]string // the folders of the workspace by their repositories
	keeps   string            // the folder whose specs are only on this computer
	located int               // how often that was asked
	shown   []project.Project // when there was news last
}

func (c *computer) Stands(_ context.Context, t *store.Task) teamboard.Standing {
	stands := teamboard.Standing{Status: teamboard.Status(t.Status), Since: t.CreatedAt, NeedsPerson: t.Status == store.TaskStatusWaiting}
	for _, p := range t.Pulls {
		stands.Pulls = append(stands.Pulls, p.URL)
	}
	return stands
}

func (c *computer) Begin(ctx context.Context, opts store.TaskCreateOptions, work []teamboard.Work) error {
	if c.broken != nil {
		return c.broken
	}
	c.work = work
	if c.begins != nil {
		c.begins()
	}
	_, err := c.tasks.CreateTaskWithOptions(ctx, opts)
	return err
}

func (c *computer) HandOver(ctx context.Context, t *store.Task) ([]teamboard.Work, error) {
	if now, err := c.tasks.GetTask(ctx, t.ID); err != nil || !now.HasLeft() {
		return nil, fmt.Errorf("something can go on with the task: %+v, %w", now, err)
	}
	return c.work, c.broken
}

func (c *computer) LetGo(ctx context.Context, t *store.Task, handedOver bool) error {
	c.letGo = append(c.letGo, t.Prompt)
	if handedOver {
		return c.tasks.DeleteTask(ctx, t.ID, "")
	}
	return nil
}

func (c *computer) Changed() {
	c.told++
	c.shown, _ = c.tasks.Projects().List()
}

func (c *computer) SharesSpecs(folder string) bool { return folder != c.keeps }

func (c *computer) Repositories() map[string]string {
	c.located++
	return c.places
}

// office is a team of Ada and Bob, who see the board "App". Each has a computer.
type office struct {
	*servertest.Team
	t        *testing.T
	ada, bob servertest.Member
	hers     *computer
	his      *computer
}

func newOffice(t *testing.T) *office {
	t.Helper()
	team, ada := servertest.New(t)
	o := &office{Team: team, t: t, ada: ada, bob: team.Add("Bob")}
	hers, his := ada.Computer(), o.bob.Computer()
	board := team.Share("App", hers, his)
	o.hers, o.his = o.computer(board, hers), o.computer(board, his)
	return o
}

func (o *office) computer(board string, of servertest.Computer) *computer {
	o.t.Helper()
	tasks, err := storetest.NewFileStore(o.t, o.t.TempDir())
	if err != nil {
		o.t.Fatal(err)
	}
	o.t.Cleanup(tasks.Close)
	c := &computer{t: o.t, tasks: tasks, joined: true}
	c.at = client.New(func() (joining.Server, string, bool) { return joining.Server(o.URL), of.Token, c.joined }, thiscomputer.New())
	c.Desk = desk.New(board, c.at, tasks, c)
	return c
}

func (c *computer) sync() {
	c.t.Helper()
	if err := c.Sync(c.t.Context(), true); err != nil {
		c.t.Fatal(err)
	}
}

func (c *computer) ok(err error) {
	c.t.Helper()
	if err != nil {
		c.t.Fatal(err)
	}
}

func (c *computer) write(prompt string, opts ...func(*store.TaskCreateOptions)) *store.Task {
	c.t.Helper()
	o := store.TaskCreateOptions{Prompt: prompt}
	for _, opt := range opts {
		opt(&o)
	}
	t, err := c.tasks.CreateTaskWithOptions(c.t.Context(), o)
	c.ok(err)
	return t
}

func (c *computer) stands(id uuid.UUID, status store.TaskStatus) {
	c.t.Helper()
	c.ok(c.tasks.ForceUpdateTaskStatus(c.t.Context(), id, status))
}

// has returns the task here with a prompt.
func (c *computer) has(prompt string) *store.Task {
	c.t.Helper()
	for _, t := range c.tasks.ListTasks(c.t.Context(), true) {
		if t.Prompt == prompt {
			return &t
		}
	}
	c.t.Fatalf("there is no task %q here", prompt)
	return nil
}

func (c *computer) prompts() []string {
	var all []string
	for _, t := range c.tasks.ListTasks(c.t.Context(), true) {
		all = append(all, t.Prompt)
	}
	slices.Sort(all)
	return all
}

// card returns the task with a title on the board as this computer knows it.
func (c *computer) card(title string) teamboard.Task {
	c.t.Helper()
	news, _ := c.News(0)
	i := slices.IndexFunc(news.View.Tasks, func(k teamboard.Task) bool { return k.Title == title })
	if i < 0 {
		c.t.Fatalf("the board has no task %q, only %+v", title, news.View.Tasks)
	}
	return news.View.Tasks[i]
}

func (c *computer) own(k teamboard.Task, change teamboard.OwnerChange) {
	c.t.Helper()
	_, err := c.at.Own(c.t.Context(), c.Board(), k.ID, change)
	c.ok(err)
}

func (c *computer) edit(k teamboard.Task, text string) {
	c.t.Helper()
	_, err := c.at.Edit(c.t.Context(), c.Board(), k.ID, teamboard.TextChange{Text: teamboard.Text{Text: text}, Version: k.Version})
	c.ok(err)
}

func TestTasksHereAreOnTheBoard(t *testing.T) {
	o := newOffice(t)
	first := o.hers.write("First")
	o.hers.write("Second", func(opts *store.TaskCreateOptions) {
		opts.Title, opts.Tags, opts.DependsOn = "The second", []string{"ui"}, []string{first.ID.String()}
	})
	over := o.hers.write("Over")
	o.hers.stands(over.ID, store.TaskStatusDone)
	o.hers.write("Every day", func(opts *store.TaskCreateOptions) { opts.Kind = store.TaskKindRoutine })
	o.hers.write(strings.Repeat("x", teamboard.LongestText+1))
	o.hers.sync()

	o.his.sync()
	news, _ := o.his.News(0)
	if len(news.View.Tasks) != 2 || news.State != desk.Here || news.View.Board.Name != "App" || !news.View.Whole {
		t.Fatalf("Bob sees %+v", news)
	}
	k := o.his.card("The second")
	if k.Owner != o.ada.ID || k.Reporter != o.ada.ID || !slices.Equal(k.Tags, []string{"ui"}) || !slices.Equal(k.Needs, []string{o.his.card("First").ID}) || k.Carried != teamboard.Nowhere {
		t.Errorf("the second is %+v", k)
	}
	if len(o.his.prompts()) != 0 {
		t.Errorf("Bob's computer has taken %v", o.his.prompts())
	}
	if o.his.told == 0 || o.his.Person(o.ada.ID) != "Ada" || o.his.Person("nobody") != "" {
		t.Error("nobody is told that there is a board")
	}

	// It goes on here, and everybody sees it.
	o.hers.ok(o.hers.tasks.SetPull(t.Context(), first.ID, "/app", store.PullRef{URL: "https://example.com/1"}))
	o.hers.stands(first.ID, store.TaskStatusWaiting)
	o.hers.sync()
	o.his.sync()
	if k := o.his.card("First"); k.Status != teamboard.Waiting || !k.NeedsPerson || !slices.Equal(k.Pulls, []string{"https://example.com/1"}) {
		t.Errorf("the first is %+v", k)
	}
	// Once nothing has changed, nothing is asked.
	o.Down(true)
	if err := o.hers.Sync(t.Context(), false); err != nil {
		t.Errorf("nothing has changed, and the server is asked: %v", err)
	}
}

func TestATaskThatIsMineIsHere(t *testing.T) {
	o := newOffice(t)
	ctx := t.Context()
	need, err := o.hers.at.Write(ctx, o.hers.Board(), teamboard.NewTask{Text: teamboard.Text{Text: "Need"}})
	o.hers.ok(err)
	_, err = o.hers.at.Write(ctx, o.hers.Board(), teamboard.NewTask{Ask: o.bob.ID, Text: teamboard.Text{Title: "Task", Text: "Work", Criteria: "It works", Tags: []string{"ui"}, Needs: []string{need.ID}}})
	o.hers.ok(err)
	o.his.sync()
	k := o.his.card("Task")
	if k.Asked != o.bob.ID || len(o.his.prompts()) != 0 {
		t.Fatalf("Bob was asked, and has %v of %+v", o.his.prompts(), k)
	}

	// He takes it in a browser, where no computer is.
	if status := o.bob.Ask(http.MethodPost, "/boards/"+o.his.Board()+"/tasks/"+k.ID+"/owner", teamboard.OwnerChange{Do: teamboard.Take}, nil); status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	o.his.sync()
	mine := o.his.has("Work")
	if mine.ID.String() != k.ID || mine.Title != "Task" || mine.Criteria != "It works" || !slices.Equal(mine.Tags, []string{"ui"}) || len(mine.DependsOn) != 0 {
		t.Errorf("his task is %+v", mine)
	}
	if o.his.card("Task").Carried != teamboard.Here {
		t.Errorf("the card is %+v", o.his.card("Task"))
	}
	if !o.his.WaitsForOthers(mine) {
		t.Error("it does not wait for the task that nobody has done")
	}
	if fresh := desk.New(o.his.Board(), o.his.at, o.his.tasks, o.his); !fresh.WaitsForOthers(mine) {
		t.Error("it does not wait while nothing is known of the task before it")
	}
	o.his.own(need, teamboard.OwnerChange{Do: teamboard.Take})
	o.his.sync()
	o.his.stands(o.his.has("Need").ID, store.TaskStatusDone)
	o.his.sync()
	if o.his.WaitsForOthers(o.his.has("Work")) || o.his.WaitsForOthers(o.his.has("Need")) {
		t.Error("it waits for a task that is done")
	}

	// Another computer of his leaves it alone, and so does one that begins anew.
	second := o.computer(o.his.Board(), o.bob.Computer())
	second.sync()
	if len(second.prompts()) != 0 || second.card("Task").Carried != teamboard.Elsewhere {
		t.Errorf("his other computer has %v", second.prompts())
	}
}

func TestATextHasOneLastWord(t *testing.T) {
	o := newOffice(t)
	ctx := t.Context()
	mine := o.hers.write("One")
	o.hers.sync()
	o.his.sync()

	// Changed there.
	o.his.edit(o.his.card("One"), "Two")
	o.hers.sync()
	if got := o.hers.has("Two"); got.ID != mine.ID || got.Shared.ChangedBy != o.bob.ID {
		t.Errorf("the task is %+v", got.Shared)
	}
	o.hers.ok(o.hers.tasks.TextSeen(ctx, mine.ID))

	// Changed here.
	set := func(prompt string) {
		t.Helper()
		o.hers.ok(o.hers.tasks.EditTask(ctx, mine.ID, store.TaskEdit{Prompt: &prompt}))
	}
	set("Three")
	if err := o.hers.Sync(ctx, false); err != nil {
		t.Fatal(err)
	}
	o.his.sync()
	if k := o.his.card("Three"); k.ChangedBy != o.ada.ID || o.hers.has("Three").Shared.ChangedBy != "" {
		t.Errorf("the card is %+v", k)
	}

	// Changed by herself, somewhere else.
	o.hers.edit(o.hers.card("Three"), "Four")
	o.hers.sync()
	if got := o.hers.has("Four"); got.Shared.ChangedBy != "" {
		t.Error("she has to look at what she wrote herself")
	}

	// Changed on both sides: that of the board counts, and hers is not lost.
	o.his.sync()
	o.his.edit(o.his.card("Four"), "Five")
	set("Mine")
	o.hers.sync()
	if got := o.hers.has("Five"); got.Shared.ChangedBy != o.bob.ID {
		t.Errorf("the task is %+v", got.Shared)
	}
	events, err := o.hers.tasks.GetEvents(ctx, mine.ID)
	o.hers.ok(err)
	if !slices.ContainsFunc(events, func(e store.TaskEvent) bool { return strings.Contains(string(e.Data), "Mine") }) {
		t.Errorf("what she wrote is lost: %+v", events)
	}
	o.his.sync()
	o.his.card("Five")
}

func TestWhatIsSaidIsOnTheTask(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work")
	o.hers.sync()
	k := o.hers.card("Work")
	for _, say := range []struct {
		who  *computer
		what string
	}{{o.his, "How far is it?"}, {o.hers, "Nearly there"}, {o.his, "Good"}} {
		o.hers.ok(say.who.at.Say(t.Context(), say.who.Board(), k.ID, say.what))
	}
	o.hers.sync()
	o.hers.sync()
	said := o.hers.has("Work").Remarks
	if len(said) != 3 || said[0].Text != "How far is it?" || said[0].Name != "Bob" || said[0].Person != o.bob.ID || said[0].Unread || said[1].Person != "" || !said[2].Unread || said[0].Sent.After(said[1].Sent) {
		t.Errorf("the task %s has %+v", mine.ID, said)
	}
}

func TestATaskOfSomebodyElseIsLetGo(t *testing.T) {
	o := newOffice(t)
	ctx := t.Context()
	for _, prompt := range []string{"Away", "Back"} {
		o.hers.write(prompt)
	}
	o.hers.sync()
	o.his.sync()

	// She gives one back on the page of the server for another computer, as this one was away.
	o.hers.own(o.hers.card("Back"), teamboard.OwnerChange{Do: teamboard.GiveBack, Work: []teamboard.Work{{Repository: "example.com/acme/app", Branch: "task/1", Commit: strings.Repeat("c", 40), Target: "main"}}})
	o.hers.sync()
	if back := o.hers.has("Back"); !back.HasLeft() || !slices.Equal(o.hers.letGo, []string{"Back"}) {
		t.Errorf("she has let go of %v", o.hers.letGo)
	}
	o.his.sync()
	o.his.own(o.his.card("Back"), teamboard.OwnerChange{Do: teamboard.Take})
	o.his.sync()
	if len(o.his.work) != 1 || o.his.work[0].Branch != "task/1" {
		t.Errorf("Bob goes on with %+v", o.his.work)
	}

	// It comes back to her. What was left here before stays as it is, beside it.
	o.his.own(o.his.card("Back"), teamboard.OwnerChange{Do: teamboard.GiveBack})
	o.his.sync()
	o.hers.own(o.hers.card("Back"), teamboard.OwnerChange{Do: teamboard.Take})
	o.hers.sync()
	if got := o.hers.prompts(); !slices.Equal(got, []string{"Away", "Back", "Back"}) {
		t.Errorf("she has %v", got)
	}
	if o.hers.card("Back").Carried != teamboard.Here {
		t.Errorf("the card is %+v", o.hers.card("Back"))
	}

	// Without her in the team, it is anybody's.
	o.Remove(o.bob)
	if err := o.his.Sync(ctx, true); err == nil {
		t.Error("Bob has left, and his computer still sees the board")
	}
	if news, _ := o.his.News(0); news.State != desk.Left || len(news.View.Tasks) != 0 {
		t.Errorf("it shows %+v", news)
	}
}

// She hands a task over with what was done here, and it is not here any more.
func TestATaskIsHandedOver(t *testing.T) {
	o := newOffice(t)
	ctx := t.Context()
	first := o.hers.write("Work")
	o.hers.write("After it", func(opts *store.TaskCreateOptions) { opts.DependsOn = []string{first.ID.String()} })
	o.hers.sync()
	id := o.hers.card("Work").ID
	o.hers.work = []teamboard.Work{{Repository: "example.com/acme/app", Branch: "task/1", Commit: strings.Repeat("c", 40), Target: "main"}}

	o.hers.broken = errors.New("the remote does not answer")
	if err := o.hers.GiveBack(ctx, id, o.bob.ID); !errors.Is(err, o.hers.broken) || o.hers.has("Work").HasLeft() {
		t.Errorf("err = %v, and the task has left: %v", err, o.hers.has("Work").HasLeft())
	}
	o.hers.broken = nil
	if err := o.hers.GiveBack(ctx, id, "nobody"); !client.IsRefused(err, "person_cannot_see_board") || o.hers.has("Work").HasLeft() {
		t.Errorf("err = %v, and the task has left: %v", err, o.hers.has("Work").HasLeft())
	}
	o.hers.ok(o.hers.GiveBack(ctx, id, o.bob.ID))
	// The sides are compared once more before the server is asked for news.
	o.hers.ok(o.hers.Sync(ctx, false))
	if got := o.hers.prompts(); !slices.Equal(got, []string{"After it"}) {
		t.Errorf("before there is news, she has %v", got)
	}
	o.hers.sync()
	if got := o.hers.prompts(); !slices.Equal(got, []string{"After it"}) {
		t.Errorf("she still has %v", got)
	}
	// What waited for it still does.
	if after := o.hers.has("After it"); !o.hers.WaitsForOthers(after) || len(after.DependsOn) != 0 || !slices.Equal(o.hers.card("After it").Needs, []string{id}) {
		t.Errorf("the next task is %+v, with the card %+v", after, o.hers.card("After it"))
	}
	o.his.sync()
	if k := o.his.card("Work"); k.Asked != o.bob.ID || k.Owner != "" || !k.HasWork {
		t.Errorf("the card is %+v", k)
	}
	o.his.own(o.his.card("Work"), teamboard.OwnerChange{Do: teamboard.Take})
	o.his.sync()
	if len(o.his.work) != 1 || o.his.work[0].Branch != "task/1" {
		t.Errorf("Bob goes on with %+v", o.his.work)
	}
	// One that has not begun here has nothing to hand over.
	k, err := o.hers.at.Write(ctx, o.hers.Board(), teamboard.NewTask{Text: teamboard.Text{Text: "Later"}, Mine: true})
	o.hers.ok(err)
	o.hers.ok(o.hers.GiveBack(ctx, k.ID, ""))
	o.hers.sync()
	if k := o.hers.card("Later"); k.Owner != "" || k.Asked != "" {
		t.Errorf("the card is %+v", k)
	}
}

// Somebody else had a task for a while and has done nothing. She goes on where she was.
func TestATaskComesBack(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work")
	o.hers.sync()
	o.hers.own(o.hers.card("Work"), teamboard.OwnerChange{Do: teamboard.GiveBack})
	o.hers.sync()
	if !o.hers.has("Work").HasLeft() {
		t.Fatal("it is still hers")
	}
	k := o.hers.card("Work")
	o.hers.edit(k, "More work")
	o.hers.own(k, teamboard.OwnerChange{Do: teamboard.Take})
	o.hers.sync()
	if got := o.hers.has("More work"); got.ID != mine.ID || got.HasLeft() || len(o.hers.prompts()) != 1 {
		t.Errorf("she goes on with %+v", got)
	}
}

func TestATaskThatIsDeletedHereIsCalledOff(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work")
	o.hers.sync()
	o.hers.ok(o.hers.tasks.DeleteTask(t.Context(), mine.ID, ""))
	o.hers.sync()
	o.his.sync()
	if k := o.his.card("Work"); k.Status != teamboard.Cancelled {
		t.Errorf("the card is %+v", k)
	}
	o.hers.ok(o.hers.tasks.RestoreTask(t.Context(), mine.ID))
	o.hers.sync()
	o.his.sync()
	if k := o.his.card("Work"); k.Status != teamboard.Backlog {
		t.Errorf("the card is %+v", k)
	}
}

func TestTheOrderIsThatOfTheBoard(t *testing.T) {
	o := newOffice(t)
	for _, prompt := range []string{"c", "b", "a"} { // each on top of the one before
		o.hers.write(prompt)
	}
	o.hers.sync()
	order := func() (got string) {
		tasks := o.hers.tasks.ListTasksByStatus(t.Context(), store.TaskStatusBacklog)
		for _, k := range tasks {
			got += k.Prompt
		}
		return got
	}
	if got := order(); got != "abc" {
		t.Errorf("the order is %s", got)
	}
	o.his.sync()
	path := fmt.Sprintf("/boards/%s/tasks/%s/move", o.his.Board(), o.his.card("c").ID)
	if status := o.bob.Ask(http.MethodPost, path, teamboard.Place{}, nil); status >= http.StatusBadRequest {
		t.Fatalf("status = %d", status)
	}
	o.hers.sync()
	if got := order(); got != "cab" {
		t.Errorf("the order is %s", got)
	}
}

func TestWithoutTheServerWorkGoesOn(t *testing.T) {
	o := newOffice(t)
	ctx := t.Context()
	first := o.hers.write("First")
	o.hers.sync()
	_, seen := o.hers.News(0)

	o.Down(true)
	if err := o.hers.Sync(ctx, true); err == nil {
		t.Fatal("the server is away, and it is no error")
	}
	if news, _ := o.hers.News(seen); news.State != desk.Away || news.View.Whole || len(news.View.Tasks) != 0 || news.View.Board.Name != "App" {
		t.Errorf("the page is told %+v", news)
	}
	o.hers.card("First") // is what the server said last
	o.hers.stands(first.ID, store.TaskStatusDone)
	o.hers.write("Second")
	if err := o.hers.Sync(ctx, false); err != nil {
		t.Errorf("a change here asks a server that is away: %v", err)
	}

	o.Down(false)
	o.hers.sync()
	o.his.sync()
	if o.his.card("First").Status != teamboard.Done || o.his.card("Second").Owner != o.ada.ID {
		t.Error("what was done meanwhile is not on the board")
	}
}

func TestABoardThatIsGoneShowsNothing(t *testing.T) {
	o := newOffice(t)
	stranger := o.computer("0190a7f0-0000-7000-8000-000000000001", o.bob.Computer())
	if err := stranger.Sync(t.Context(), true); err == nil {
		t.Error("there is no such board")
	}
	if news, _ := stranger.News(0); news.State != desk.Asking {
		t.Errorf("before the keys are shown, the state is %s", news.State)
	}
	stranger.Prove(time.Now())
	if err := stranger.Sync(t.Context(), true); err == nil {
		t.Error("there is no such board")
	}
	if news, _ := stranger.News(0); news.State != desk.Gone {
		t.Errorf("the state is %s", news.State)
	}

	mine := o.hers.write("Work")
	o.hers.sync()
	_, seen := o.hers.News(0)
	o.hers.joined = false
	if err := o.hers.Sync(t.Context(), true); !errors.Is(err, client.ErrNoServer) {
		t.Errorf("err = %v", err)
	}
	if news, _ := o.hers.News(seen); news.State != desk.Left || !news.View.Whole || len(news.View.Tasks) != 0 || news.View.Board.Name != "App" {
		t.Errorf("the page is told %+v", news)
	}
	told := o.hers.told
	if err := o.hers.Sync(t.Context(), true); err == nil || o.hers.told != told {
		t.Error("the same is told twice")
	}
	if got := o.hers.has("Work"); got.ID != mine.ID || got.HasLeft() {
		t.Error("the tasks here do not stay as they are")
	}
}

// A task with which something is wrong stops no other one, and is tried again the next time
// that the server is asked.
func TestOneTaskHoldsUpNoOther(t *testing.T) {
	o := newOffice(t)
	for _, text := range []string{"One", "Two"} {
		k, err := o.his.at.Write(t.Context(), o.his.Board(), teamboard.NewTask{Text: teamboard.Text{Text: text}})
		o.his.ok(err)
		o.his.own(k, teamboard.OwnerChange{Do: teamboard.Take})
	}
	o.his.broken = errors.New("the branch cannot be fetched")
	o.his.write("Mine")
	o.his.sync()
	o.his.card("Mine")
	o.his.broken = nil
	o.his.sync()
	if got := o.his.prompts(); !slices.Equal(got, []string{"Mine", "One", "Two"}) {
		t.Errorf("his computer has %v", got)
	}
}

// The server can go in the middle of it. Then no other task is tried, each of which would
// wait for an answer.
func TestTheServerGoesMeanwhile(t *testing.T) {
	o := newOffice(t)
	for _, text := range []string{"One", "Two"} {
		k, err := o.his.at.Write(t.Context(), o.his.Board(), teamboard.NewTask{Text: teamboard.Text{Text: text}})
		o.his.ok(err)
		if status := o.bob.Ask(http.MethodPost, "/boards/"+o.his.Board()+"/tasks/"+k.ID+"/owner", teamboard.OwnerChange{Do: teamboard.Take}, nil); status != http.StatusOK {
			t.Fatalf("status = %d", status)
		}
	}
	o.his.begins = func() { o.Down(true) }
	if err := o.his.Sync(t.Context(), true); err == nil {
		t.Error("the server is away, and it is no error")
	}
	if news, _ := o.his.News(0); news.State != desk.Away || len(o.his.prompts()) != 1 {
		t.Errorf("the state is %s, with %v here", news.State, o.his.prompts())
	}
	o.his.begins = nil
	o.Down(false)
	o.his.sync()
	if got := o.his.prompts(); !slices.Equal(got, []string{"One", "Two"}) {
		t.Errorf("his computer has %v", got)
	}
}

// What cannot be stored here is not lost: it is on the board, and is tried again.
func TestTheDiskIsFull(t *testing.T) {
	o := newOffice(t)
	o.hers.write("Work")
	o.hers.sync()
	o.his.sync()
	o.hers.tasks.Close()
	o.his.edit(o.his.card("Work"), "Other work")
	o.hers.ok(o.his.at.Say(t.Context(), o.his.Board(), o.his.card("Work").ID, "Hello"))
	o.hers.sync()
	o.hers.card("Other work")
}

func TestATaskOfAnotherBoardIsNewOnThisOne(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work")
	o.hers.sync()
	c := o.ada.Computer()
	other := desk.New(o.Share("Other", c), client.New(func() (joining.Server, string, bool) { return joining.Server(o.URL), c.Token, true }, thiscomputer.New()), o.hers.tasks, o.hers)
	if err := other.Sync(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if got := o.hers.has("Work"); got.ID != mine.ID || !got.IsOn(other.Board()) || got.Shared.ID == mine.ID.String() {
		t.Errorf("the task is %+v", got.Shared)
	}
	if other.WaitsForOthers(o.hers.has("Work")) {
		t.Error("it waits for nothing")
	}
}

// The board can have forgotten a task, such as after its server was set back to yesterday.
func TestATaskThatTheBoardDoesNotKnow(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work")
	over := o.hers.write("Over")
	for _, k := range []*store.Task{mine, over} {
		o.hers.ok(o.hers.tasks.SetShared(t.Context(), k.ID, &store.Shared{Board: o.hers.Board(), ID: k.ID.String()}))
	}
	o.hers.stands(over.ID, store.TaskStatusDone)
	o.hers.sync()
	if !o.hers.has("Work").HasLeft() || o.hers.has("Over").HasLeft() {
		t.Error("only the task that is not over can be lost")
	}
}

// A person who leaves the board keeps their tasks, and the team has them back.
func TestLeave(t *testing.T) {
	o := newOffice(t)
	open, over := o.his.write("Work"), o.his.write("Over")
	o.his.sync()
	o.his.stands(over.ID, store.TaskStatusDone)
	o.his.sync()
	o.Down(true)
	if err := o.his.Leave(t.Context()); err == nil || !o.his.has("Work").IsOn(o.his.Board()) {
		t.Errorf("the server is away, and it is %v", err)
	}
	o.Down(false)
	o.his.ok(o.his.Leave(t.Context()))
	o.his.write("Later")
	o.his.sync() // which does nothing any more
	for _, id := range []uuid.UUID{open.ID, over.ID} {
		if now, err := o.his.tasks.GetTask(t.Context(), id); err != nil || now.Shared != nil {
			t.Errorf("the task here is tied to %+v, %v", now, err)
		}
	}
	o.hers.sync()
	if news, _ := o.hers.News(0); len(news.View.Tasks) != 2 {
		t.Errorf("the board has %+v", news.View.Tasks)
	}
	if work, done := o.hers.card("Work"), o.hers.card("Over"); work.Owner != "" || done.Owner != o.bob.ID {
		t.Errorf("the board has %+v and %+v", work, done)
	}
}

// There is nobody to tell about a board that is gone, or at a server that is.
func TestLeaveABoardThatIsGone(t *testing.T) {
	for name, goes := range map[string]func(o *office){
		"taken down": func(o *office) { o.hers.ok(o.hers.at.TakeDown(t.Context(), o.hers.Board(), nil)) },
		"no server":  func(o *office) { o.his.joined = false },
		"no member":  func(o *office) { o.Remove(o.bob) },
	} {
		for _, heard := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, heard %v", name, heard), func(t *testing.T) {
				o := newOffice(t)
				o.his.write("Work")
				o.his.Prove(time.Now())
				o.his.sync()
				goes(o)
				if heard {
					_ = o.his.Sync(t.Context(), true) // it fails, which is what this is about
				}
				o.his.ok(o.his.Leave(t.Context()))
				if o.his.has("Work").Shared != nil {
					t.Error("the task is still tied to the board")
				}
			})
		}
	}
}

func TestMoveAndSay(t *testing.T) {
	o := newOffice(t)
	o.hers.write("One")
	o.hers.write("Two")
	o.hers.sync()
	first, last := o.hers.card("One"), o.hers.card("Two")
	a, b := o.hers.has("One"), o.hers.has("Two")
	if first.Position > last.Position {
		first, last, a, b = last, first, b, a
	}
	o.hers.ok(o.hers.Move(t.Context(), a, b))
	o.hers.sync()
	if o.hers.card(first.Title).Position <= o.hers.card(last.Title).Position {
		t.Error("the first is not behind the other")
	}
	o.hers.ok(o.hers.Move(t.Context(), o.hers.has(first.Title), nil))
	o.hers.sync()
	if o.hers.card(first.Title).Position >= o.hers.card(last.Title).Position {
		t.Error("it is not the first again")
	}
	o.hers.ok(o.hers.Say(t.Context(), o.hers.has("One"), "Hello"))
	o.hers.sync()
	if said := o.hers.has("One").Remarks; len(said) != 1 || said[0].Text != "Hello" {
		t.Errorf("on the task is %+v", said)
	}
}

// servesFrom returns the address at which do answers during the test.
func servesFrom(t *testing.T, do http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(do)
	t.Cleanup(server.Close)
	return server.URL
}

// sees has the computer look at a board that is what view says, whatever happens to it, and
// returns what else the server was asked.
func (c *computer) sees(view func() teamboard.View) (*desk.Desk, func() []string) {
	c.t.Helper()
	var mu sync.Mutex
	var asked []string
	address := servesFrom(c.t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != http.MethodGet {
			asked = append(asked, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/edge/boards/board"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.MarshalWrite(w, view(), jsonopt.Write)
	})
	at := client.New(func() (joining.Server, string, bool) { return joining.Server(address), "token", true }, thiscomputer.New())
	return desk.New("board", at, c.tasks, c), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// She goes on with a task that was over for so long that the board does not show it any more.
// Its files have left the board with it.
func TestATaskThatWasOverLongAgoGoesOn(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work", with(o.hers.file("a.txt", "one")))
	id := mine.ID.String()
	file := mine.Files[0].ID.String()
	o.hers.ok(o.hers.tasks.SetShared(t.Context(), mine.ID, &store.Shared{Board: "board", ID: id, Version: 1, Files: map[string]bool{file: true}}))
	card := teamboard.Task{ID: id, Title: "Work", Owner: "ada", Carried: teamboard.Here, Version: 1, Status: teamboard.Done, Leaves: time.Now().Add(-time.Second)}
	revision := int64(2)
	d, asked := o.hers.sees(func() teamboard.View {
		return teamboard.View{Revision: revision, Whole: true, You: "ada", Tasks: []teamboard.Task{card}}
	})

	o.hers.stands(mine.ID, store.TaskStatusDone)
	o.hers.ok(d.Sync(t.Context(), true))
	if got := asked(); len(got) > 0 {
		t.Errorf("the server is asked for %v about a task that is over", got)
	}
	o.hers.stands(mine.ID, store.TaskStatusWaiting)
	o.hers.ok(d.Sync(t.Context(), true))
	if got := asked(); !slices.Contains(got, "PUT /tasks/"+id+"/status") {
		t.Errorf("the server is asked for %v", got)
	}
	card.Status, card.Leaves, revision = teamboard.Waiting, time.Time{}, 3
	o.hers.ok(d.Sync(t.Context(), true))
	if got := asked(); !slices.Contains(got, "POST /files") {
		t.Errorf("the server is asked for %v", got)
	}
}

// Nobody tells a computer that runs for weeks when a task that is over leaves the board.
func TestATaskThatWasOverLongAgoIsNotShown(t *testing.T) {
	o := newOffice(t)
	d, _ := o.hers.sees(func() teamboard.View {
		return teamboard.View{Revision: 2, Whole: true, Tasks: []teamboard.Task{
			{ID: "old", Status: teamboard.Done, Leaves: time.Now().Add(-time.Second)},
			{ID: "new", Status: teamboard.Done, Leaves: time.Now().Add(time.Hour)},
			{ID: "open"},
		}}
	})
	o.hers.ok(d.Sync(t.Context(), true))
	news, _ := d.News(0)
	var shown []string
	for _, k := range news.View.Tasks {
		shown = append(shown, k.ID)
	}
	if !slices.Equal(shown, []string{"new", "open"}) {
		t.Errorf("the board shows %v", shown)
	}
}
