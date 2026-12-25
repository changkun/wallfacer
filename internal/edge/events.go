// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/failure"
)

var (
	failEventOnlyRead = failure.New(http.StatusConflict, "event_only_read",
		"The events of this calendar can only be read here. Change them in the calendar itself.")
	failEventFixed = failure.New(http.StatusConflict, "event_fixed",
		"This event has other people in it or is of a special kind. Change it in its calendar.")
	failEventChanged = failure.New(http.StatusConflict, "event_changed",
		"This event was changed elsewhere in the meantime. Open it again to see how it is now.")
	failEventUnknown = failure.New(http.StatusBadGateway, "event_unknown",
		"The calendar did not say whether it made the change. Look at the schedule before you try again.")
	failEventUnreachable = failure.New(http.StatusBadGateway, "event_calendar_unreachable",
		"The calendar does not answer. Nothing was changed. Try again later.")
	failEventNotAllowed = failure.New(http.StatusConflict, "event_calendar_not_allowed",
		"The calendar does not let Wallfacer in any more. The settings under Calendars say why.")
	failEventCalendar = failure.New(http.StatusBadGateway, "event_calendar_failed",
		"The calendar answered with an error. The server log has the reason.")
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
)

// GetEvent handles GET /api/schedule/events/{id}: an event as it can be changed, with how
// it repeats. It is one that the person made here, or that of ?calendar=, whose whole
// series it is with ?series=true.
func (a agenda) GetEvent(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	in := query.Get("calendar")
	entry, err := a.book.Load(r.Context(), in, r.PathValue("id"), query.Get("series") == "true")
	if err != nil {
		failEventIn(w, r, in, err)
		return
	}
	httpjson.Write(w, http.StatusOK, entry)
}

// CreateEvent handles POST /api/schedule/events. With the same ID, a calendar that lets
// others choose it has one event also after a second request.
func (a agenda) CreateEvent(w http.ResponseWriter, r *http.Request) {
	entry, ok := failure.Decode[calendar.Entry](w, r)
	if !ok {
		return
	}
	saved, err := a.book.Add(r.Context(), *entry)
	if err != nil {
		failEventIn(w, r, entry.Calendar, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, saved)
}

// UpdateEvent handles PUT /api/schedule/events/{id}. The occurrences that were taken
// out of a series stay out.
func (a agenda) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	entry, ok := failure.Decode[calendar.Entry](w, r)
	if !ok {
		return
	}
	entry.ID = r.PathValue("id")
	saved, err := a.book.Change(r.Context(), *entry)
	if err != nil {
		failEventIn(w, r, entry.Calendar, err)
		return
	}
	httpjson.Write(w, http.StatusOK, saved)
}

// DeleteEvent handles DELETE /api/schedule/events/{id}. Of one that was made here only
// ?occurrence= is taken out of the series. An event of ?calendar= has to be in the state
// ?version=, and its ID says whether it is one alone.
func (a agenda) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	occurrence, ok := timeOf(w, r, "occurrence")
	if !ok {
		return
	}
	query, id := r.URL.Query(), r.PathValue("id")
	in := query.Get("calendar")
	var err error
	if calendar.IsOwn(in) {
		err = a.book.Remove(id, occurrence)
	} else {
		err = a.book.RemoveFrom(r.Context(), in, id, query.Get("version"))
	}
	if err != nil {
		failEventIn(w, r, in, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// failEventIn answers a request about an event of a calendar that did not work.
func failEventIn(w http.ResponseWriter, r *http.Request, in string, err error) {
	if calendar.IsOwn(in) {
		failEvent(w, r, err)
		return
	}
	otherwise, ok := map[calendar.ProblemCode]failure.Failure{
		calendar.Unreachable: failEventUnreachable, calendar.NoAnswer: failEventUnreachable, calendar.Limited: failCalendarLimited,
		calendar.Ended: failEventNotAllowed, calendar.Refused: failEventNotAllowed, calendar.NotPermitted: failEventNotAllowed, calendar.APIOff: failEventNotAllowed,
	}[calendar.CodeOf(err)]
	if !ok {
		otherwise = failEventCalendar
	}
	eventFailure(err, otherwise).Answer(w, r, err)
}

// failEvent answers a request about an event that did not work, and that nobody else
// was asked for.
func failEvent(w http.ResponseWriter, r *http.Request, err error) {
	eventFailure(err, failScheduleNotSaved).Answer(w, r, err)
}

// eventFailure returns the failure for a known error, and otherwise for any other.
func eventFailure(err error, otherwise failure.Failure) failure.Failure {
	for known, f := range map[error]failure.Failure{
		calendar.ErrNoSuchEntry: failEventNotFound, calendar.ErrNoTitle: failEventNoTitle, calendar.ErrEndsEarly: failEventEndsEarly,
		calendar.ErrBadRepeat: failEventRepeat, calendar.ErrBadReminder: failEventReminder,
		calendar.ErrOnlyRead: failEventOnlyRead, calendar.ErrFixed: failEventFixed, calendar.ErrChanged: failEventChanged,
		calendar.ErrUnknown: failEventUnknown, calendar.ErrNoSuchAccount: failCalendarNotFound,
	} {
		if errors.Is(err, known) {
			return f
		}
	}
	return otherwise
}
