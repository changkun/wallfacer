// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
)

// Why an event of a connected calendar is not changed.
var (
	ErrOnlyRead = errors.New("calendar: the events of this calendar cannot be changed")
	ErrFixed    = errors.New("calendar: somebody else has a part in the event, or its service has rules of its own for it")
	ErrChanged  = errors.New("calendar: the event was changed elsewhere")
	ErrUnknown  = errors.New("calendar: it is not known whether the event was changed")
)

// LoadEvent returns an event of a calendar as it can be changed. With series it is the whole
// series to which the event belongs.
func (a *Accounts) LoadEvent(ctx context.Context, calendar, id string, series bool) (Entry, error) {
	w, err := a.writable(calendar)
	if err != nil {
		return Entry{}, err
	}
	e, err := w.source.Load(ctx, w.calendar, id, series)
	if err != nil {
		a.again(w.account.ID)
		return Entry{}, err
	}
	e.Calendar = calendar
	return e, nil
}

// AddEvent puts a new event into the calendar that it names.
func (a *Accounts) AddEvent(ctx context.Context, e Entry) (Entry, error) {
	return a.save(ctx, e, Writer.Add)
}

// ChangeEvent makes the event with the ID of e what e says, and returns it as it was and
// as it is then.
func (a *Accounts) ChangeEvent(ctx context.Context, e Entry) (before, after Entry, err error) {
	after, err = a.save(ctx, e, func(w Writer, ctx context.Context, calendar string, e Entry) (after Entry, err error) {
		before, after, err = w.Change(ctx, calendar, e)
		return after, err
	})
	before.Calendar = after.Calendar
	return before, after, err
}

func (a *Accounts) save(ctx context.Context, e Entry, how func(Writer, context.Context, string, Entry) (Entry, error)) (Entry, error) {
	e, err := e.checked()
	if err != nil {
		return Entry{}, err
	}
	calendar := e.Calendar
	err = a.write(ctx, calendar, func(ctx context.Context, w writable) (err error) {
		e, err = how(w.source, ctx, w.calendar, e)
		return err
	})
	e.Calendar = calendar
	return e, err
}

// RemoveEvent deletes an event that is in the state version.
func (a *Accounts) RemoveEvent(ctx context.Context, calendar, id, version string) error {
	return a.write(ctx, calendar, func(ctx context.Context, w writable) error {
		return w.source.Remove(ctx, w.calendar, id, version)
	})
}

// writable is a calendar that can be written to.
type writable struct {
	account  savedAccount
	source   Writer
	calendar string // as the source calls it
}

func (a *Accounts) writable(calendar string) (writable, error) {
	account, inside, _ := strings.Cut(calendar, "/")
	s, err := a.find(account)
	if err != nil {
		return writable{}, err
	}
	r := a.reader(s)
	w, ok := r.source.(Writer)
	if !ok || !slices.ContainsFunc(r.content().Calendars, func(c Calendar) bool { return c.ID == calendar && c.Writable }) {
		return writable{}, ErrOnlyRead
	}
	return writable{account: s, source: w, calendar: inside}, nil
}

// write changes a calendar with do, and returns when Read has it. It goes on when whoever
// asked for it is gone, because the half of it can have happened.
func (a *Accounts) write(ctx context.Context, calendar string, do func(context.Context, writable) error) error {
	w, err := a.writable(calendar)
	if err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	if err := do(ctx, w); err != nil {
		a.again(w.account.ID) // Whatever is wrong, what was read last can be too old.
		return err
	}
	a.readCalendar(ctx, w, calendar)
	return nil
}

// readCalendar reads the events of one calendar anew. When that fails, the whole account is
// read as soon as possible.
func (a *Accounts) readCalendar(ctx context.Context, w writable, calendar string) {
	defer a.tell()
	r := a.reader(w.account)
	// What reads the account since before the change can bring back what was there.
	outrun := r.isReading()
	from, to := whatIsRead(schedule.Clock{}.Now())
	events, err := w.source.Events(ctx, w.calendar, from, to)
	if err == nil {
		err = r.file.Change(func(c content) (content, error) {
			if i := slices.IndexFunc(c.Calendars, func(c Calendar) bool { return c.ID == calendar }); i >= 0 {
				c.Events = maps.Clone(c.Events)
				c.Events[calendar] = asKept(events, c.Calendars[i])
			}
			return c, nil
		})
	}
	if err != nil {
		logger.Main.Warn("calendar: a calendar cannot be read after it was changed", "account", w.account.ID, "code", CodeOf(err), "error", err)
	}
	if err != nil || outrun {
		a.again(w.account.ID)
	}
}

// EntryOf returns an event of a [Writer] as the person can change it, with all of its
// text. The times of e are in UTC, where the midnights of whole days are those of their
// dates. Entry.Version is for the caller to set.
func EntryOf(e Event) Entry {
	return Entry{
		ID: e.ID, UID: e.UID, Occurrence: e.Occurrence,
		Title: inOneLine(e.Title), Place: inOneLine(e.Place), Text: wholeText(e.Text),
		Start: e.Start, End: e.End, AllDay: e.AllDay,
	}
}

// Repeats returns e as a series on some days of the week up to a time, in the zone of its
// service. Without days it is on every day, or weekly on the one on which it begins. When e
// does not begin on such a day, it is a series of another kind.
func (e Entry) Repeats(weekly bool, days []time.Weekday, until *time.Time, zone string) Entry {
	if e.AllDay {
		zone = "UTC" // that of its midnights
	}
	in, err := time.LoadLocation(zone)
	if err != nil {
		e.OtherRepeat = true
		return e
	}
	if weekly && len(days) == 0 {
		days = []time.Weekday{e.Start.In(in).Weekday()}
	}
	daily := schedule.Daily{At: e.Start.In(in).Format("15:04"), Days: days, Zone: zone}
	if daily.Validate() != nil || !daily.Next(e.Start.Add(-time.Nanosecond)).Equal(e.Start) {
		e.OtherRepeat = true
		return e
	}
	e.Repeat, e.Until = &daily, until
	return e
}

// A Difference is what somebody has changed of an event. Only that is written, since the
// rest is not known in full: the text of an event is shown without its markup.
type Difference struct {
	Title, Place, Text bool
	Time               bool // when it begins or ends, or whether it is of whole days
	Repeat             bool // on which days of the week it takes place, or until when
}

// Since returns what is different in e from what it was before.
func (e Entry) Since(before Entry) Difference {
	days := e.AllDay != before.AllDay
	return Difference{
		Title: e.Title != before.Title, Place: e.Place != before.Place, Text: e.Text != before.Text,
		Time:   days || !e.sameTime(e.Start, before.Start) || !e.sameTime(e.End, before.End),
		Repeat: before.Occurrence == nil && !e.OtherRepeat && (before.OtherRepeat || !e.repeatsLike(before) || days && e.Repeat != nil),
	}
}

func (e Entry) sameTime(a, b time.Time) bool {
	if e.AllDay {
		return sameDay(a, b)
	}
	return a.Equal(b)
}

// sameDay reports whether two times are on the same date, each in its own zone.
func sameDay(a, b time.Time) bool { return a.Format(time.DateOnly) == b.Format(time.DateOnly) }

func (e Entry) repeatsLike(other Entry) bool {
	if e.Repeat == nil || other.Repeat == nil {
		return e.Repeat == other.Repeat
	}
	if e.Until == nil || other.Until == nil {
		if e.Until != other.Until {
			return false
		}
	} else if !sameDay(*e.Until, other.Until.In(e.Until.Location())) {
		// Only the day was chosen. Services write its last second.
		return false
	}
	return slices.Equal(week(e.Repeat.Days), week(other.Repeat.Days))
}

// week returns days in the order of the week, with all of them for every day.
func week(days []time.Weekday) []time.Weekday {
	if len(days) == 0 {
		return []time.Weekday{0, 1, 2, 3, 4, 5, 6}
	}
	return slices.Sorted(slices.Values(days))
}
