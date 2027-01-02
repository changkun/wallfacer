// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package production

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/place"
)

const (
	// mostSources is how many a workspace has.
	mostSources = 10
	// lookedInto is how many new faults a source is asked about for one answer. The others
	// follow with the next ones, so that many at once do not use up what it takes.
	lookedInto = 5
	// remembered is for how long something is known of a fault that is not there any more.
	// It can come back.
	remembered = 90 * 24 * time.Hour
)

var (
	// ErrUnknown is returned for a source or a fault that is not there.
	ErrUnknown = errors.New("production: there is no such source or error")
	// ErrMany is returned when a workspace has as many sources as it can.
	ErrMany = fmt.Errorf("production: more than %d sources", mostSources)
)

// A Keeper keeps the key of one source.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}

// A Desk has the sources of one workspace and what they said last.
type Desk struct {
	kept jsonfile.Kept[book]
	key  func(source string) Keeper
	in   place.Commands  // runs the commands that are sources
	open context.Context // the end of it ends the questions
	asks sync.WaitGroup

	mu    sync.Mutex
	asked map[string]*asked // by source

	// changed is told when a source has said something else than before.
	changed bell.Bell
}

// book is what is on the disk. The maps have the name that nameOf gives a fault.
type book struct {
	Sources []Source             `json:"sources"`
	Told    map[string]time.Time `json:"told"`  // the person knows of it
	Seen    map[string]time.Time `json:"seen"`  // when it was there first, if its source does not say
	Aside   map[string]time.Time `json:"aside"` // the person does not want to see it now
}

func nameOf(source, fault string) string { return source + " " + fault }

const fileName = "production.json"

// SecretName returns the name under which the key of a source is kept.
func SecretName(source string) string { return "production-" + source }

// SecretNames returns the names of the keys of all sources, of the workspaces that have
// their data in the folders of data.
func SecretNames(data string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(data, "*", fileName))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, file := range files {
		kept := jsonfile.Kept[book]{Path: file}
		b, err := kept.View()
		if err != nil {
			return nil, err
		}
		for _, s := range b.Sources {
			if s.Kind == Sentry {
				names = append(names, SecretName(s.ID))
			}
		}
	}
	return names, nil
}

// Open returns the desk of the workspace whose data is in the folder data, until ctx ends.
// key gives the keeper for the key of a source, and the commands run in the place.
func Open(ctx context.Context, data string, in place.Commands, key func(source string) Keeper) *Desk {
	return &Desk{kept: jsonfile.Kept[book]{Path: filepath.Join(data, fileName)}, key: key, in: in, open: ctx, asked: map[string]*asked{}}
}

// Wait returns when no source is being asked any more. It is called after the context of
// the desk has ended.
func (d *Desk) Wait() { d.asks.Wait() }

// asked is one source with its last answer.
type asked struct {
	asking sync.Mutex // held during a question, which are asked one after the other
	reader reader

	mu     sync.Mutex
	faults []Fault
	more   map[string]Fault // by fault, as far as the source was asked about it
	at     time.Time        // of the last answer
	tried  time.Time        // of the last question
	again  time.Time        // the source takes no question before
	err    error            // of the last question
}

// State is a source with what it said last.
type State struct {
	Source Source
	Faults []Found // the one that happened last first
	At     time.Time
	Err    error // why the last question was not answered; the faults are older then
}

// Found is a fault with what the person knows of it.
type Found struct {
	Fault
	New     bool      // it began after the source was connected
	AsideAt time.Time // when the person put it aside, or zero
}

// Has reports whether the workspace has a source.
func (d *Desk) Has() (bool, error) {
	kept, err := d.kept.View()
	return len(kept.Sources) > 0, err
}

// Read returns all sources, with answers that are not older than age as far as they can be
// asked now. When ctx ends before the answers are there, it returns those of before, and the
// next one has the new ones.
func (d *Desk) Read(ctx context.Context, age time.Duration) ([]State, error) {
	kept, err := d.kept.View()
	if err != nil {
		return nil, err
	}
	states := make([]State, len(kept.Sources))
	var all sync.WaitGroup
	for i, s := range kept.Sources {
		all.Go(func() {
			at, err := d.of(s)
			if err != nil {
				states[i] = State{Source: s, Err: err}
				return
			}
			d.await(ctx, func(open context.Context) {
				if d.ask(open, at, s, age) {
					d.changed.Ring()
				}
			})
			states[i] = at.state(s, kept.Aside)
		})
	}
	all.Wait()
	return states, nil
}

// Last returns all sources with what they said last, without asking them.
func (d *Desk) Last() ([]State, error) {
	kept, err := d.kept.View()
	if err != nil {
		return nil, err
	}
	states := make([]State, len(kept.Sources))
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, s := range kept.Sources {
		states[i] = State{Source: s}
		if at, ok := d.asked[s.ID]; ok {
			states[i] = at.state(s, kept.Aside)
		}
	}
	return states, nil
}

// Watch returns a channel that gets something each time that what the sources say, or what
// the person wants to see of it, is not the same any more. stop ends that.
func (d *Desk) Watch() (changed <-chan struct{}, stop func()) {
	return d.changed.Watch()
}

// await runs fn, which asks a source, and returns when it is done or ctx ends. What the
// source says is for everybody, so it is not given up with the page that asked.
func (d *Desk) await(ctx context.Context, fn func(open context.Context)) {
	done := make(chan struct{})
	d.asks.Go(func() {
		defer close(done)
		fn(d.open)
	})
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// of returns what is known of a source, with a reader that has its key.
func (d *Desk) of(s Source) (*asked, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if at, ok := d.asked[s.ID]; ok {
		return at, nil
	}
	key, err := d.key(s.ID).Load()
	if err != nil {
		return nil, problem(Refused, "read the key: %w", err)
	}
	at := &asked{reader: s.reader(key, d.in), more: map[string]Fault{}}
	d.asked[s.ID] = at
	return at, nil
}

// ask asks the source when its last answer is older than age, and reports whether it has
// other faults than before.
func (d *Desk) ask(ctx context.Context, a *asked, s Source, age time.Duration) (changed bool) {
	a.asking.Lock()
	defer a.asking.Unlock()
	// Whoever waited here has the answer to the question before theirs.
	if a.fresh(age) {
		return false
	}
	faults, err := a.reader.read(ctx)
	if err == nil {
		d.date(s, faults)
		a.lookInto(ctx, s, faults)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tried, a.again, a.err = time.Now(), time.Time{}, err
	if of, ok := errors.AsType[*SourceError](err); ok {
		a.again = of.Again
	}
	if err == nil {
		same := func(a, b Fault) bool { return a.ID == b.ID }
		changed = !slices.EqualFunc(a.faults, faults, same)
		a.faults, a.at = faults, a.tried
		here := func(id string, _ Fault) bool {
			return !slices.ContainsFunc(faults, func(f Fault) bool { return f.ID == id })
		}
		maps.DeleteFunc(a.more, here)
	}
	return changed
}

// date says of the faults when they began, where their source does not: when they were there
// first.
func (d *Desk) date(s Source, faults []Fault) {
	if !slices.ContainsFunc(faults, func(f Fault) bool { return f.First.IsZero() }) {
		return
	}
	kept, err := d.kept.View()
	now := time.Now()
	known := seen(kept.Seen, s, faults, now)
	if err == nil && len(known) > len(kept.Seen) {
		// If it cannot be kept, they began now, and the next answer tries again.
		_ = d.note(func(b *book, _ time.Time) { b.Seen = seen(b.Seen, s, faults, now) })
	}
	for i := range faults {
		if f := &faults[i]; f.First.IsZero() {
			f.First = known[nameOf(s.ID, f.ID)]
		}
	}
}

// seen returns a copy of m that has all of the faults of which their source does not say when
// they began. Those that it did not have yet were there first at the time, or when they
// happened last.
func seen(m map[string]time.Time, s Source, faults []Fault, at time.Time) map[string]time.Time {
	all := without(m, func(string, time.Time) bool { return false })
	for _, f := range faults {
		name := nameOf(s.ID, f.ID)
		if _, ok := all[name]; ok || !f.First.IsZero() {
			continue
		}
		all[name] = at
		if f.Last.Before(at) {
			all[name] = f.Last
		}
	}
	return all
}

// doubted is after what time an address that missed one question is asked again: only
// then it is known whether it is down.
const doubted = time.Minute

func (a *asked) fresh(age time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if at, ok := a.reader.(*address); ok && at.missed.Load() {
		age = min(age, doubted)
	}
	return now.Before(a.again) || !a.tried.IsZero() && now.Sub(a.tried) < age
}

// lookInto asks for more about faults that are new, because the page says which release
// and which task they came with. The caller holds asking.
func (a *asked) lookInto(ctx context.Context, s Source, faults []Fault) {
	for left := lookedInto; len(faults) > 0 && left > 0; faults = faults[1:] {
		f := faults[0]
		if !s.isNew(f) || a.knows(f.ID) {
			continue
		}
		left--
		if _, err := a.learn(ctx, f); err != nil {
			return // the page has the fault without it, and the next answer asks again
		}
	}
}

func (a *asked) knows(fault string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.more[fault]
	return ok
}

// learn asks for all that the source knows about f. The caller holds asking.
func (a *asked) learn(ctx context.Context, f Fault) (Fault, error) {
	more, err := a.reader.more(ctx, f)
	if err != nil {
		return f, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.more[f.ID] = more
	return more, nil
}

func (a *asked) state(s Source, aside map[string]time.Time) State {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := State{Source: s, At: a.at, Err: a.err}
	for _, f := range a.faults {
		if more, ok := a.more[f.ID]; ok {
			f.At, f.Release = more.At, more.Release
		}
		state.Faults = append(state.Faults, Found{Fault: f, New: s.isNew(f), AsideAt: aside[nameOf(s.ID, f.ID)]})
	}
	return state
}

// isNew reports whether a fault began after the source was connected.
func (s Source) isNew(f Fault) bool { return f.First.After(s.Since) }

// Look returns a fault of the last answer of a source with all that the source knows.
func (d *Desk) Look(ctx context.Context, source, fault string) (Source, Found, error) {
	kept, err := d.kept.View()
	if err != nil {
		return Source{}, Found{}, err
	}
	i := slices.IndexFunc(kept.Sources, func(s Source) bool { return s.ID == source })
	if i < 0 {
		return Source{}, Found{}, ErrUnknown
	}
	s := kept.Sources[i]
	at, err := d.of(s)
	if err != nil {
		return s, Found{}, err
	}
	find := func() (Found, bool) {
		faults := at.state(s, kept.Aside).Faults
		i := slices.IndexFunc(faults, func(f Found) bool { return f.ID == fault })
		if i < 0 {
			return Found{}, false
		}
		return faults[i], true
	}
	found, ok := find()
	if !ok {
		return s, Found{}, ErrUnknown
	}
	if at.knows(fault) {
		return s, found, nil
	}
	at.asking.Lock()
	defer at.asking.Unlock()
	found.Fault, err = at.learn(ctx, found.Fault)
	return s, found, err
}

// Connect asks a source once and keeps it when it answers. key is that of a service.
func (d *Desk) Connect(ctx context.Context, s Source, key string) (Source, error) {
	s, err := s.tidied()
	if err != nil {
		return s, err
	}
	key = strings.TrimSpace(key)
	if s.Kind == Sentry && key == "" {
		return s, &FieldError{"key"}
	}
	first, err := s.reader(key, d.in).try(ctx)
	if err != nil {
		return s, err
	}
	s.ID, s.Since = uuid.NewString(), time.Now()
	if key != "" {
		if err := d.key(s.ID).Save(key); err != nil {
			return s, fmt.Errorf("keep the key: %w", err)
		}
	}
	err = d.kept.Change(func(b book) (book, error) {
		if len(b.Sources) >= mostSources {
			return b, ErrMany
		}
		b.Sources = append(slices.Clone(b.Sources), s)
		b.Seen = seen(b.Seen, s, first, s.Since) // so none of them is new
		return b, nil
	})
	if err != nil && key != "" {
		_ = d.key(s.ID).Delete() // of no use without the source
	}
	return s, err
}

// Forget takes a source away, with its key.
func (d *Desk) Forget(source string) error {
	if err := d.knows(source); err != nil {
		return err
	}
	if err := d.key(source).Delete(); err != nil {
		return fmt.Errorf("forget the key: %w", err)
	}
	d.mu.Lock()
	delete(d.asked, source)
	d.mu.Unlock()
	defer d.changed.Ring()
	return d.kept.Change(func(b book) (book, error) {
		of := func(name string, _ time.Time) bool { return strings.HasPrefix(name, nameOf(source, "")) }
		b.Sources = slices.DeleteFunc(slices.Clone(b.Sources), func(s Source) bool { return s.ID == source })
		b.Told, b.Seen, b.Aside = without(b.Told, of), without(b.Seen, of), without(b.Aside, of)
		return b, nil
	})
}

// knows returns ErrUnknown for a source that is not connected.
func (d *Desk) knows(source string) error {
	kept, err := d.kept.View()
	if err == nil && !slices.ContainsFunc(kept.Sources, func(s Source) bool { return s.ID == source }) {
		return ErrUnknown
	}
	return err
}

// ForgetKeys deletes the keys of all sources, for a workspace that is deleted.
func (d *Desk) ForgetKeys() error {
	kept, err := d.kept.View()
	if err != nil {
		return err
	}
	var failed []error
	for _, s := range kept.Sources {
		failed = append(failed, d.key(s.ID).Delete())
	}
	return errors.Join(failed...)
}

// PutAside hides a fault from the person until there is a reason to show it again, which
// the reader of the state knows.
func (d *Desk) PutAside(source, fault string) error {
	if err := d.knows(source); err != nil {
		return err
	}
	defer d.changed.Ring()
	return d.note(func(b *book, now time.Time) { b.Aside[nameOf(source, fault)] = now })
}

// News is a new fault with the source that says it.
type News struct {
	Source Source
	Found
}

// NewIn returns the new faults that the person did not put aside.
func NewIn(states []State) []News {
	var news []News
	for _, s := range states {
		for _, f := range s.Faults {
			if f.New && f.AsideAt.IsZero() {
				news = append(news, News{s.Source, f})
			}
		}
	}
	return news
}

// Untold returns the new faults in states that the person was not told of yet, and notes that
// they are now.
func (d *Desk) Untold(states []State) ([]News, error) {
	kept, err := d.kept.View()
	if err != nil {
		return nil, err
	}
	untold := slices.DeleteFunc(NewIn(states), func(n News) bool {
		_, told := kept.Told[nameOf(n.Source.ID, n.ID)]
		return told
	})
	if len(untold) == 0 {
		return nil, nil
	}
	return untold, d.note(func(b *book, now time.Time) {
		for _, n := range untold {
			b.Told[nameOf(n.Source.ID, n.ID)] = now
		}
	})
}

// note changes what is known about faults, and forgets those that are gone for long.
func (d *Desk) note(fn func(b *book, now time.Time)) error {
	gone := d.gone()
	return d.kept.Change(func(b book) (book, error) {
		now := time.Now()
		old := func(name string, at time.Time) bool { return now.Sub(at) > remembered && gone(name) }
		b.Told, b.Seen, b.Aside = without(b.Told, old), without(b.Seen, old), without(b.Aside, old)
		fn(&b, now)
		return b, nil
	})
}

// gone returns a function that reports whether the last answer of a source is without the
// fault with this name. Nothing is gone from a source that was not asked yet.
func (d *Desk) gone() func(name string) bool {
	answered, here := map[string]bool{}, map[string]bool{}
	d.mu.Lock()
	defer d.mu.Unlock()
	for source, a := range d.asked {
		a.mu.Lock()
		answered[source] = !a.at.IsZero()
		for _, f := range a.faults {
			here[nameOf(source, f.ID)] = true
		}
		a.mu.Unlock()
	}
	return func(name string) bool {
		source, _, _ := strings.Cut(name, " ")
		return answered[source] && !here[name]
	}
}

// without returns a copy of m without what gone picks.
func without(m map[string]time.Time, gone func(string, time.Time) bool) map[string]time.Time {
	kept := map[string]time.Time{}
	maps.Copy(kept, m)
	maps.DeleteFunc(kept, gone)
	return kept
}
