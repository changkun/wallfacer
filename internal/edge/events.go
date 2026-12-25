// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/failure"
)

var (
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

// GetEvent handles GET /api/schedule/events/{id}: an event that the person made here,
// with how it repeats.
func (a agenda) GetEvent(w http.ResponseWriter, r *http.Request) {
	entry, err := a.book.Load(r.Context(), calendar.OwnCalendar, r.PathValue("id"), true)
	if err != nil {
		failEvent(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, entry)
}

// CreateEvent handles POST /api/schedule/events.
func (a agenda) CreateEvent(w http.ResponseWriter, r *http.Request) {
	a.saveEvent(w, r, "", a.book.Add, http.StatusCreated)
}

// UpdateEvent handles PUT /api/schedule/events/{id}. The occurrences that were taken
// out of a series stay out.
func (a agenda) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	a.saveEvent(w, r, r.PathValue("id"), a.book.Change, http.StatusOK)
}

func (a agenda) saveEvent(w http.ResponseWriter, r *http.Request, id string, save func(context.Context, calendar.Entry) (calendar.Entry, error), status int) {
	entry, ok := failure.Decode[calendar.Entry](w, r)
	if !ok {
		return
	}
	entry.ID, entry.Calendar = id, calendar.OwnCalendar
	saved, err := save(r.Context(), *entry)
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
