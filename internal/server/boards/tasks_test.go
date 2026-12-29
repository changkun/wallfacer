// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

func TestWhatATaskSays(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		first := b.write(b.ada, "First")
		wrote := teamboard.Text{Title: " Second \n one ", Text: " Do it \n", Criteria: " It is done ", Tags: []string{"ui", " ui", "", "api"}, Needs: []string{first, first}}
		k, err := b.Write(ctx, b.bob, b.board, teamboard.NewTask{Text: wrote})
		b.ok(err)
		clean := teamboard.Text{Title: "Second one", Text: "Do it", Criteria: "It is done", Tags: []string{"ui", "api"}, Needs: []string{first}, Files: []teamboard.File{}}
		d := b.task(k.ID)
		if !reflect.DeepEqual(d.Wrote, clean) || d.Title != "Second one" || d.Reporter != b.bob.Person || d.Owner != "" || d.Status != "backlog" || d.Version != 1 || d.Since.IsZero() || !d.LastAt.IsZero() {
			b.Errorf("the task is %+v", d)
		}

		clean.Text = "Do it soon"
		k, err = b.Edit(ctx, b.ada, b.board, k.ID, teamboard.TextChange{Text: clean, Version: 1})
		b.ok(err)
		if k.Version != 2 || k.ChangedBy != b.ada.Person {
			b.Errorf("after the change it is %+v", k)
		}
		clean.Text = "Do it later"
		_, err = b.Edit(ctx, b.bob, b.board, k.ID, teamboard.TextChange{Text: clean, Version: 1})
		b.is(err, boards.ErrMoved)
		clean.Tags = nil
		for version := range int64(3) {
			_, err = b.Edit(ctx, b.ada, b.board, k.ID, teamboard.TextChange{Text: clean, Version: 2 + version})
			b.ok(err)
		}
		b.ok(b.Say(ctx, b.bob, b.board, k.ID, " Why? "))
		// Who goes on with a text has changed it once, and other tags are no other text.
		if got := b.happened(k.ID); got != "bob wrote, ada changed, bob saidWhy?" && got != "bob wrote, ada changed, bob said Why?" {
			b.Errorf("what happened is %q", got)
		}
		if d := b.task(k.ID); d.Wrote.Text != "Do it later" || d.Version != 5 || d.Messages != 1 || d.LastBy != b.bob.Person || d.LastAt.IsZero() {
			b.Errorf("the task is %+v", d)
		}
	})
}

func TestATaskWithoutATitleHasTheNameOfItsText(t *testing.T) {
	each(t, func(b *team) {
		if got := b.task(b.write(b.ada, "**Read** the `config` once. It is read each time.")).Title; got != "Read the config once" {
			b.Errorf("the task is called %q", got)
		}
	})
}

// A clock can say the same for a while. In this test it does not go on.
func TestWhatHappensAtOneMoment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		id := b.write(b.bob, "First")
		text := b.task(id).Wrote
		for version := range int64(20) {
			text.Text = strconv.FormatInt(version, 10)
			_, err := b.Edit(t.Context(), b.ada, b.board, id, teamboard.TextChange{Text: text, Version: 1 + version})
			b.ok(err)
		}
		if got := b.happened(id); got != "bob wrote, ada changed" {
			b.Errorf("what happened is %q", got)
		}
	})
}

func TestWhatATaskCannotSay(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	ctx := t.Context()
	first := b.write(b.ada, "First")
	var needs []string
	for range 51 {
		needs = append(needs, uuid.NewString())
	}
	for name, wrong := range map[string]teamboard.Text{
		"no text":              {Title: "Title", Text: " "},
		"a title without end":  {Title: strings.Repeat("x", 201), Text: "Text"},
		"a text without end":   {Text: strings.Repeat("x", 50_001)},
		"criteria without end": {Text: "Text", Criteria: strings.Repeat("x", 50_001)},
		"a tag without end":    {Text: "Text", Tags: []string{strings.Repeat("x", 51)}},
		"too many tags":        {Text: "Text", Tags: strings.Split("abcdefghijklmnopqrstu", "")},
		"too many needs":       {Text: "Text", Needs: needs},
	} {
		if _, err := b.Write(ctx, b.ada, b.board, teamboard.NewTask{Text: wrong}); !errors.Is(err, boards.ErrText) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := b.Edit(ctx, b.ada, b.board, first, teamboard.TextChange{Text: wrong, Version: 1}); !errors.Is(err, boards.ErrText) {
			t.Errorf("%s, in a change: %v", name, err)
		}
	}
	for _, text := range []string{" ", strings.Repeat("x", 2001)} {
		b.is(b.Say(ctx, b.ada, b.board, first, text), boards.ErrMessage)
	}
	_, err := b.Write(ctx, b.ada, b.board, teamboard.NewTask{Text: teamboard.Text{Text: "Text", Needs: []string{"none"}}})
	b.is(err, boards.ErrInvalid)
	b.is(b.Say(ctx, b.ada, b.board, "none", "What?"), boards.ErrNotFound)
	for range 501 {
		err = b.Say(ctx, b.ada, b.board, first, "Again")
	}
	b.is(err, boards.ErrTooMany)
}

func TestTasksDoNotWaitForEachOther(t *testing.T) {
	each(t, func(b *team) {
		ctx, first := b.Context(), b.write(b.ada, "First")
		needs := func(id string, version int64, needs ...string) error {
			_, err := b.Edit(ctx, b.ada, b.board, id, teamboard.TextChange{Text: teamboard.Text{Text: "Text", Needs: needs}, Version: version})
			return err
		}
		second, third := b.write(b.ada, "Second"), b.write(b.ada, "Third")
		b.ok(needs(second, 1, first))
		b.ok(needs(third, 1, first, second))
		b.is(needs(first, 1, first), boards.ErrCircle)
		b.is(needs(first, 1, third), boards.ErrCircle)

		// Who waited for a task that is withdrawn does not wait any more.
		b.ok(b.Withdraw(ctx, b.ada, b.board, second))
		if d := b.task(third); !slices.Equal(d.Needs, []string{first}) || d.Version != 3 {
			b.Errorf("the third is %+v", d)
		}
	})
}

func TestMove(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		id := map[string]string{"": ""}
		for _, name := range []string{"a", "b", "c", "d"} {
			id[name] = b.write(b.ada, name)
		}
		order := func() string {
			var names []string
			for _, k := range b.look(b.bob, 0).Tasks {
				names = append(names, k.Title)
			}
			return strings.Join(names, "")
		}
		for _, step := range []struct{ move, after, want string }{
			{"d", "", "dabc"}, {"d", "a", "adbc"}, {"a", "c", "dbca"}, {"a", "c", "dbca"}, {"b", "d", "dbca"},
		} {
			b.ok(b.Move(ctx, b.bob, b.board, id[step.move], id[step.after]))
			if got := order(); got != step.want {
				b.Fatalf("%s behind %q makes %s, want %s", step.move, step.after, got, step.want)
			}
		}
		// Between two tasks there is no room without end.
		want := map[bool]string{true: "dbca", false: "dcba"}
		for i := range 50 {
			move := map[bool]string{true: "b", false: "c"}[i%2 == 1]
			b.ok(b.Move(ctx, b.bob, b.board, id[move], id["d"]))
			if got := order(); got != want[i%2 == 1] {
				b.Fatalf("the move %d makes %s", i, got)
			}
		}
		b.is(b.Move(ctx, b.bob, b.board, id["a"], "none"), boards.ErrNoPlace)
		b.is(b.Move(ctx, b.bob, b.board, "none", ""), boards.ErrNotFound)
		b.take(b.bob, id["a"])
		b.ok(b.report(b.bob, id["a"], teamboard.InProgress))
		b.is(b.Move(ctx, b.bob, b.board, id["a"], ""), boards.ErrAtWork)
	})
}

func TestWithdraw(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		ctx := t.Context()
		id, before := b.write(b.bob, "Buy the competitor"), b.look(b.ada, 0).Revision
		b.shows(b.eve, "The app", app, secret)
		b.is(b.Withdraw(ctx, b.eve, b.board, id), boards.ErrNotYours)
		b.take(b.eve, id)
		b.is(b.Withdraw(ctx, b.bob, b.board, id), boards.ErrTaken)
		b.ok(b.own(b.eve, id, teamboard.OwnerChange{Do: teamboard.GiveBack}))
		b.ok(b.Withdraw(ctx, b.bob, b.board, id))
		_, err := b.Task(ctx, b.bob, b.board, id)
		b.is(err, boards.ErrNotFound)

		// Whoever looks at the board hears of it, and of nothing else.
		if v := b.look(b.ada, before); len(v.Tasks) != 1 || !v.Tasks[0].Gone || v.Tasks[0].Title != "" {
			t.Errorf("who looks is told %+v", v.Tasks)
		}
		if v := b.look(b.ada, 0); len(v.Tasks) != 0 {
			t.Errorf("who looks for the first time is told %+v", v.Tasks)
		}
		// A computer that has slept meanwhile still shows it.
		time.Sleep(20 * time.Hour)
		if v := b.look(b.ada, before); len(v.Tasks) != 1 || !v.Tasks[0].Gone {
			t.Errorf("who was away is told %+v", v.Tasks)
		}

		// What a computer has is not withdrawn behind its back.
		id = b.write(b.bob, "Something")
		b.take(b.bob, id)
		b.is(b.Withdraw(ctx, b.bob, b.board, id), boards.ErrAtWork)
	})
}

func TestATaskThatIsOnAComputerAlready(t *testing.T) {
	each(t, func(b *team) {
		ctx, id, began := b.Context(), uuid.NewString(), time.Now().Add(-time.Hour).UTC().Truncate(time.Microsecond)
		n := teamboard.NewTask{
			Text: teamboard.Text{Text: "Something"}, Mine: true, ID: id,
			Standing: &teamboard.Standing{Status: teamboard.Waiting, Since: began, NeedsPerson: true, Pulls: []string{"https://example.com/1", "javascript:alert(1)"}},
		}
		for range 2 { // the second time, the computer did not hear the first answer
			k, err := b.Write(ctx, b.bob, b.board, n)
			b.ok(err)
			if k.ID != id || k.Owner != b.bob.Person || k.Carried != teamboard.Here || k.Status != teamboard.Waiting || !k.Since.Equal(began) || !k.NeedsPerson || !slices.Equal(k.Pulls, []string{"https://example.com/1"}) {
				b.Errorf("the task is %+v", k)
			}
		}
		if tasks := b.look(b.ada, 0).Tasks; len(tasks) != 1 || tasks[0].Carried != teamboard.Nowhere {
			b.Errorf("others see %+v", tasks)
		}
		if tasks := b.look(browser(b.bob), 0).Tasks; tasks[0].Carried != teamboard.Elsewhere {
			b.Errorf("bob sees in a browser %+v", tasks)
		}
		for name, wrong := range map[string]func(*teamboard.NewTask) boards.Caller{
			"the task of somebody else": func(*teamboard.NewTask) boards.Caller { return b.ada },
			"from a browser":            func(n *teamboard.NewTask) boards.Caller { n.ID = uuid.NewString(); return browser(b.bob) },
			"an ID that is none":        func(n *teamboard.NewTask) boards.Caller { n.ID = "1"; return b.bob },
			"that the caller has not":   func(n *teamboard.NewTask) boards.Caller { n.ID, n.Mine = uuid.NewString(), false; return b.bob },
			"without how it stands":     func(n *teamboard.NewTask) boards.Caller { n.ID, n.Standing = uuid.NewString(), nil; return b.bob },
			"in a state that is unknown": func(n *teamboard.NewTask) boards.Caller {
				n.ID, n.Standing = uuid.NewString(), &teamboard.Standing{Status: "odd"}
				return b.bob
			},
		} {
			w := n
			if _, err := b.Write(ctx, wrong(&w), b.board, w); !errors.Is(err, boards.ErrInvalid) {
				b.Errorf("%s: %v", name, err)
			}
		}
	})
}

func TestHowATaskGoes(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		k, err := b.Write(ctx, b.ada, b.board, teamboard.NewTask{Text: teamboard.Text{Text: "Something"}, Ask: b.bob.Person})
		b.ok(err)
		id := k.ID
		if k.Asked != b.bob.Person || k.AskedBy != b.ada.Person || k.Owner != "" {
			b.Errorf("a task that bob was asked to take is %+v", k)
		}
		b.is(b.report(b.bob, id, teamboard.InProgress), boards.ErrNotYours)
		b.ok(b.own(b.bob, id, teamboard.OwnerChange{Do: teamboard.Decline}))
		b.is(b.own(b.bob, id, teamboard.OwnerChange{Do: teamboard.Decline}), boards.ErrNotYours)
		b.ok(b.own(b.ada, id, teamboard.OwnerChange{Do: teamboard.Ask, To: b.bob.Person}))
		b.take(b.bob, id)
		b.take(b.bob, id) // which he has done
		b.is(b.own(b.ada, id, teamboard.OwnerChange{Do: teamboard.Ask, To: b.bob.Person}), boards.ErrTaken)
		if k := b.task(id); k.Owner != b.bob.Person || k.Asked != "" || k.AskedBy != "" {
			b.Errorf("once he has taken it, it is %+v", k)
		}

		b.ok(b.report(b.bob, id, teamboard.InProgress))
		b.is(b.report(browser(b.bob), id, teamboard.Done), boards.ErrNotYours)
		b.is(b.report(b.ada, id, teamboard.Done), boards.ErrNotYours)
		b.is(b.report(b.bob, id, "odd"), boards.ErrInvalid)
		_, err = b.Edit(ctx, b.ada, b.board, id, teamboard.TextChange{Text: teamboard.Text{Text: "Other"}, Version: 1})
		b.is(err, boards.ErrAtWork)
		_, err = b.Edit(ctx, b.bob, b.board, id, teamboard.TextChange{Text: teamboard.Text{Title: "Its title", Text: "Something"}, Version: 1})
		b.ok(err)
		b.ok(b.report(b.bob, id, teamboard.Waiting))
		b.ok(b.report(b.bob, id, teamboard.Done))
		b.is(b.own(b.bob, id, teamboard.OwnerChange{Do: teamboard.GiveBack}), boards.ErrAtWork)
		b.is(b.own(b.ada, id, teamboard.OwnerChange{Do: teamboard.Take, From: b.bob.Person}), boards.ErrAtWork)
		if got, want := b.happened(id), "ada wrote, ada asked bob, bob declined, ada asked bob, bob took, bob started, bob finished"; got != want {
			b.Errorf("what happened is %q, want %q", got, want)
		}
		b.is(b.own(b.ada, id, teamboard.OwnerChange{Do: "steal"}), boards.ErrInvalid)

		// Somebody else tries again, after it was called off.
		b.ok(b.report(b.bob, id, teamboard.Backlog))
		b.ok(b.report(b.bob, id, teamboard.Cancelled))
		if got := b.happened(id); !strings.HasSuffix(got, "bob called_off") {
			b.Errorf("what happened is %q", got)
		}
	})
}

func TestATaskThatIsOverLeavesTheBoard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		id := b.write(b.ada, "Something")
		b.take(b.ada, id)
		on := func(want int) {
			t.Helper()
			b.shows(b.ada, "The app", app, secret)
			if v := b.look(b.ada, 0); len(v.Tasks) != want {
				t.Errorf("there are %d tasks, want %d", len(v.Tasks), want)
			}
		}
		time.Sleep(30 * 24 * time.Hour)
		on(1)
		b.ok(b.report(b.ada, id, teamboard.Done))
		if leaves := b.look(b.ada, 0).Tasks[0].Leaves; !leaves.Equal(time.Now().Add(7 * 24 * time.Hour)) {
			t.Errorf("it leaves the board at %v", leaves)
		}
		time.Sleep(6 * 24 * time.Hour)
		on(1)
		time.Sleep(24 * time.Hour)
		on(0)
		b.ok(b.report(b.ada, id, teamboard.Backlog)) // she goes on with it
		on(1)
		if leaves := b.look(b.ada, 0).Tasks[0].Leaves; !leaves.IsZero() {
			t.Errorf("it leaves the board at %v", leaves)
		}
	})
}

// Work that has begun goes from one to the other with its branch.
func TestWorkIsHandedOver(t *testing.T) {
	each(t, func(b *team) {
		id := b.write(b.ada, "Something")
		b.take(b.bob, id)
		b.ok(b.report(b.bob, id, teamboard.Waiting))
		first, second := strings.Repeat("a", 40), strings.Repeat("b", 40)
		work := []teamboard.Work{
			{Repository: app, Branch: "task/1", Commit: first, Target: "main", Pull: &teamboard.Pull{ID: "p1", Number: 7, URL: "https://example.com/7", Head: first}},
			{Repository: secret, Branch: "task/1", Commit: second, Target: "main"},
		}
		give := teamboard.OwnerChange{Do: teamboard.GiveBack, To: b.ada.Person, Work: work}
		b.is(b.own(b.ada, id, give), boards.ErrNotYours)
		b.is(b.own(browser(b.bob), id, give), boards.ErrElsewhere)
		for name, wrong := range map[string]func(w *teamboard.Work){
			"no commit": func(w *teamboard.Work) { w.Commit = "" }, "a script": func(w *teamboard.Work) { w.Pull = &teamboard.Pull{ID: "p1", Number: 7, URL: "javascript:alert(1)"} },
		} {
			w := slices.Clone(work)
			wrong(&w[0])
			if err := b.own(b.bob, id, teamboard.OwnerChange{Do: teamboard.GiveBack, Work: w}); !errors.Is(err, boards.ErrInvalid) {
				b.Errorf("%s: %v", name, err)
			}
		}
		b.is(b.own(b.bob, id, teamboard.OwnerChange{Do: teamboard.GiveBack, To: b.eve.Person}), boards.ErrCannotSee)
		b.ok(b.own(b.bob, id, give))
		if d := b.task(id); d.Owner != "" || d.Asked != b.ada.Person || d.Status != teamboard.Backlog || !d.HasWork || !reflect.DeepEqual(d.Work, work) {
			b.Errorf("a task that was given back is %+v", d)
		}
		b.take(b.ada, id)
		if d := b.task(id); d.HasWork || !reflect.DeepEqual(d.Work, work) {
			b.Errorf("the new owner finds %+v", d)
		}
		b.ok(b.report(b.ada, id, teamboard.Done))
		if d := b.task(id); len(d.Work) != 0 {
			b.Errorf("when it is done, it still has %+v", d.Work)
		}
	})
}

// The owner of the board can go on with the task of somebody who is away, when they know
// whom they take it from.
func TestATaskIsTakenFromSomebodyWhoIsAway(t *testing.T) {
	each(t, func(b *team) {
		id := b.write(b.ada, "Something")
		b.shows(b.eve, "The app", app, secret)
		b.take(b.bob, id)
		b.ok(b.report(b.bob, id, teamboard.InProgress))
		from := teamboard.OwnerChange{Do: teamboard.Take, From: b.bob.Person}
		b.is(b.own(b.eve, id, from), boards.ErrTaken)
		b.is(b.own(b.ada, id, teamboard.OwnerChange{Do: teamboard.Take}), boards.ErrTaken)
		b.ok(b.own(b.ada, id, from))
		b.is(b.report(b.bob, id, teamboard.Done), boards.ErrNotYours)
		if got := b.happened(id); !strings.HasSuffix(got, "ada took bob") {
			b.Errorf("what happened is %q", got)
		}

		// From somebody who has left, everybody can.
		b.ok(b.own(b.ada, id, teamboard.OwnerChange{Do: teamboard.GiveBack}))
		b.take(b.bob, id)
		b.ok(b.dir.RemoveMember(b.Context(), b.ada.Person, b.slug, b.bob.Person))
		b.ok(b.own(b.eve, id, from))
	})
}

// A person with two computers works on a task on one of them.
func TestOneComputerCarriesATask(t *testing.T) {
	each(t, func(b *team) {
		laptop, desktop := b.bob, b.computer(b.bob.Person)
		b.shows(desktop, "The app", app, secret)
		id := b.write(b.ada, "Something")
		carry := teamboard.OwnerChange{Do: teamboard.Carry}
		b.is(b.own(laptop, id, carry), boards.ErrNotYours)
		b.take(browser(laptop), id)
		b.is(b.own(browser(laptop), id, carry), boards.ErrInvalid)
		b.ok(b.own(desktop, id, carry))
		b.ok(b.own(desktop, id, carry))
		b.is(b.own(laptop, id, carry), boards.ErrElsewhere)
		b.is(b.report(laptop, id, teamboard.Done), boards.ErrNotYours)
		if tasks := b.look(laptop, 0).Tasks; tasks[0].Carried != teamboard.Elsewhere {
			b.Errorf("the laptop sees %+v", tasks)
		}
		b.ok(b.dir.RemoveEdge(b.Context(), b.bob.Person, desktop.Computer))
		b.ok(b.own(laptop, id, carry))
	})
}

// The storage can go away between any two steps. Each time the caller is told that, and
// nothing is half done.
func TestTheStorageGoesAway(t *testing.T) {
	for name, do := range steps {
		t.Run(name, func(t *testing.T) {
			goesAway(t, func(b *team) func() error {
				first, second := b.write(b.ada, "First"), b.write(b.ada, "Second")
				return func() error { return do(b, first, second) }
			})
		})
	}
}
