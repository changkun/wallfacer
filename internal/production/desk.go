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

	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

const (
	// mostSources is how many a workspace has.
	mostSources = 10
	// lookedInto is how many new faults a source is asked about for one answer. The others
	// follow with the next ones, so that many at once do not use up what it takes.
	lookedInto = 5
	// remembered is how long it is known that the person was told of a fault.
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

	mu    sync.Mutex
	asked map[string]*asked // by source
}

// book is what is on the disk. The maps have the name that nameOf gives a fault.
type book struct {
	Sources []Source             `json:"sources"`
	Told    map[string]time.Time `json:"told"`  // the person knows of it
	Aside   map[string]time.Time `json:"aside"` // the person does not want to see it now
}

func nameOf(source, fault string) string { return source + " " + fault }

// Open returns the desk of the workspace whose data is in the folder data. key gives the
// place for the key of a source.
func Open(data string, key func(source string) Keeper) *Desk {
	return &Desk{kept: jsonfile.Kept[book]{Path: filepath.Join(data, "production.json")}, key: key, asked: map[string]*asked{}}
}

// asked is one source with its last answer.
type asked struct {
	// asking has room for one question. A lock would do, but whoever waits for it could not
	// leave when their page is closed.
	asking chan struct{}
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
// asked now.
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
			at.ask(ctx, s, age)
			states[i] = at.state(s, kept.Aside)
		})
	}
	all.Wait()
	return states, nil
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
	at := &asked{asking: make(chan struct{}, 1), reader: s.reader(key), more: map[string]Fault{}}
	d.asked[s.ID] = at
	return at, nil
}

// ask asks the source when its last answer is older than age.
func (a *asked) ask(ctx context.Context, s Source, age time.Duration) {
	if a.fresh(age) {
		return
	}
	select {
	case a.asking <- struct{}{}:
		defer func() { <-a.asking }()
	case <-ctx.Done():
		return
	}
	// Whoever waited here has the answer to the question before theirs.
	if a.fresh(age) {
		return
	}
	// The answer is for everybody, so it does not end with the page that asked. Each kind
	// has a time limit of its own.
	ctx = context.WithoutCancel(ctx)
	faults, err := a.reader.read(ctx)
	if err == nil {
		a.lookInto(ctx, s, faults)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tried, a.again, a.err = time.Now(), time.Time{}, err
	if of, ok := errors.AsType[*SourceError](err); ok {
		a.again = of.Again
	}
	if err == nil {
		a.faults, a.at = faults, a.tried
		here := func(id string, _ Fault) bool {
			return !slices.ContainsFunc(faults, func(f Fault) bool { return f.ID == id })
		}
		maps.DeleteFunc(a.more, here)
	}
}

func (a *asked) fresh(age time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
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
	select {
	case at.asking <- struct{}{}:
		defer func() { <-at.asking }()
	case <-ctx.Done():
		return s, Found{}, context.Cause(ctx)
	}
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
	if err := s.reader(key).try(ctx); err != nil {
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
		return b, nil
	})
	if err != nil && key != "" {
		_ = d.key(s.ID).Delete() // of no use without the source
	}
	return s, err
}

// Forget takes a source away, with its key.
func (d *Desk) Forget(source string) error {
	kept, err := d.kept.View()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(kept.Sources, func(s Source) bool { return s.ID == source }) {
		return ErrUnknown
	}
	if err := d.key(source).Delete(); err != nil {
		return fmt.Errorf("forget the key: %w", err)
	}
	d.mu.Lock()
	delete(d.asked, source)
	d.mu.Unlock()
	return d.kept.Change(func(b book) (book, error) {
		of := func(name string, _ time.Time) bool { return strings.HasPrefix(name, nameOf(source, "")) }
		b.Sources = slices.DeleteFunc(slices.Clone(b.Sources), func(s Source) bool { return s.ID == source })
		b.Told, b.Aside = without(b.Told, of), without(b.Aside, of)
		return b, nil
	})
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
	return d.note(func(b *book, now time.Time) { b.Aside[nameOf(source, fault)] = now })
}

// Untold returns the new faults in states that the person was not told of yet, and notes that
// they are now.
func (d *Desk) Untold(states []State) ([]Found, error) {
	kept, err := d.kept.View()
	if err != nil {
		return nil, err
	}
	var untold []Found
	var names []string
	for _, s := range states {
		for _, f := range s.Faults {
			name := nameOf(s.Source.ID, f.ID)
			if _, told := kept.Told[name]; f.New && f.AsideAt.IsZero() && !told {
				untold, names = append(untold, f), append(names, name)
			}
		}
	}
	if len(untold) == 0 {
		return nil, nil
	}
	return untold, d.note(func(b *book, now time.Time) {
		for _, name := range names {
			b.Told[name] = now
		}
	})
}

// note changes what is known about faults.
func (d *Desk) note(fn func(b *book, now time.Time)) error {
	return d.kept.Change(func(b book) (book, error) {
		now := time.Now()
		old := func(_ string, at time.Time) bool { return now.Sub(at) > remembered }
		b.Told, b.Aside = without(b.Told, old), without(b.Aside, old)
		fn(&b, now)
		return b, nil
	})
}

// without returns a copy of m without what gone picks.
func without(m map[string]time.Time, gone func(string, time.Time) bool) map[string]time.Time {
	kept := map[string]time.Time{}
	maps.Copy(kept, m)
	maps.DeleteFunc(kept, gone)
	return kept
}
