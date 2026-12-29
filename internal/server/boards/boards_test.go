// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// The repositories of the tests, and their keys.
const (
	app    = "example.com/acme/app"
	secret = "example.com/acme/secret"
)

var keys = map[string]string{app: "key of app", secret: "key of secret"}

// A team is an organization with a board of the two repositories that Ada has shared, which
// Bob sees too. Eve belongs to the organization and cannot read one of them.
type team struct {
	*testing.T
	*boards.Boards
	dir           *directory.Directory
	slug          string
	ada, bob, eve boards.Caller
	board         string
}

// each runs a test against both stores: they are the same boards to a caller.
func each(t *testing.T, test func(*team)) {
	t.Run("memory", func(t *testing.T) { test(newTeam(t, tables.NewMemory())) })
	t.Run("postgres", func(t *testing.T) {
		address := postgrestest.URL(t)
		db, err := postgres.New(t.Context(), postgrestest.Pooled(t, address), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		test(newTeam(t, pgtables.New(db.Pool())))
	})
}

func newTeam(t *testing.T, store tables.Store) *team {
	ctx := t.Context()
	dir := directory.New(store)
	b := &team{T: t, dir: dir, Boards: boards.New(store, dir), board: uuid.NewString()}
	ada := b.arrives("ada")
	o, err := dir.CreateOrganization(ctx, ada, "Acme")
	b.ok(err)
	b.slug = o.Slug
	b.ada = b.computer(ada)
	b.bob, b.eve = b.joins("bob"), b.joins("eve")
	b.ok(b.Share(ctx, b.ada, teamboard.NewBoard{ID: b.board, Name: " The  app ", Keys: keys}))
	b.shows(b.bob, "The app", app, secret)
	b.shows(b.eve, "", app)
	return b
}

// arrives signs somebody in, and returns their ID.
func (b *team) arrives(name string) string {
	b.Helper()
	session, err := b.dir.SignIn(b.Context(), "company", signin.Identity{Issuer: "https://company.example.com", Subject: name, Name: name})
	b.ok(err)
	p, err := b.dir.Session(b.Context(), session)
	b.ok(err)
	return p.ID
}

// joins makes somebody new a member of the organization, with a computer.
func (b *team) joins(name string) boards.Caller {
	b.Helper()
	_, link, err := b.dir.Invite(b.Context(), b.ada.Person, b.slug)
	b.ok(err)
	id := b.arrives(name)
	_, err = b.dir.Accept(b.Context(), id, link)
	b.ok(err)
	return b.computer(id)
}

func (b *team) ok(err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
}

func (b *team) is(err, want error) {
	b.Helper()
	if !errors.Is(err, want) {
		b.Fatalf("err = %v, want %v", err, want)
	}
}

// computer joins another one of a person to the organization.
func (b *team) computer(person string) boards.Caller {
	b.Helper()
	ctx := b.Context()
	code, wait, err := b.dir.AskToJoin(ctx, "studio")
	b.ok(err)
	b.ok(b.dir.Confirm(ctx, person, b.slug, code))
	token, _, err := b.dir.FetchToken(ctx, wait)
	b.ok(err)
	e, err := b.dir.Edge(ctx, token)
	b.ok(err)
	return boards.Caller{Org: e.Org.ID, Person: person, Computer: e.ID}
}

// browser is the person of a computer in a browser.
func browser(c boards.Caller) boards.Caller { c.Computer = ""; return c }

// shows has a computer say which repositories its person can read, with their keys, and
// checks the names of the boards that they see then.
func (b *team) shows(c boards.Caller, want string, can ...string) {
	b.Helper()
	found := teamboard.Found{Keys: map[string]map[string]string{}}
	for _, r := range can {
		found.Keys[r] = map[string]string{b.board: keys[r]}
	}
	b.found(c, want, found)
}

func (b *team) found(c boards.Caller, want string, found teamboard.Found) {
	b.Helper()
	list, err := b.Show(b.Context(), c, found)
	b.ok(err)
	b.named(list, want)
}

func (b *team) sees(c boards.Caller, want string) {
	b.Helper()
	list, err := b.List(b.Context(), c)
	b.ok(err)
	b.named(list, want)
	_, err = b.Look(b.Context(), c, b.board, 0)
	if want == "" {
		b.is(err, boards.ErrNotFound)
	} else {
		b.ok(err)
	}
}

func (b *team) named(list []teamboard.Board, want string) {
	b.Helper()
	var names []string
	for _, at := range list {
		names = append(names, at.Name)
	}
	if got := strings.Join(names, ", "); got != want {
		b.Fatalf("the boards are %q, want %q", got, want)
	}
}

func (b *team) look(c boards.Caller, after int64) teamboard.View {
	b.Helper()
	v, err := b.Look(b.Context(), c, b.board, after)
	b.ok(err)
	return v
}

// write puts a task on the board that nobody owns.
func (b *team) write(c boards.Caller, text string) string {
	b.Helper()
	k, err := b.Write(b.Context(), c, b.board, teamboard.NewTask{Text: teamboard.Text{Text: text}})
	b.ok(err)
	return k.ID
}

func (b *team) task(id string) teamboard.Detail {
	b.Helper()
	d, err := b.Task(b.Context(), b.ada, b.board, id)
	b.ok(err)
	return d
}

func (b *team) own(c boards.Caller, id string, change teamboard.OwnerChange) error {
	b.Helper()
	_, err := b.Own(b.Context(), c, b.board, id, change)
	return err
}

func (b *team) take(c boards.Caller, id string) {
	b.Helper()
	b.ok(b.own(c, id, teamboard.OwnerChange{Do: teamboard.Take}))
}

func (b *team) report(c boards.Caller, id string, status teamboard.Status) error {
	b.Helper()
	return b.Report(b.Context(), c, b.board, id, teamboard.Standing{Status: status, Since: time.Now()})
}

// happened is what the history of a task says, such as "ada asked bob".
func (b *team) happened(id string) string {
	b.Helper()
	names := map[string]string{b.ada.Person: "ada", b.bob.Person: "bob", b.eve.Person: "eve"}
	var all []string
	for _, e := range b.task(id).Entries {
		all = append(all, strings.TrimSpace(names[e.Person]+" "+string(e.What)+" "+names[e.Other]+e.Text))
	}
	return strings.Join(all, ", ")
}

func TestABoardIsForWhoShowsAllOfItsKeys(t *testing.T) {
	each(t, func(b *team) {
		b.sees(b.ada, "The app")
		b.sees(b.bob, "The app")
		b.sees(browser(b.bob), "The app")
		b.sees(b.eve, "")

		wrong := func(key string) teamboard.Found {
			return teamboard.Found{Keys: map[string]map[string]string{app: {b.board: keys[app]}, secret: {b.board: key}}}
		}
		b.found(b.eve, "", wrong("key of app"))
		b.found(b.eve, "", wrong(""))
		b.found(b.eve, "", teamboard.Found{Keys: map[string]map[string]string{app: {b.board: keys[app]}, secret: {"another": keys[secret]}}})
		b.sees(b.eve, "")

		// The same person in another organization is somebody else.
		o, err := b.dir.CreateOrganization(b.Context(), b.bob.Person, "Band")
		b.ok(err)
		b.sees(boards.Caller{Org: o.ID, Person: b.bob.Person}, "")

		// What a computer finds next can be less, such as while a host is away.
		b.shows(b.bob, "The app")
		b.found(b.bob, "", teamboard.Found{Refused: []string{secret}})
		b.sees(b.bob, "")
		b.shows(b.bob, "The app", app, secret)
	})
}

// Every way to a board or to a task on it is closed to somebody who does not see it, with
// the answer for one that does not exist.
func TestWhoDoesNotSeeABoardCanDoNothingWithIt(t *testing.T) {
	each(t, func(b *team) {
		id, ctx := b.write(b.ada, "Buy the competitor"), b.Context()
		text := teamboard.TextChange{Text: teamboard.Text{Text: "Mine"}, Version: 1}
		file, note := b.file("plan.txt", "Buy them"), b.share(b.ada, "Buy them")
		for name, do := range map[string]func(c boards.Caller, board string) error{
			"Look": func(c boards.Caller, board string) error { _, err := b.Look(ctx, c, board, 0); return err },
			"Task": func(c boards.Caller, board string) error { _, err := b.Task(ctx, c, board, id); return err },
			"Write": func(c boards.Caller, board string) error {
				_, err := b.Write(ctx, c, board, teamboard.NewTask{Text: text.Text})
				return err
			},
			"Edit":     func(c boards.Caller, board string) error { _, err := b.Edit(ctx, c, board, id, text); return err },
			"Move":     func(c boards.Caller, board string) error { return b.Move(ctx, c, board, id, "") },
			"Say":      func(c boards.Caller, board string) error { return b.Say(ctx, c, board, id, "What is this?") },
			"Withdraw": func(c boards.Caller, board string) error { return b.Withdraw(ctx, c, board, id) },
			"Own": func(c boards.Caller, board string) error {
				_, err := b.Own(ctx, c, board, id, teamboard.OwnerChange{Do: teamboard.Take})
				return err
			},
			"Report": func(c boards.Caller, board string) error {
				return b.Report(ctx, c, board, id, teamboard.Standing{Status: "done"})
			},
			"Rename":   func(c boards.Caller, board string) error { return b.Rename(ctx, c, board, "Mine") },
			"HandOn":   func(c boards.Caller, board string) error { return b.HandOn(ctx, c, board, c.Person) },
			"Renew":    func(c boards.Caller, board string) error { return b.Renew(ctx, c, board, keys) },
			"TakeDown": func(c boards.Caller, board string) error { return b.TakeDown(ctx, c, board) },
			"KeepFile": func(c boards.Caller, board string) error {
				_, err := b.KeepFile(ctx, c, board, uuid.New(), "a.txt", []byte("a"))
				return err
			},
			"OpenFile": func(c boards.Caller, board string) error { _, _, err := b.OpenFile(ctx, c, board, file.ID); return err },
			"PutProject": func(c boards.Caller, board string) error {
				_, err := b.PutProject(ctx, c, board, teamboard.Project{ID: "p1", Name: "Mine"})
				return err
			},
			"Notes": func(c boards.Caller, board string) error { _, err := b.Notes(ctx, c, board); return err },
			"Note":  func(c boards.Caller, board string) error { _, err := b.Note(ctx, c, board, note); return err },
			"PutNote": func(c boards.Caller, board string) error {
				_, err := b.PutNote(ctx, c, board, note, teamboard.NoteChange{Version: 1})
				return err
			},
			"TakeNoteBack": func(c boards.Caller, board string) error { return b.TakeNoteBack(ctx, c, board, note) },
		} {
			b.Run(name, func(t *testing.T) {
				if err := do(b.eve, b.board); !errors.Is(err, boards.ErrNotFound) {
					t.Errorf("on a board that she does not see: %v", err)
				}
				if err := do(b.ada, uuid.NewString()); !errors.Is(err, boards.ErrNotFound) {
					t.Errorf("on a board that does not exist: %v", err)
				}
			})
		}
		if d := b.task(id); d.Wrote.Text != "Buy the competitor" || b.happened(id) != "ada wrote" {
			b.Errorf("the task is %+v", d)
		}
	})
}

func TestAccessLastsForADay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		time.Sleep(24*time.Hour - time.Minute)
		b.sees(browser(b.bob), "The app")
		b.shows(b.ada, "The app", app, secret)
		time.Sleep(time.Minute)
		b.sees(browser(b.bob), "")
		b.sees(b.ada, "The app")
	})
}

func TestTheKeysAreRenewedByTheOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newTeam(t, tables.NewMemory())
		ctx := t.Context()
		due := func(c boards.Caller) bool {
			t.Helper()
			list, err := b.Show(ctx, c, teamboard.Found{Keys: map[string]map[string]string{app: {b.board: keys[app]}, secret: {b.board: keys[secret]}}})
			b.ok(err)
			return list[0].KeysDue
		}
		if due(b.ada) {
			t.Error("new keys are due at once")
		}
		time.Sleep(24 * time.Hour)
		if !due(b.ada) || due(b.bob) {
			t.Error("after a day, new keys are to be made by the owner, and by nobody else")
		}
		next := map[string]string{app: "new key of app", secret: "new key of secret"}
		b.is(b.Renew(ctx, b.bob, b.board, next), boards.ErrNotOwner)
		for name, wrong := range map[string]map[string]string{
			"none": {}, "one is missing": {app: "a"}, "one is empty": {app: "a", secret: ""}, "another repository": {app: "a", "example.com/acme/other": "b"},
		} {
			if err := b.Renew(ctx, b.ada, b.board, wrong); !errors.Is(err, boards.ErrInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
		b.is(b.Renew(ctx, browser(b.ada), b.board, next), boards.ErrInvalid)
		b.ok(b.Renew(ctx, b.ada, b.board, next))

		// The last keys open nothing any more, and who has shown them is not thrown out.
		b.shows(b.eve, "", app, secret)
		b.sees(b.bob, "The app")
		before := keys
		defer func() { keys = before }()
		keys = next
		if due(b.ada) {
			t.Error("new keys are due again at once")
		}
		time.Sleep(23 * time.Hour)
		b.shows(b.bob, "The app", app, secret)
	})
}

func TestShare(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		n := teamboard.NewBoard{ID: b.board, Name: "Again", Keys: map[string]string{app: "other"}}
		b.ok(b.Share(ctx, b.ada, n))
		b.sees(b.ada, "The app")
		b.is(b.Share(ctx, b.bob, n), boards.ErrInvalid) // it is of somebody else

		n.ID = uuid.NewString()
		b.is(b.Share(ctx, browser(b.bob), n), boards.ErrInvalid)
		for name, wrong := range map[string]func(*teamboard.NewBoard){
			"an ID that is none":        func(n *teamboard.NewBoard) { n.ID = "1" },
			"no repository":             func(n *teamboard.NewBoard) { n.Keys = nil },
			"a repository without name": func(n *teamboard.NewBoard) { n.Keys = map[string]string{"": "a"} },
			"a repository without key":  func(n *teamboard.NewBoard) { n.Keys = map[string]string{app: ""} },
		} {
			w := n
			wrong(&w)
			if err := b.Share(ctx, b.bob, w); !errors.Is(err, boards.ErrInvalid) {
				b.Errorf("%s: %v", name, err)
			}
		}
		noName := n
		noName.Name = " "
		b.is(b.Share(ctx, b.bob, noName), directory.ErrName)

		// Whoever claims a repository gets a board that nobody else sees.
		b.ok(b.Share(ctx, b.eve, teamboard.NewBoard{ID: n.ID, Name: "Eve", Keys: map[string]string{secret: "made up"}}))
		b.sees(b.ada, "The app")
		b.found(b.bob, "The app", teamboard.Found{Keys: map[string]map[string]string{app: {b.board: keys[app]}, secret: {b.board: keys[secret], n.ID: "not made up"}}})
		if list, err := b.List(ctx, b.eve); err != nil || len(list) != 1 || list[0].Name != "Eve" {
			b.Errorf("eve sees %+v, %v", list, err)
		}
	})
}

func TestShare_NotWithoutEnd(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	var err error
	for range 100 {
		err = b.Share(t.Context(), b.ada, teamboard.NewBoard{ID: uuid.NewString(), Name: "One more", Keys: keys})
	}
	b.is(err, boards.ErrTooMany)
}

func TestTheOwnerOfABoard(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		for _, err := range []error{b.Rename(ctx, b.bob, b.board, "Bob"), b.HandOn(ctx, b.bob, b.board, b.bob.Person), b.TakeDown(ctx, b.bob, b.board)} {
			b.is(err, boards.ErrNotOwner)
		}
		b.is(b.Rename(ctx, b.ada, b.board, ""), directory.ErrName)
		b.ok(b.Rename(ctx, b.ada, b.board, "Our app"))
		b.sees(b.bob, "Our app")
		b.is(b.HandOn(ctx, b.ada, b.board, b.eve.Person), boards.ErrCannotSee)
		b.ok(b.HandOn(ctx, b.ada, b.board, b.bob.Person))
		b.is(b.Rename(ctx, b.ada, b.board, "Mine again"), boards.ErrNotOwner)

		// Bob leaves, and somebody has to look after the board.
		b.ok(b.dir.RemoveMember(ctx, b.ada.Person, b.slug, b.bob.Person))
		b.is(b.TakeDown(ctx, b.ada, b.board), boards.ErrNotOwner)
		b.ok(b.HandOn(ctx, b.ada, b.board, b.ada.Person))
		if v := b.look(b.ada, 0); v.Board.Owner != b.ada.Person {
			b.Errorf("the owner is %s", v.Board.Owner)
		}

		id := b.write(b.ada, "Something")
		b.ok(b.TakeDown(ctx, b.ada, b.board))
		b.sees(b.ada, "")
		_, err := b.Task(ctx, b.ada, b.board, id)
		b.is(err, boards.ErrNotFound)
		b.ok(b.Share(ctx, b.ada, teamboard.NewBoard{ID: b.board, Name: "New", Keys: keys}))
		if v := b.look(b.ada, 0); len(v.Tasks) != 0 {
			b.Errorf("a new board has %+v", v.Tasks)
		}
	})
}

func TestLook(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		first, second := b.write(b.ada, "# First\n\nand more"), b.write(b.bob, "Second "+strings.Repeat("x", 100))
		v := b.look(b.bob, 0)
		if !v.Whole || v.You != b.bob.Person || !slices.Equal(v.Board.Repositories, []string{app, secret}) || v.Board.Owner != b.ada.Person {
			b.Errorf("the board is %+v", v)
		}
		if len(v.Tasks) != 2 || v.Tasks[0].ID != first || v.Tasks[0].Title != "First" || v.Tasks[1].Title != "Second "+strings.Repeat("x", 72)+"…" {
			b.Errorf("its tasks are %+v", v.Tasks)
		}
		if got := fmt.Sprint(v.People); got != fmt.Sprintf("[{%s ada  true false} {%s bob  true false}]", b.ada.Person, b.bob.Person) {
			b.Errorf("its people are %s", got)
		}
		b.ok(b.Say(ctx, b.bob, b.board, second, "Who does it?"))
		since := b.look(b.ada, v.Revision)
		if since.Whole || since.Revision <= v.Revision || len(since.Tasks) != 1 || since.Tasks[0].ID != second || since.Tasks[0].Messages != 1 || since.Tasks[0].LastBy != b.bob.Person {
			b.Errorf("what has changed is %+v", since)
		}
		if none := b.look(b.ada, since.Revision); len(none.Tasks) != 0 {
			b.Errorf("nothing has changed, and there is %+v", none.Tasks)
		}
		if again := b.look(b.ada, since.Revision+100); !again.Whole || len(again.Tasks) != 2 {
			b.Errorf("with the revision of another database there is %+v", again)
		}

		// Whoever has left is still named by what they wrote.
		b.ok(b.dir.RemoveMember(ctx, b.ada.Person, b.slug, b.bob.Person))
		if got := fmt.Sprint(b.look(b.ada, 0).People); got != fmt.Sprintf("[{%s ada  true false} {%s bob  false true}]", b.ada.Person, b.bob.Person) {
			b.Errorf("without bob, its people are %s", got)
		}
	})
}

func TestSubscribe(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	changes, end := b.Subscribe()
	defer end()
	is := func(what string, people ...boards.Caller) {
		t.Helper()
		c := (<-changes).Value
		if c.Board != b.board || c.Org != b.ada.Org || len(c.People) != len(people) {
			t.Fatalf("%s: %+v", what, c)
		}
		for _, p := range people {
			if !c.People[p.Person] {
				t.Errorf("%s: %+v", what, c)
			}
		}
	}
	b.write(b.ada, "Something")
	is("a task was written", b.ada, b.bob)
	b.shows(b.eve, "The app", app, secret)
	is("eve sees the board", b.ada, b.bob, b.eve)
	b.shows(b.eve, "The app", app, secret) // which is nothing new
	b.found(b.eve, "", teamboard.Found{Refused: []string{app}})
	is("eve does not see it any more", b.ada, b.bob)
	b.ok(b.TakeDown(t.Context(), b.ada, b.board))
	is("the board is gone", b.ada, b.bob)
}

// Two members take a task at the same moment. One has it, and the other is told.
func TestTwoTakeATaskAtOnce(t *testing.T) {
	each(t, func(b *team) {
		id := b.write(b.ada, "Something")
		var both sync.WaitGroup
		answers := make([]error, 2)
		for i, c := range []boards.Caller{b.ada, b.bob} {
			both.Go(func() { answers[i] = b.own(c, id, teamboard.OwnerChange{Do: teamboard.Take}) })
		}
		both.Wait()
		won := slices.Index(answers, nil)
		if won < 0 || !errors.Is(answers[1-won], boards.ErrTaken) {
			b.Fatalf("the answers are %v", answers)
		}
		if owner := b.task(id).Owner; owner != []boards.Caller{b.ada, b.bob}[won].Person {
			b.Errorf("%s has it", owner)
		}
	})
}
