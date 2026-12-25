// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package google

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Load implements [calendar.Writer].
func (c *Calendars) Load(ctx context.Context, id, of string, series bool) (calendar.Entry, error) {
	now, err := c.load(ctx, id, of)
	if err == nil && series && now.RecurringEventID != "" {
		now, err = c.load(ctx, id, now.RecurringEventID)
	}
	if err != nil {
		return calendar.Entry{}, err
	}
	return now.entry()
}

// load returns an event as it is now, when it is one that can be changed.
func (c *Calendars) load(ctx context.Context, id, of string) (event, error) {
	e, err := c.askForEvent(ctx, request{method: http.MethodGet, path: pathOf(id, of)})
	switch {
	case err != nil:
		return event{}, err
	case e.Status == "cancelled": // One that was deleted can still be asked for.
		return event{}, calendar.ErrNoSuchEntry
	case e.fixed() != "":
		return event{}, calendar.ErrFixed
	}
	return e, nil
}

func pathOf(id, event string) string {
	return "/calendars/" + url.PathEscape(id) + "/events/" + url.PathEscape(event)
}

// withoutMails has Google send none to anybody.
const withoutMails = "?sendUpdates=none"

// ownID is what Google takes for the ID of an event, as far as one is that long.
var ownID = regexp.MustCompile(`^[a-v0-9]{5,100}$`)

// errTaken means that there is an event with the ID already.
var errTaken = errors.New("google: the event is there already")

// Add implements [calendar.Writer].
func (c *Calendars) Add(ctx context.Context, id string, e calendar.Entry) (calendar.Entry, error) {
	if !ownID.MatchString(e.ID) {
		e.ID = strings.ReplaceAll(uuid.NewString(), "-", "")
	}
	fields := written(e, calendar.Difference{Title: true, Place: e.Place != "", Text: e.Text != "", Time: true, Repeat: e.Repeat != nil}, e.AllDay, nil)
	fields["id"] = e.ID
	made, err := c.askForEvent(ctx, request{method: http.MethodPost, path: "/calendars/" + url.PathEscape(id) + "/events" + withoutMails, body: fields})
	if errors.Is(err, errTaken) {
		// It was asked for before, without an answer. The person can have written
		// something else since then.
		now, err := c.load(ctx, id, e.ID)
		if err != nil {
			return calendar.Entry{}, err
		}
		_, after, err := c.change(ctx, id, e, now)
		return after, err
	}
	if err != nil {
		return calendar.Entry{}, err
	}
	return made.entry()
}

// Change implements [calendar.Writer].
func (c *Calendars) Change(ctx context.Context, id string, e calendar.Entry) (before, after calendar.Entry, err error) {
	now, err := c.load(ctx, id, e.ID)
	if err != nil {
		return before, after, err
	}
	if now.ETag != e.Version {
		return before, after, calendar.ErrChanged
	}
	return c.change(ctx, id, e, now)
}

func (c *Calendars) change(ctx context.Context, id string, e calendar.Entry, now event) (before, after calendar.Entry, err error) {
	before, err = now.entry()
	if err != nil {
		return before, after, err
	}
	fields := written(e, e.Since(before), before.AllDay, now.Recurrence)
	if len(fields) == 0 {
		return before, before, nil
	}
	changed, err := c.askForEvent(ctx, request{method: http.MethodPatch, path: pathOf(id, now.ID) + withoutMails, body: fields, ifMatch: now.ETag})
	if err != nil {
		return before, after, err
	}
	after, err = changed.entry()
	return before, after, err
}

// Remove implements [calendar.Writer].
func (c *Calendars) Remove(ctx context.Context, id, of, version string) error {
	now, err := c.load(ctx, id, of)
	if err != nil {
		return err
	}
	if now.ETag != version {
		return calendar.ErrChanged
	}
	r := request{method: http.MethodDelete, path: pathOf(id, of) + withoutMails, ifMatch: now.ETag}
	if now.RecurringEventID != "" {
		// Google describes this for one of a series alone.
		r.method, r.body = http.MethodPatch, map[string]any{"status": "cancelled"}
	}
	_, err = c.askForEvent(ctx, r)
	return err
}

// written returns the fields of an event that are different, as Google wants them.
// wasAllDay and lines are of the event that has them. A new one has no lines.
func written(e calendar.Entry, d calendar.Difference, wasAllDay bool, lines []string) map[string]any {
	fields := map[string]any{}
	if d.Title {
		fields["summary"] = e.Title
	}
	if d.Place {
		fields["location"] = e.Place
	}
	if d.Text {
		fields["description"] = e.Text
	}
	// A series needs the zone, which an event that takes place once can be without.
	if d.Time || d.Repeat && e.Repeat != nil {
		fields["start"], fields["end"] = timeOf(e, e.Start, wasAllDay), timeOf(e, e.End, wasAllDay)
	}
	if d.Repeat {
		fields["recurrence"] = recurrence(e, lines)
	}
	return fields
}

// timeOf returns a time of e. A null takes away what only an event of the other kind has.
func timeOf(e calendar.Entry, t time.Time, wasAllDay bool) map[string]any {
	at := map[string]any{}
	if e.AllDay {
		at["date"] = t.Format(time.DateOnly)
		if !wasAllDay {
			at["dateTime"], at["timeZone"] = nil, nil
		}
		return at
	}
	at["dateTime"] = t.Format(time.RFC3339)
	if e.Repeat != nil {
		at["timeZone"] = e.Repeat.Zone
	}
	if wasAllDay {
		at["date"] = nil
	}
	return at
}

// entry returns the event for the person to change. Its times are in UTC, see
// [calendar.EntryOf].
func (e event) entry() (calendar.Entry, error) {
	read, err := e.read(time.UTC)
	if err != nil {
		return calendar.Entry{}, fmt.Errorf("google: the time of an event: %w", err)
	}
	entry := calendar.EntryOf(read)
	entry.Version = e.ETag
	if len(e.Recurrence) > 0 {
		entry = repeats(entry, e.Recurrence, e.Start.TimeZone)
	}
	return entry, nil
}

// askForEvent sends a request that is answered with an event, or with nothing when it
// was deleted.
func (c *Calendars) askForEvent(ctx context.Context, r request) (event, error) {
	status, body, err := c.ask(ctx, r)
	changes := r.method != http.MethodGet
	switch {
	case err != nil:
		if changes && canHaveArrived(err) {
			err = fmt.Errorf("%w: %w", calendar.ErrUnknown, err)
		}
		return event{}, err
	case status == http.StatusNoContent:
		return event{}, nil
	case status != http.StatusOK:
		return event{}, refusalOf(r.method, status, body)
	}
	var e event
	if err := json.Unmarshal(body, &e, jsonopt.Read); err != nil {
		err = fmt.Errorf("google: read the answer: %w", err)
		if changes {
			err = fmt.Errorf("%w: %w", calendar.ErrUnknown, err)
		}
		return event{}, err
	}
	return e, nil
}

// refusalOf returns the error in an answer to a request about one event.
func refusalOf(method string, status int, body []byte) error {
	err := refusal(status, body)
	changes := method != http.MethodGet
	var is error
	switch code := calendar.CodeOf(err); {
	case status == http.StatusNotFound, status == http.StatusGone:
		is = calendar.ErrNoSuchEntry
	case status == http.StatusConflict && method == http.MethodPost:
		is = errTaken
	case status == http.StatusPreconditionFailed:
		is = calendar.ErrChanged
	case changes && status == http.StatusForbidden && code != calendar.Limited && code != calendar.APIOff:
		is = calendar.ErrOnlyRead
	case changes && status >= http.StatusInternalServerError:
		is = calendar.ErrUnknown
	default:
		return err
	}
	return fmt.Errorf("%w: %w", is, err)
}

// canHaveArrived reports whether Google can have got a request that failed. It cannot
// without a connection, nor when there was no token to send.
func canHaveArrived(err error) bool {
	var without *net.OpError
	if errors.As(err, &without) && (without.Op == "dial" || without.Op == "proxyconnect") {
		return false
	}
	return errors.Is(err, errSent)
}
