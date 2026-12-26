// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

// A Kind is a way in which calendars are connected.
//
//ts:export CalendarKind
type Kind string

// The kinds.
const (
	KindAddress Kind = "address" // a file at an address
	KindMac     Kind = "mac"     // the calendars of this Mac
	KindGoogle  Kind = "google"  // those of a Google account
)

// Access is how the calendars of a kind are reached.
type Access struct {
	// Open returns the source that the secret in kept is for.
	Open func(kept Keeper) Source
	// Ask waits until the person has allowed it, and returns the secret for Open. It
	// calls show as soon as the person is asked, with the page on which they answer, or
	// with "" when they are asked in another way. It is nil when the person has the
	// secret already, as with an address.
	Ask func(ctx context.Context, want Want, show func(page string)) (secret string, err error)
}

// Want is what the person is asked to allow.
type Want struct {
	Changes bool   // to change events too, and not only to read them
	Of      string // the account of which they are asked, as in [Account], when it is known
}

// Ender is a [Source] whose service can be told that its connection is not used any
// more.
type Ender interface {
	End(ctx context.Context) error
}

// Why an account cannot be connected or changed.
var (
	ErrConnected     = errors.New("calendar: it is connected already")
	ErrNoSuchAccount = errors.New("calendar: there is no such account")
	ErrNoSuchKind    = errors.New("calendar: there is no such kind of account")
)

// Accounts are the calendars that the person connected, and what was read from them
// last. A calendar that cannot be read keeps what it had.
//
// Their files are in one folder: accounts.json with the list, and one for each account
// with its events, so that they are there after a restart. The secrets are elsewhere.
type Accounts struct {
	dir     string
	secrets func(name string) Keeper
	kinds   map[Kind]Access
	list    jsonfile.Kept[[]savedAccount]
	changed *pubsub.Hub[struct{}]
	look    chan struct{} // has Run look for what is to be read

	adding sync.Mutex // held while an account is added

	mu         sync.Mutex
	readers    map[string]*reader // by the ID of their account
	watched    func(context.Context) bool
	connecting *connecting
	ended      bool           // Run has
	running    sync.WaitGroup // what Run waits for then
}

// savedAccount is an account in the list.
type savedAccount struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	Of   string `json:"of,omitempty"` // see Account
	// Hidden has the calendars for which the person said whether they want to see
	// them, by their IDs. For the others the source says it.
	Hidden map[string]bool `json:"hidden,omitempty"`
}

// NewAccounts returns the accounts that are kept in the folder dir. secrets returns
// where the secret with a name is kept, and kinds has how each kind is reached. An
// account of a kind that is missing there, such as that of a Mac on another computer,
// has a problem.
func NewAccounts(dir string, secrets func(name string) Keeper, kinds map[Kind]Access) *Accounts {
	return &Accounts{
		dir: dir, secrets: secrets, kinds: kinds,
		list:    jsonfile.Kept[[]savedAccount]{Path: filepath.Join(dir, "accounts.json")},
		changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0)),
		look:    make(chan struct{}, 1),
		readers: map[string]*reader{},
		watched: func(context.Context) bool { return false },
	}
}

// Changes returns a channel that says when Read or State would answer something else,
// until stop is called.
func (a *Accounts) Changes() (_ <-chan struct{}, stop func()) {
	id, wake := a.changed.SubscribeWake()
	return wake, func() { a.changed.UnsubscribeWake(id) }
}

func (a *Accounts) tell() { a.changed.Publish(struct{}{}) }

// An Account is a connection to calendars.
//
//ts:export CalendarAccount
type Account struct {
	ID        string     `json:"id"`
	Kind      Kind       `json:"kind"`
	Name      string     `json:"name"`
	Of        string     `json:"of,omitempty"` // the host of its address, or the person at Google
	Calendars []Calendar `json:"calendars"`
	ReadAt    time.Time  `json:"read_at,omitzero"` // when it was read last without a problem
	Reading   bool       `json:"reading,omitzero"`
	Problem   *Problem   `json:"problem,omitzero"`
}

// State returns the accounts in the order in which they were connected.
func (a *Accounts) State() ([]Account, error) {
	saved, err := a.list.View()
	if err != nil {
		return nil, err
	}
	all := make([]Account, 0, len(saved))
	for _, s := range saved {
		r := a.reader(s)
		c := r.content()
		all = append(all, Account{
			ID: s.ID, Kind: s.Kind, Name: s.Name, Of: s.Of, Calendars: s.calendars(c),
			ReadAt: c.ReadAt, Reading: r.isReading(), Problem: s.problem(c),
		})
	}
	return all, nil
}

// calendars returns the calendars as the person wants to see them.
func (s savedAccount) calendars(c content) []Calendar {
	all := make([]Calendar, 0, len(c.Calendars))
	for _, one := range c.Calendars {
		one.Account = cmp.Or(one.Account, s.Name)
		if hidden, said := s.Hidden[one.ID]; said {
			one.Hidden = hidden
		}
		all = append(all, one)
	}
	return all
}

func (s savedAccount) problem(c content) *Problem {
	if c.Problem == nil {
		return nil
	}
	return &Problem{Account: s.ID, Name: s.Name, Code: c.Problem.Code, Since: c.Problem.Since}
}

// Read returns the calendars of all accounts, their events between two times, and the
// accounts that could not be read. It answers from what was read last and never waits
// for a service. That is from yesterday until 60 days from now.
//
// Whole days are those of the zone of from. An event that is in several calendars is
// there once.
func (a *Accounts) Read(from, to time.Time) ([]Calendar, []Event, []Problem) {
	saved, err := a.list.View()
	if err != nil {
		logger.Main.Error("calendar: the list of the accounts cannot be read", "error", err)
		return nil, nil, []Problem{{Code: Failed}}
	}
	var calendars []Calendar
	var events []Event
	problems := []Problem{} // no null for the console
	for _, s := range saved {
		c := a.reader(s).content()
		mine := s.calendars(c)
		calendars = append(calendars, mine...)
		for _, one := range mine {
			if one.Hidden {
				continue
			}
			for _, e := range c.Events[one.ID] {
				if e = e.in(from.Location()); e.overlaps(from, to) {
					events = append(events, e)
				}
			}
		}
		if p := s.problem(c); p != nil {
			problems = append(problems, *p)
		}
	}
	return calendars, once(events, calendars), problems
}

// in returns the event as it is in a zone. The person can have gone to another one
// since it was read, where the whole days begin at another time. What names such a day in
// a series is the same everywhere, or a plan for it would be lost on the way.
func (e Event) in(here *time.Location) Event {
	if !e.AllDay {
		e.Start, e.End = e.Start.In(here), e.End.In(here)
		return e
	}
	dayIn := func(t time.Time, zone *time.Location) time.Time {
		year, month, day := t.Date()
		return time.Date(year, month, day, 0, 0, 0, 0, zone)
	}
	e.Start, e.End = dayIn(e.Start, here), dayIn(e.End, here)
	if e.Occurrence != nil {
		e.Occurrence = new(dayIn(*e.Occurrence, time.UTC))
	}
	return e
}

// once returns the events in their order, and of those that are the same only the best:
// one in a calendar of the person's own, or else the one that says the most.
func once(events []Event, calendars []Calendar) []Event {
	type same struct {
		uid    string
		start  int64
		allDay bool
	}
	mine := map[string]bool{}
	for _, c := range calendars {
		mine[c.ID] = c.Writable || c.OnlyRead
	}
	better := func(a, b Event) bool {
		if mine[a.Calendar] != mine[b.Calendar] {
			return mine[a.Calendar]
		}
		return a.says() > b.says()
	}
	seen := map[same]int{}
	var all []Event
	for _, e := range events {
		key := same{e.UID, e.Start.Unix(), e.AllDay}
		if i, ok := seen[key]; !ok || e.UID == "" {
			seen[key] = len(all)
			all = append(all, e)
		} else if better(e, all[i]) {
			all[i] = e
		}
	}
	sortEvents(all)
	return all
}

// says returns how much is known about the event.
func (e Event) says() int {
	n := 0
	for _, known := range []bool{e.Title != "", e.Place != "", e.Text != "", e.Call != "", e.Link != "", len(e.People) > 0} {
		if known {
			n++
		}
	}
	return n
}

// Change gives an account another name, unless that is empty, and says which of its
// calendars are hidden, by their IDs. Those that are not named stay as they are.
func (a *Accounts) Change(id, name string, hidden map[string]bool) error {
	err := a.list.Change(func(saved []savedAccount) ([]savedAccount, error) {
		i := slices.IndexFunc(saved, func(s savedAccount) bool { return s.ID == id })
		if i < 0 {
			return nil, ErrNoSuchAccount
		}
		saved = slices.Clone(saved)
		s := &saved[i]
		s.Name = cmp.Or(oneLine(name), s.Name)
		s.Hidden = maps.Clone(s.Hidden)
		for calendar, hide := range hidden {
			// The IDs come from a browser. Those of other accounts would stay for ever.
			if !strings.HasPrefix(calendar, id+"/") {
				continue
			}
			if s.Hidden == nil {
				s.Hidden = map[string]bool{}
			}
			s.Hidden[calendar] = hide
		}
		return saved, nil
	})
	if err != nil {
		return err
	}
	// The events of a hidden calendar are not read, so one that is not hidden any more
	// has none yet.
	a.again(id)
	a.tell()
	return nil
}

// find returns the account with an ID.
func (a *Accounts) find(id string) (savedAccount, error) {
	saved, err := a.list.View()
	if err != nil {
		return savedAccount{}, err
	}
	for _, s := range saved {
		if s.ID == id {
			return s, nil
		}
	}
	return savedAccount{}, ErrNoSuchAccount
}

// Remove forgets an account with everything that was read from it.
func (a *Accounts) Remove(ctx context.Context, id string) error {
	s, err := a.find(id)
	if err != nil {
		return err
	}
	r := a.retire(s) // so that nothing is read into the file after it is gone
	if service, ok := r.source.(Ender); ok {
		if err := service.End(ctx); err != nil {
			logger.Main.Warn("calendar: the service was not told that the connection has ended", "account", id, "error", err)
		}
	}
	if err := a.secrets(secretName(id)).Delete(); err != nil {
		return fmt.Errorf("calendar: delete the secret of the account: %w", err)
	}
	err = a.list.Change(func(saved []savedAccount) ([]savedAccount, error) {
		return slices.DeleteFunc(slices.Clone(saved), func(s savedAccount) bool { return s.ID == id }), nil
	})
	if err != nil {
		return err
	}
	r.forget()
	a.tell()
	return nil
}

func secretName(id string) string { return "calendar-" + id }

// SecretNames returns the names of the secrets that the accounts have.
func (a *Accounts) SecretNames() ([]string, error) {
	saved, err := a.list.View()
	names := make([]string, 0, len(saved))
	for _, s := range saved {
		names = append(names, secretName(s.ID))
	}
	return names, err
}
