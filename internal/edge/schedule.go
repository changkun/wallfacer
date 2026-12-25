// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/sse"
)

var (
	failScheduleNotRead = failure.New(http.StatusInternalServerError, "schedule_not_read",
		"The events could not be read. The server log has the reason.")
	failScheduleNotSaved = failure.New(http.StatusInternalServerError, "schedule_not_saved",
		"The event could not be saved. Check that there is room on the disk, then try again.")
	failScheduleRange = failure.New(http.StatusBadRequest, "schedule_range",
		"The schedule can be read for 100 days at most. Choose fewer days.")
	failScheduleTime = failure.New(http.StatusBadRequest, "schedule_time",
		"The request has a time that cannot be read. Reload the page and try again.")
	failEventNotFound = failure.New(http.StatusNotFound, "event_not_found",
		"This event does not exist or was deleted.")
	failEventNoTitle = failure.New(http.StatusUnprocessableEntity, "event_title_missing",
		"The event has no title. Write what it is about.")
	failEventEndsEarly = failure.New(http.StatusUnprocessableEntity, "event_ends_early",
		"The event ends before it begins. Choose another time.")
	failEventRepeat = failure.New(http.StatusUnprocessableEntity, "event_repeat",
		"The event cannot be repeated like this. Choose a time, days of the week and a time zone.")
	failEventReminder = failure.New(http.StatusUnprocessableEntity, "event_reminder",
		"A reminder comes a week before the event at the earliest, and not after it has begun.")
	failEventNotNamed = failure.New(http.StatusBadRequest, "event_not_named",
		"The request does not name an event. Reload the page and try again.")
)

// longestSchedule is the longest time that is read at once: a quarter of a year with
// a week on both sides.
const longestSchedule = 100 * 24 * time.Hour

// agenda is what is coming for the person whose computer this is, and how they are
// told of it.
type agenda struct {
	core  *handler.Handler
	book  *calendar.Book
	crier *notice.Crier
}

// follow does what the person planned, until ctx ends.
func (a agenda) follow(ctx context.Context) {
	a.book.Follow(ctx, func(ctx context.Context, s calendar.Step) {
		if s.Action == calendar.Remind {
			a.crier.Say(ctx, reminder(s.Event, time.Now()))
			return
		}
		if err := a.core.AtWorkspace(s.Plan.Workspace, func(b *handler.Board) error { return b.AtEvent(ctx, s) }); err != nil {
			logger.Main.Error("schedule: what was planned for an event did not happen", "event", s.Event.UID, "action", s.Action, "error", err)
			n := reminder(s.Event, time.Now())
			n.Text = undone[s.Action] + ". The server log has the reason."
			a.crier.Say(ctx, n)
		}
	})
}

// undone says what did not happen at an event.
var undone = map[calendar.Action]string{
	calendar.Prepare:   "Its brief could not be written",
	calendar.TakeNotes: "Its note could not be made",
	calendar.WriteUp:   "Its note could not be written up",
	calendar.StartTask: "Its task could not be started",
}

// reminder is what the person is told about an event that begins soon.
func reminder(e calendar.Event, now time.Time) notice.Notice {
	text := e.When(now)
	if e.Place != "" && e.Place != e.Call {
		text += " · " + e.Place
	}
	query := url.Values{"event": {e.UID}, "at": {e.Start.UTC().Format(time.RFC3339)}}
	return notice.Notice{Title: e.Label(), Text: text, Call: e.Call, Path: "/schedule?" + query.Encode()}
}

// scheduleAnswer is what is coming between two times.
//
//ts:export Schedule
type scheduleAnswer struct {
	Calendars []calendar.Calendar     `json:"calendars"`
	Events    []calendar.PlannedEvent `json:"events"`   // in the order in which they begin
	Problems  []calendar.Problem      `json:"problems"` // the accounts that could not be read
}

// GetSchedule handles GET /api/schedule: the calendars of the person and the events
// from one time to another.
func (a agenda) GetSchedule(w http.ResponseWriter, r *http.Request) {
	from, ok := timeOf(w, r, "from")
	if !ok {
		return
	}
	to, ok := timeOf(w, r, "to")
	if !ok {
		return
	}
	if from == nil || to == nil || !to.After(*from) || to.Sub(*from) > longestSchedule {
		failScheduleRange.Answer(w, r, nil)
		return
	}
	calendars, events, problems, err := a.book.Read(r.Context(), *from, *to)
	if err != nil {
		failScheduleNotRead.Answer(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, scheduleAnswer{Calendars: calendars, Events: events, Problems: problems})
}

// timeOf reads a time of the query, which is nil when it has none. It answers the
// request when it returns false.
func timeOf(w http.ResponseWriter, r *http.Request, name string) (*time.Time, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return nil, true
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		failScheduleTime.Answer(w, r, fmt.Errorf("%s: %w", name, err))
		return nil, false
	}
	return &t, true
}

// StreamSchedule sends "changed" each time GetSchedule would answer something else.
func (a agenda) StreamSchedule(w http.ResponseWriter, r *http.Request) {
	changes, stop := a.book.Changes()
	defer stop()
	stream(w, r, changes, func(out *sse.Writer, _ struct{}) error { return out.JSON("changed", struct{}{}) })
}

// StreamNotices sends each "notice" that the person should see. With shows=true the
// page can show it while the person looks at something else, and then this computer
// does not.
func (a agenda) StreamNotices(w http.ResponseWriter, r *http.Request) {
	notices, stop := a.crier.Listen(r.URL.Query().Get("shows") == "true")
	defer stop()
	stream(w, r, notices, func(out *sse.Writer, n notice.Notice) error { return out.JSON("notice", n) })
}

// stream sends what comes from a channel until the page goes.
func stream[T any](w http.ResponseWriter, r *http.Request, from <-chan T, send func(*sse.Writer, T) error) {
	out, err := sse.New(w)
	if err != nil {
		failure.NoStreaming.Answer(w, r, err)
		return
	}
	if err := out.Heartbeat(); err != nil { // The page learns that it is connected.
		return
	}
	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case v := <-from:
			err = send(out, v)
		case <-keepalive.C:
			err = out.Heartbeat()
		}
		if err != nil {
			return
		}
	}
}

// GetEvent handles GET /api/schedule/events/{id}: an event that the person made here,
// with how it repeats.
func (a agenda) GetEvent(w http.ResponseWriter, r *http.Request) {
	entry, err := a.book.Entry(r.PathValue("id"))
	if err != nil {
		failEvent(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, entry)
}

// CreateEvent handles POST /api/schedule/events.
func (a agenda) CreateEvent(w http.ResponseWriter, r *http.Request) {
	a.saveEvent(w, r, "", http.StatusCreated)
}

// UpdateEvent handles PUT /api/schedule/events/{id}. The occurrences that were taken
// out of a series stay out.
func (a agenda) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	a.saveEvent(w, r, r.PathValue("id"), http.StatusOK)
}

func (a agenda) saveEvent(w http.ResponseWriter, r *http.Request, id string, status int) {
	entry, ok := failure.Decode[calendar.Entry](w, r)
	if !ok {
		return
	}
	entry.ID = id
	saved, err := a.book.Save(*entry)
	if err != nil {
		failEvent(w, r, err)
		return
	}
	httpjson.Write(w, status, saved)
}

// DeleteEvent handles DELETE /api/schedule/events/{id}. With ?occurrence= only that
// one is taken out of the series.
func (a agenda) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	occurrence, ok := timeOf(w, r, "occurrence")
	if !ok {
		return
	}
	if err := a.book.Remove(r.PathValue("id"), occurrence); err != nil {
		failEvent(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PlanEvent handles PUT /api/schedule/plan: what should happen at an event, in place
// of what was planned for it. A plan with nothing in it takes the old one away.
func (a agenda) PlanEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		calendar.Plan
		AllDay bool `json:"all_day"` // of the event
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Calendar) == "" || strings.TrimSpace(req.UID) == "" {
		failEventNotNamed.Answer(w, r, nil)
		return
	}
	if err := a.book.Plan(req.Plan, req.AllDay); err != nil {
		failEvent(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// OpenEventNote handles POST …/notes/event: the note that the workspace has for an event,
// which is made when there is none.
func (a agenda) OpenEventNote(b *handler.Board, w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Calendar string    `json:"calendar"`
		UID      string    `json:"uid"`
		Start    time.Time `json:"start"`
	}](w, r)
	if !ok {
		return
	}
	e, err := a.book.Event(r.Context(), req.Calendar, req.UID, req.Start)
	switch {
	case errors.Is(err, calendar.ErrNoSuchEntry):
		failEventNotFound.Answer(w, r, err)
	case err != nil:
		failScheduleNotRead.Answer(w, r, err)
	default:
		b.OpenNoteOf(w, r, e)
	}
}

// failEvent answers a request about an event that did not work.
func failEvent(w http.ResponseWriter, r *http.Request, err error) {
	for known, f := range map[error]failure.Failure{
		calendar.ErrNoSuchEntry: failEventNotFound, calendar.ErrNoTitle: failEventNoTitle, calendar.ErrEndsEarly: failEventEndsEarly,
		calendar.ErrBadRepeat: failEventRepeat, calendar.ErrBadReminder: failEventReminder,
	} {
		if errors.Is(err, known) {
			f.Answer(w, r, err)
			return
		}
	}
	failScheduleNotSaved.Answer(w, r, err)
}
