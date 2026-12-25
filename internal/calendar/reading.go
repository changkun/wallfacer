// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/schedule"
)

const (
	daysBack  = 1
	daysAhead = 60

	often  = 5 * time.Minute // while somebody looks
	seldom = time.Hour
	// tick is how often it is looked whether something is to be read.
	tick = time.Minute
)

// content is what was read from an account.
type content struct {
	ReadAt    time.Time          `json:"read_at,omitzero"`
	Calendars []Calendar         `json:"calendars"`
	Events    map[string][]Event `json:"events"` // of each calendar that is not hidden
	Problem   *trouble           `json:"problem,omitzero"`
}

// trouble is why it could not be read the last time.
type trouble struct {
	Code  ProblemCode `json:"code"`
	Since time.Time   `json:"since"`
}

// A reader reads one account, once at a time.
type reader struct {
	source Source
	file   jsonfile.Kept[content]
	life   context.Context // until the account is removed or connected anew
	stop   context.CancelFunc

	mu      sync.Mutex
	reading chan struct{} // closed when what is being read is there, nil when nothing is
	asked   bool          // to be read at once
	tried   time.Time     // when it was read last, with a problem or without
	fails   int           // how often in a row it had one
}

// reader returns the one of an account. There is one for each until it is removed.
func (a *Accounts) reader(s savedAccount) *reader {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r, ok := a.readers[s.ID]; ok {
		return r
	}
	r := &reader{file: jsonfile.Kept[content]{Path: filepath.Join(a.dir, "read-"+s.ID+".json")}}
	r.life, r.stop = context.WithCancel(context.Background())
	if access, ok := a.kinds[s.Kind]; ok {
		r.source = access.Open(a.secrets(secretName(s.ID)))
	} else {
		r.source = nowhere{}
	}
	r.tried = r.content().ReadAt
	a.readers[s.ID] = r
	return r
}

// nowhere is the source of an account of a kind that is not on this computer.
type nowhere struct{}

func (nowhere) Calendars(context.Context) ([]Calendar, error) {
	return nil, &Error{Code: NotKept, Err: ErrNoSuchKind}
}

func (nowhere) Events(context.Context, string, time.Time, time.Time) ([]Event, error) {
	return nil, &Error{Code: NotKept, Err: ErrNoSuchKind}
}

// content returns what was read last. All of it can be read again, so a file that is
// damaged is thrown away.
func (r *reader) content() content {
	c, err := r.file.View()
	if err != nil {
		logger.Main.Warn("calendar: what was read last is damaged and is read again", "error", err)
		r.forget()
	}
	return c
}

// forget deletes the file with what was read.
func (r *reader) forget() {
	if err := os.Remove(r.file.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Main.Warn("calendar: the events of an account are still on this computer", "error", err)
	}
}

func (r *reader) isReading() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reading != nil
}

// keep puts c in the place of what was read before.
func (r *reader) keep(c content) error {
	r.mu.Lock()
	r.tried = c.ReadAt
	r.mu.Unlock()
	return r.file.Change(func(content) (content, error) { return c, nil })
}

// retire ends the reader of an account, and returns it when it does not read any more.
// The account gets a new one when it is still there.
func (a *Accounts) retire(s savedAccount) *reader {
	r := a.reader(s)
	r.stop()
	r.mu.Lock()
	reading := r.reading
	r.mu.Unlock()
	if reading != nil {
		<-reading
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.readers, s.ID)
	return r
}

// due reports whether the account is to be read. One with a problem is asked again
// after longer and longer, up to an hour.
func (r *reader) due(now time.Time, period time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reading != nil || r.asked {
		return r.reading == nil
	}
	if r.fails > 0 {
		period = max(period, min(seldom, often<<min(r.fails-1, 10)))
	}
	// Also when the clock was set back.
	return !now.Before(r.tried.Add(period)) || now.Before(r.tried)
}

// again has an account read as soon as Run looks, which it does at once.
func (a *Accounts) again(id string) {
	s, err := a.find(id)
	if err != nil {
		return // It was removed, or the list was damaged a moment ago, which others say.
	}
	r := a.reader(s)
	r.mu.Lock()
	r.asked = true
	r.mu.Unlock()
	a.lookNow()
}

func (a *Accounts) lookNow() {
	select {
	case a.look <- struct{}{}:
	default: // Run will look anyway.
	}
}

// Watch says how to find out whether somebody looks at the calendars, or something is
// planned for an event that is near. They are read every 5 minutes then, and else every
// hour. looked is called about once a minute.
func (a *Accounts) Watch(looked func(context.Context) bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.watched = looked
}

// Run reads the accounts when it is time to, until ctx ends. It returns when nothing is
// read or connected any more.
func (a *Accounts) Run(ctx context.Context) {
	defer a.end()
	clock := schedule.Clock{}
	for {
		a.readDue(ctx, clock.Now())
		next := make(chan struct{})
		timer := clock.AfterFunc(tick, func() { close(next) })
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-a.look:
			timer.Stop()
		case <-next:
		}
	}
}

func (a *Accounts) end() {
	a.mu.Lock()
	a.ended = true
	a.mu.Unlock()
	a.Cancel()
	a.running.Wait()
}

func (a *Accounts) readDue(ctx context.Context, now time.Time) {
	saved, err := a.list.View()
	if err != nil {
		logger.Main.Error("calendar: the list of the accounts cannot be read", "error", err)
		return
	}
	a.mu.Lock()
	watched := a.watched
	a.mu.Unlock()
	period := seldom
	if len(saved) > 0 && watched(ctx) {
		period = often
	}
	for _, s := range saved {
		// It begins here and not beside, or it would still be due for the next look.
		if r := a.reader(s); r.due(now, period) && r.begin() == nil {
			a.running.Go(func() { a.readOnce(ctx, r, s.ID) })
		}
	}
}

// Reload reads all accounts now, and returns when it is done. An account that cannot be
// read has a problem then, which is no error of Reload.
func (a *Accounts) Reload(ctx context.Context) error {
	saved, err := a.list.View()
	if err != nil {
		return err
	}
	var all sync.WaitGroup
	for _, s := range saved {
		all.Go(func() { a.refresh(ctx, s.ID) })
	}
	all.Wait()
	return ctx.Err()
}

// refresh reads an account. When it is being read already, it waits for that and does
// not read it again.
func (a *Accounts) refresh(ctx context.Context, id string) {
	s, err := a.find(id)
	if err != nil {
		return // It was removed in the meantime.
	}
	r := a.reader(s)
	if others := r.begin(); others != nil {
		select {
		case <-others:
		case <-ctx.Done():
		}
		return
	}
	a.readOnce(ctx, r, id)
}

// readOnce reads an account with r, which the caller has begun, and says so before and
// after.
func (a *Accounts) readOnce(ctx context.Context, r *reader, id string) {
	a.tell()
	at, err := a.readNow(ctx, r, id)
	if askedAgain := r.done(at, err); askedAgain {
		a.lookNow()
	}
	a.tell()
}

// readNow reads an account and keeps what it has. at is when, and zero when it was
// given up, which is no problem of the account. The caller has begun with r.
func (a *Accounts) readNow(ctx context.Context, r *reader, id string) (at time.Time, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(r.life, cancel)() //nolint:contextcheck // an account that is removed ends its reading too
	// Not the one from before the reader has begun: whoever changes an account while it
	// is read has it read again.
	s, err := a.find(id)
	if err != nil {
		return time.Time{}, nil
	}
	now := schedule.Clock{}.Now()
	next, err := read(ctx, r.source, s, r.content(), now)
	if ctx.Err() != nil || r.life.Err() != nil {
		return time.Time{}, nil
	}
	if err != nil {
		logger.Main.Warn("calendar: an account cannot be read", "account", id, "kind", s.Kind, "code", CodeOf(err), "error", err)
	}
	if err := r.keep(next); err != nil {
		logger.Main.Error("calendar: what was read cannot be kept", "account", id, "error", err)
	}
	return now, err
}

// begin returns nil when the caller is to read, and otherwise what is closed when
// somebody else has.
func (r *reader) begin() (others <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reading != nil {
		return r.reading
	}
	r.reading, r.asked = make(chan struct{}), false
	return nil
}

// done says that it was read at a time. It reports whether it is to be read once more,
// because something was changed in the meantime.
func (r *reader) done(at time.Time, err error) (askedAgain bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.reading)
	r.reading = nil
	if at.IsZero() {
		return r.asked
	}
	r.tried = at
	if r.fails++; err == nil {
		r.fails = 0
	}
	return r.asked
}

// read returns what the source of an account has now. With an error it is what there
// was before, as far as it could not be read.
func read(ctx context.Context, source Source, s savedAccount, before content, now time.Time) (content, error) {
	failed := func(c content, err error) (content, error) {
		c.Problem = &trouble{Code: CodeOf(err), Since: now}
		if p := before.Problem; p != nil && p.Code == c.Problem.Code {
			c.Problem.Since = p.Since
		}
		return c, err
	}
	calendars, err := source.Calendars(ctx)
	if err != nil {
		return failed(before, err)
	}
	next := content{ReadAt: now, Calendars: make([]Calendar, 0, len(calendars)), Events: map[string][]Event{}}
	from, to := whatIsRead(now)
	var first error
	for _, c := range calendars {
		inside := c.ID
		c.ID = s.ID + "/" + inside
		next.Calendars = append(next.Calendars, c)
		hidden := c.Hidden
		if said, ok := s.Hidden[c.ID]; ok {
			hidden = said
		}
		if hidden {
			continue
		}
		var events []Event
		if err := first; err == nil || CodeOf(err) == Refused { // the others can still be there
			events, err = source.Events(ctx, inside, from, to)
			if err == nil {
				next.Events[c.ID] = asKept(events, c)
				continue
			}
			first = cmp.Or(first, err)
		}
		next.Events[c.ID] = before.Events[c.ID]
	}
	if first != nil {
		next.ReadAt = before.ReadAt
		return failed(next, first)
	}
	return next, nil
}

// whatIsRead returns the times between which events are read.
func whatIsRead(now time.Time) (from, to time.Time) {
	year, month, day := now.Date()
	return time.Date(year, month, day-daysBack, 0, 0, 0, 0, now.Location()),
		time.Date(year, month, day+daysAhead+1, 0, 0, 0, 0, now.Location())
}

// asKept returns the events of a calendar without those that the person declined. A source
// does not know for each event whether its calendar can be written to.
func asKept(events []Event, of Calendar) []Event {
	all := make([]Event, 0, len(events))
	for _, e := range events {
		if e.Declined() {
			continue
		}
		e.Calendar = of.ID
		if !of.Writable {
			e.ID, e.Fixed = "", ""
		}
		all = append(all, e)
	}
	return all
}
