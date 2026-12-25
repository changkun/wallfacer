// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

// A world has the services that calendars are read from, by the secret with which one
// reads them, and the secrets that this computer keeps.
type world struct {
	dir string

	mu       sync.Mutex
	services map[string]*service
	secrets  map[string]string
	broken   error // of the place for the secrets
	// ask is what happens when the person is asked to allow Google or the Mac.
	ask    func(ctx context.Context, show func(string)) (string, error)
	wanted calendar.Want // what they were asked for last
}

type service struct {
	mu        sync.Mutex
	calendars []calendar.Calendar
	events    map[string][]calendar.Event
	err       error            // of everything
	errs      map[string]error // of one calendar
	reads     int              // how often its calendars were read
	from, to  time.Time        // what was asked for last
	ended     bool
	wait      chan struct{} // it does not answer until this is closed

	refuse  error            // of every change
	renames bool             // it gives an event another UID with each change
	version int              // of every event, one more with each change
	saved   []calendar.Entry // what was to be saved
}

func newWorld(t *testing.T) *world {
	t.Helper()
	return &world{dir: t.TempDir(), services: map[string]*service{}, secrets: map[string]string{}}
}

// open returns the accounts of the world, as wallfacer does when it starts.
func (w *world) open() *calendar.Accounts {
	open := func(k calendar.Keeper) calendar.Source { return source{w, k} }
	write := func(k calendar.Keeper) calendar.Source { return writer{source{w, k}} }
	ask := func(ctx context.Context, want calendar.Want, show func(string)) (string, error) {
		w.wanted = want
		return w.ask(ctx, show)
	}
	return calendar.NewAccounts(w.dir, func(name string) calendar.Keeper { return keeper{w, name} }, map[calendar.Kind]calendar.Access{
		calendar.KindAddress: {Open: open}, calendar.KindGoogle: {Open: write, Ask: ask}, calendar.KindMac: {Open: write, Ask: ask},
	})
}

// serve has a service with one calendar.
func (w *world) serve(secret string, events ...calendar.Event) *service {
	s := &service{calendars: []calendar.Calendar{{ID: "main", Name: "Work"}}, events: map[string][]calendar.Event{"main": events}, errs: map[string]error{}}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.services[secret] = s
	return s
}

type keeper struct {
	w    *world
	name string
}

func (k keeper) Load() (string, error) {
	k.w.mu.Lock()
	defer k.w.mu.Unlock()
	return k.w.secrets[k.name], k.w.broken
}

func (k keeper) Save(v string) error {
	k.w.mu.Lock()
	defer k.w.mu.Unlock()
	if k.w.broken == nil {
		k.w.secrets[k.name] = v
	}
	return k.w.broken
}

func (k keeper) Delete() error {
	k.w.mu.Lock()
	defer k.w.mu.Unlock()
	if k.w.broken == nil {
		delete(k.w.secrets, k.name)
	}
	return k.w.broken
}

type source struct {
	w    *world
	kept calendar.Keeper
}

func (s source) service() (*service, error) {
	secret, err := s.kept.Load()
	if err != nil {
		return nil, err
	}
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.w.services[secret] == nil {
		return nil, problem(calendar.Refused)
	}
	return s.w.services[secret], nil
}

func (s source) Calendars(ctx context.Context) ([]calendar.Calendar, error) {
	v, err := s.service()
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	v.reads++
	wait := v.wait
	v.mu.Unlock()
	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.calendars), v.err
}

func (s source) Events(_ context.Context, id string, from, to time.Time) ([]calendar.Event, error) {
	v, err := s.service()
	if err != nil {
		return nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.from, v.to = from, to
	return calendar.Clean(slices.Clone(v.events[id]), from, to), v.errs[id]
}

func (s source) End(context.Context) error {
	v, err := s.service()
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.ended = true
	return nil
}

func problem(code calendar.ProblemCode) error {
	return &calendar.Error{Code: code, Err: errors.New("the cause")}
}

func (s *service) set(change func(s *service)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

func (s *service) read() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

// toMidnight waits for a day to begin on this computer. In a bubble it is midnight in UTC
// at first, which can be the middle of a day.
func toMidnight() { time.Sleep(time.Until(today(24))) }

// today returns a time of today.
func today(hour int) time.Time {
	year, month, day := time.Now().Date()
	return time.Date(year, month, day, hour, 0, 0, 0, time.Local)
}

func eventAt(uid string, hour int) calendar.Event {
	return calendar.Event{UID: uid, Title: uid, Start: today(hour), End: today(hour + 1)}
}

// titles returns what is there today.
func titles(a *calendar.Accounts) []string {
	_, events, _ := a.Read(today(0), today(24))
	var all []string
	for _, e := range events {
		all = append(all, e.Title)
	}
	return all
}

func wantTitles(t *testing.T, a *calendar.Accounts, want ...string) {
	t.Helper()
	if got := titles(a); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func add(t *testing.T, a *calendar.Accounts, secret string) calendar.Account {
	t.Helper()
	if err := a.Add(t.Context(), calendar.KindAddress, secret, "calendar.example.com", ""); err != nil {
		t.Fatal(err)
	}
	all := accounts(t, a)
	return all[len(all)-1]
}

func accounts(t *testing.T, a *calendar.Accounts) []calendar.Account {
	t.Helper()
	all, err := a.State()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func reload(t *testing.T, a *calendar.Accounts) {
	t.Helper()
	if err := a.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAccounts_WhatWasReadIsThereAfterARestart(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	s := w.serve("secret-1", eventAt("Review", 14), eventAt("Standup", 9))
	a := w.open()
	account := add(t, a, "secret-1")
	if account.Name != "Work" || account.Of != "calendar.example.com" || account.Kind != calendar.KindAddress || account.ReadAt.IsZero() || account.Problem != nil {
		t.Errorf("got %+v", account)
	}
	wantTitles(t, a, "Standup", "Review")

	reads := s.read()
	a = w.open()
	wantTitles(t, a, "Standup", "Review")
	if again := accounts(t, a); len(again) != 1 || again[0].ID != account.ID || !again[0].ReadAt.Equal(account.ReadAt) {
		t.Errorf("got %+v, want %+v", again, account)
	}
	if s.read() != reads {
		t.Error("the service was asked, though nobody said so")
	}
	if len(account.Calendars) != 1 || account.Calendars[0].Account != "Work" || !strings.HasPrefix(account.Calendars[0].ID, account.ID+"/") {
		t.Errorf("calendars = %+v", account.Calendars)
	}
}

// files returns what is in the folder of the accounts, by its name.
func (w *world) files(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(w.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		all[filepath.Base(path)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestAccounts_ASecretIsInNoFile(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", eventAt("Standup", 9))
	add(t, w.open(), "secret-1")
	files := w.files(t)
	if len(files) != 2 {
		t.Errorf("got %v, want the list and the events", slices.Collect(maps.Keys(files)))
	}
	for name, content := range files {
		if strings.Contains(content, "secret-1") {
			t.Errorf("%s has the secret: %s", name, content)
		}
	}
}

func TestAdd_WhatCannotBeReadIsNotAdded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	a := w.open()
	if err := a.Add(t.Context(), calendar.KindAddress, "unknown", "example.com", ""); calendar.CodeOf(err) != calendar.Refused {
		t.Errorf("got %v", err)
	}
	s := w.serve("secret-1")
	s.errs["main"] = problem(calendar.TooLarge)
	if err := a.Add(t.Context(), calendar.KindAddress, "secret-1", "example.com", ""); calendar.CodeOf(err) != calendar.TooLarge {
		t.Errorf("got %v", err)
	}
	if got := accounts(t, a); len(got) != 0 || len(w.files(t)) != 0 || len(w.secrets) != 0 {
		t.Errorf("accounts %+v, files %v, secrets %v are left", got, w.files(t), w.secrets)
	}
	if err := a.Add(t.Context(), "caldav", "secret-1", "", ""); !errors.Is(err, calendar.ErrNoSuchKind) {
		t.Errorf("got %v", err)
	}
	w.broken = errors.New("the keyring is locked")
	w.serve("secret-2")
	if err := a.Add(t.Context(), calendar.KindAddress, "secret-2", "", ""); err == nil {
		t.Error("added without its secret")
	}
}

func TestAdd_TheSameOnlyOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1")
	a := w.open()
	add(t, a, "secret-1")
	if err := a.Add(t.Context(), calendar.KindAddress, "secret-1", "", "Mine"); !errors.Is(err, calendar.ErrConnected) {
		t.Errorf("got %v", err)
	}
	if got := accounts(t, a); len(got) != 1 {
		t.Errorf("%d accounts", len(got))
	}
}

func TestAccounts_WithAProblemKeepWhatTheyHad(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Standup", 9))
		w.serve("secret-2", eventAt("Lunch", 12))
		a := w.open()
		first := add(t, a, "secret-1")
		add(t, a, "secret-2")

		s.set(func(s *service) { s.err = problem(calendar.Refused) })
		time.Sleep(time.Minute)
		since := time.Now()
		reload(t, a)
		time.Sleep(time.Hour)
		reload(t, a)
		a = w.open()
		wantTitles(t, a, "Standup", "Lunch")
		_, _, problems := a.Read(today(0), today(24))
		if len(problems) != 1 || problems[0].Account != first.ID || problems[0].Name != "Work" || problems[0].Code != calendar.Refused || !problems[0].Since.Equal(since) {
			t.Errorf("got %+v, want the first account since %s", problems, since)
		}
		if got := accounts(t, a); got[0].Problem == nil || !got[0].ReadAt.Equal(first.ReadAt) || got[1].Problem != nil || !got[1].ReadAt.After(first.ReadAt) {
			t.Errorf("got %+v", got)
		}
		// Another problem begins when it is found.
		s.set(func(s *service) { s.err = problem(calendar.Limited) })
		reload(t, a)
		if _, _, problems = a.Read(today(0), today(24)); len(problems) != 1 || !problems[0].Since.After(since) {
			t.Errorf("got %+v", problems)
		}
		s.set(func(s *service) { s.err = nil; s.events["main"] = []calendar.Event{eventAt("Retro", 9)} })
		reload(t, a)
		wantTitles(t, a, "Retro", "Lunch")
		if _, _, problems = a.Read(today(0), today(24)); len(problems) != 0 {
			t.Errorf("got %+v after it was read", problems)
		}
	})
}

// One calendar that is not shared any more must not hide the others.
func TestAccounts_WithAProblemInOneCalendar(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	s := w.serve("secret-1", eventAt("Standup", 9))
	s.calendars = []calendar.Calendar{{ID: "team"}, {ID: "main"}}
	s.events["team"] = []calendar.Event{eventAt("Demo", 8)}
	a := w.open()
	readAt := add(t, a, "secret-1").ReadAt
	s.set(func(s *service) {
		s.errs["team"] = problem(calendar.Refused)
		s.events = map[string][]calendar.Event{"main": {eventAt("Retro", 10)}}
	})
	reload(t, a)
	wantTitles(t, a, "Demo", "Retro")
	if got := accounts(t, a)[0]; got.Problem == nil || got.Problem.Code != calendar.Refused || !got.ReadAt.Equal(readAt) {
		t.Errorf("got %+v, want it as read at %s", got, readAt)
	}
	// With too many requests there is no use in more of them.
	s.set(func(s *service) {
		s.errs["team"] = problem(calendar.Limited)
		s.events = map[string][]calendar.Event{"main": {eventAt("Lunch", 12)}}
	})
	reload(t, a)
	wantTitles(t, a, "Demo", "Retro")
}

func TestRead_WhatIsLeftOut(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	declined := eventAt("Declined", 8)
	declined.People = []calendar.Person{{Email: "ana@example.com", Me: true, Answer: calendar.Declined}}
	others := eventAt("Declined by Bo", 9)
	others.People = []calendar.Person{{Email: "bo@example.com", Answer: calendar.Declined}, {Email: "ana@example.com", Me: true}}
	s := w.serve("secret-1", declined, others, eventAt("Tomorrow", 30))
	s.calendars = append(s.calendars, calendar.Calendar{ID: "hidden", Name: "Holidays", Hidden: true})
	s.events["hidden"] = []calendar.Event{eventAt("Holiday", 10)}
	a := w.open()
	add(t, a, "secret-1")
	wantTitles(t, a, "Declined by Bo")
	if calendars, _, _ := a.Read(today(0), today(24)); len(calendars) != 2 || !calendars[1].Hidden {
		t.Errorf("got %+v, want the hidden one too", calendars)
	}
}

// The same meeting is in the calendar of a Mac and in the one of Google.
func TestRead_AnEventInTwoCalendarsIsThereOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	plain, rich, mine := eventAt("plain", 9), eventAt("rich", 9), eventAt("mine", 14)
	plain.UID, rich.UID, rich.Place = "1", "1", "Room 4"
	theirs := eventAt("theirs", 14)
	mine.UID, theirs.UID, theirs.Place, theirs.Text = "2", "2", "Room 4", "Hello"
	moved := eventAt("another occurrence", 16)
	moved.UID = "1"
	noUID, noUID2 := eventAt("no UID", 18), eventAt("no UID either", 18)
	noUID.UID, noUID2.UID = "", ""
	w.serve("secret-1", plain, theirs, moved, noUID)
	w.serve("secret-2", mine, noUID2).calendars[0].Writable = true
	w.serve("secret-3", rich)
	a := w.open()
	add(t, a, "secret-1")
	add(t, a, "secret-2")
	add(t, a, "secret-3")
	wantTitles(t, a, "rich", "mine", "another occurrence", "no UID", "no UID either")
}

// Whole days are the days of the place where the person is.
func TestRead_WholeDaysInAnotherZone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	holiday := calendar.Event{UID: "1", Title: "Holiday", AllDay: true, Start: today(0), End: today(24)}
	holiday.Occurrence = &holiday.Start
	w.serve("secret-1", holiday)
	a := w.open()
	add(t, a, "secret-1")
	year, month, day := today(0).Date()
	for _, zone := range []*time.Location{time.FixedZone("", 14*3600), time.FixedZone("", -11*3600)} {
		from := time.Date(year, month, day, 0, 0, 0, 0, zone)
		_, events, _ := a.Read(from, from.AddDate(0, 0, 1))
		// What names it in its series is the same in each zone, and a plan for it stays.
		if len(events) != 1 || !events[0].Start.Equal(from) || !events[0].End.Equal(from.AddDate(0, 0, 1)) || !events[0].Occurrence.Equal(time.Date(year, month, day, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: got %+v", from, events)
		}
		if _, events, _ = a.Read(from.AddDate(0, 0, 1), from.AddDate(0, 0, 2)); len(events) != 0 {
			t.Errorf("%s: it is there on the day after too", from)
		}
	}
}

func TestChange(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Standup", 9))
		s.calendars = append(s.calendars, calendar.Calendar{ID: "holidays", Hidden: true})
		s.events["holidays"] = []calendar.Event{eventAt("Holiday", 10)}
		a := w.open()
		account := add(t, a, "secret-1")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		ended := make(chan struct{})
		go func() { defer close(ended); a.Run(ctx) }()
		synctest.Wait()

		main, holidays := account.Calendars[0].ID, account.Calendars[1].ID
		if err := a.Change(account.ID, " My  work ", map[string]bool{main: true, holidays: false, "another/one": true}); err != nil {
			t.Fatal(err)
		}
		// It is read at once, and not after an hour.
		synctest.Wait()
		wantTitles(t, a, "Holiday")
		if got := accounts(t, a)[0]; got.Name != "My work" || !got.Calendars[0].Hidden || got.Calendars[1].Hidden {
			t.Errorf("got %+v", got)
		}
		if strings.Contains(w.files(t)["accounts.json"], "another/one") {
			t.Error("the calendar of another account was saved")
		}
		if err := a.Change(account.ID, "", map[string]bool{main: false}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		wantTitles(t, a, "Standup", "Holiday")
		if got := accounts(t, a)[0]; got.Name != "My work" {
			t.Errorf("the name is %q", got.Name)
		}
		if err := a.Change("unknown", "x", nil); !errors.Is(err, calendar.ErrNoSuchAccount) {
			t.Errorf("got %v", err)
		}
		cancel()
		<-ended
	})
}

func TestChange_HidesAtOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", eventAt("Standup", 9))
	a := w.open()
	account := add(t, a, "secret-1")
	if err := a.Change(account.ID, "", map[string]bool{account.Calendars[0].ID: true}); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, a)
}

// A calendar that is shown again while its account is read is read after that.
func TestChange_WhileItIsRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1")
		s.calendars[0].Hidden = true
		s.events["main"] = []calendar.Event{eventAt("Standup", 9)}
		a := w.open()
		account := add(t, a, "secret-1")
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() { defer close(ended); a.Run(ctx) }()
		answer := make(chan struct{})
		s.set(func(s *service) { s.wait = answer })
		time.Sleep(61 * time.Minute)
		if !accounts(t, a)[0].Reading {
			t.Fatal("it is not read")
		}
		if err := a.Change(account.ID, "", map[string]bool{account.Calendars[0].ID: false}); err != nil {
			t.Fatal(err)
		}
		close(answer)
		synctest.Wait()
		wantTitles(t, a, "Standup")
		cancel()
		<-ended
	})
}

func TestRun_HowOftenIsRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Standup", 9))
		a := w.open()
		add(t, a, "secret-1")
		var mu sync.Mutex
		looks := false
		a.Watch(func(context.Context) bool { mu.Lock(); defer mu.Unlock(); return looks })
		look := func(now bool) { mu.Lock(); defer mu.Unlock(); looks = now }
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() { defer close(ended); a.Run(ctx) }()
		// during returns how often it is read in a time.
		during := func(d time.Duration) int {
			before := s.read()
			time.Sleep(d)
			synctest.Wait()
			return s.read() - before
		}
		if n := during(30 * time.Minute); n != 0 {
			t.Errorf("read %d times in the half hour after it was added", n)
		}
		if n := during(4 * time.Hour); n != 4 {
			t.Errorf("read %d times in 4 hours in which nobody looks", n)
		}
		look(true)
		if n := during(time.Hour); n < 10 || n > 12 {
			t.Errorf("read %d times in an hour in which somebody looks", n)
		}
		s.set(func(s *service) { s.err = problem(calendar.Limited) })
		if n := during(5 * time.Hour); n < 7 || n > 9 { // after 5, 10, 20, 40, 60 … minutes
			t.Errorf("read %d times in 5 hours with a problem", n)
		}
		look(false)
		s.set(func(s *service) { s.err = nil })
		during(2 * time.Hour)
		if p := accounts(t, a)[0].Problem; p != nil {
			t.Errorf("the problem is still there: %+v", p)
		}
		s.set(func(s *service) {
			if s.from.After(time.Now().AddDate(0, 0, -1)) || s.from.Before(time.Now().AddDate(0, 0, -2)) || s.to.Before(time.Now().AddDate(0, 0, 60)) {
				t.Errorf("read from %s to %s", s.from, s.to)
			}
		})
		cancel()
		<-ended
	})
}

func TestRun_AfterARestart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1")
		add(t, w.open(), "secret-1")
		before := s.read()
		run := func() {
			ctx, cancel := context.WithCancel(t.Context())
			ended := make(chan struct{})
			go func() { defer close(ended); w.open().Run(ctx) }()
			synctest.Wait()
			cancel()
			<-ended
		}
		run()
		if s.read() != before {
			t.Error("read again right after it was read")
		}
		time.Sleep(2 * time.Hour)
		run()
		if s.read() != before+1 {
			t.Errorf("read %d times after 2 hours", s.read()-before)
		}
	})
}

// Two pages ask for it at once.
func TestReload_ReadsOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1")
		a := w.open()
		add(t, a, "secret-1")
		before, answer := s.read(), make(chan struct{})
		s.set(func(s *service) { s.wait = answer })
		var all sync.WaitGroup
		for range 2 {
			all.Go(func() { reload(t, a) })
			synctest.Wait()
		}
		// One that is closed in the meantime does not wait for the other two.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := a.Reload(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
		close(answer)
		all.Wait()
		if n := s.read() - before; n != 1 {
			t.Errorf("read %d times", n)
		}
	})
}

// A page that is closed while it waits says nothing about the account.
func TestReload_GivenUp(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	s := w.serve("secret-1", eventAt("Standup", 9))
	a := w.open()
	add(t, a, "secret-1")
	s.wait = make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.Reload(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	wantTitles(t, a, "Standup")
	if got := accounts(t, a)[0]; got.Problem != nil || got.Reading {
		t.Errorf("got %+v", got)
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	s := w.serve("secret-1", eventAt("Standup", 9))
	w.serve("secret-2", eventAt("Lunch", 12))
	a := w.open()
	account := add(t, a, "secret-1")
	add(t, a, "secret-2")

	w.broken = errors.New("the keyring is locked")
	if err := a.Remove(t.Context(), account.ID); err == nil {
		t.Error("removed, though its secret is still there")
	}
	w.broken = nil
	reload(t, a) // it still works
	if got := accounts(t, a); len(got) != 2 || got[0].Problem != nil {
		t.Errorf("got %+v", got)
	}

	if err := a.Remove(t.Context(), account.ID); err != nil {
		t.Fatal(err)
	}
	wantTitles(t, a, "Lunch")
	if len(w.secrets) != 1 || len(w.files(t)) != 2 || !s.ended {
		t.Errorf("secrets %v and files %v are left, and the service was told: %t", w.secrets, slices.Collect(maps.Keys(w.files(t))), s.ended)
	}
	if err := a.Remove(t.Context(), account.ID); !errors.Is(err, calendar.ErrNoSuchAccount) {
		t.Errorf("got %v", err)
	}
}

// What is read while an account is removed is not kept.
func TestRemove_WhileItIsRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Standup", 9))
		a := w.open()
		account := add(t, a, "secret-1")
		s.set(func(s *service) { s.wait = make(chan struct{}) })
		var all sync.WaitGroup
		all.Go(func() { reload(t, a) })
		synctest.Wait()
		if err := a.Remove(t.Context(), account.ID); err != nil {
			t.Fatal(err)
		}
		all.Wait()
		if files := w.files(t); len(files) != 1 {
			t.Errorf("got %v, want only the list", slices.Collect(maps.Keys(files)))
		}
	})
}

func TestAccounts_WithDamagedFiles(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", eventAt("Standup", 9))
	account := add(t, w.open(), "secret-1")
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(w.dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("read-"+account.ID+".json", "{")
	a := w.open()
	wantTitles(t, a)
	reload(t, a)
	wantTitles(t, a, "Standup")

	// The list cannot be read again from anywhere.
	write("accounts.json", "[{")
	w.serve("secret-2")
	a = w.open()
	if _, err := a.State(); err == nil {
		t.Error("the list is damaged and nobody says so")
	}
	if _, _, problems := a.Read(today(0), today(24)); len(problems) != 1 || problems[0].Code != calendar.Failed {
		t.Errorf("got %+v", problems)
	}
	if err := a.Add(t.Context(), calendar.KindAddress, "secret-2", "", ""); err == nil {
		t.Error("an account was added to a list that cannot be read")
	}
	if err := a.Reload(t.Context()); err == nil {
		t.Error("no error")
	}
	if got := w.files(t)["accounts.json"]; got != "[{" {
		t.Errorf("the damaged list was written over with %s", got)
	}
}

// Files of a Mac can come to another computer with a backup.
func TestAccounts_OfAKindThatIsNotHere(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", eventAt("Standup", 9))
	add(t, w.open(), "secret-1")
	a := calendar.NewAccounts(w.dir, func(name string) calendar.Keeper { return keeper{w, name} }, nil)
	reload(t, a)
	wantTitles(t, a, "Standup")
	if p := accounts(t, a)[0].Problem; p == nil || p.Code != calendar.NotKept {
		t.Errorf("got %+v", p)
	}
}

func TestChanges(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1")
	a := w.open()
	changes, stop := a.Changes()
	defer stop()
	told := func(what string) {
		t.Helper()
		select {
		case <-changes:
		default:
			t.Errorf("nobody was told after %s", what)
		}
	}
	account := add(t, a, "secret-1")
	told("an account was added")
	reload(t, a)
	told("it was read")
	if err := a.Change(account.ID, "x", nil); err != nil {
		t.Fatal(err)
	}
	told("it was changed")
	if err := a.Remove(t.Context(), account.ID); err != nil {
		t.Fatal(err)
	}
	told("it was removed")
}
