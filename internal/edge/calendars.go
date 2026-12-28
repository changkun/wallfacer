// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google"
	"latere.ai/x/wallfacer/internal/calendar/ical"
	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failCalendarsNotRead = failure.New(http.StatusInternalServerError, "calendars_not_read",
		"The list of your calendars could not be read. The server log has the reason.")
	failCalendarsNotSaved = failure.New(http.StatusInternalServerError, "calendars_not_saved",
		"The change could not be saved. The server log has the reason.")
	failCalendarNotFound = failure.New(http.StatusNotFound, "calendar_account_not_found",
		"This calendar is not connected any more. Reload the page.")
	failCalendarConnected = failure.New(http.StatusConflict, "calendar_connected",
		"This calendar is connected already.")
	failCalendarNoMac = failure.New(http.StatusConflict, "calendar_no_mac",
		"This computer is no Mac, so it has no calendar of one.")
	failCalendarNoApp = failure.New(http.StatusConflict, "calendar_no_app",
		"No Google app is set. Enter the client ID of one first.")
	failCalendarAddress = failure.New(http.StatusUnprocessableEntity, "calendar_address_invalid",
		"This is not the address of a calendar. It begins with https:// or webcal://.")
	failCalendarUnreachable = failure.New(http.StatusBadGateway, "calendar_unreachable",
		"Nothing answers at this address as expected. Check it, then try again.")
	failCalendarRefused = failure.New(http.StatusUnprocessableEntity, "calendar_refused",
		"There is no calendar at this address, or it is not shared any more. Copy the address again.")
	failCalendarNoFile = failure.New(http.StatusUnprocessableEntity, "calendar_no_file",
		"This address leads to a page and not to a calendar. Copy the address that ends in .ics or is named iCal.")
	failCalendarTooLarge = failure.New(http.StatusUnprocessableEntity, "calendar_too_large",
		"This calendar is larger than 20 MB, which is too much to read again and again.")
	failCalendarLocal = failure.New(http.StatusUnprocessableEntity, "calendar_local_network",
		"This address leads into your local network. Only calendars on the internet and on this computer are read.")
	failCalendarLimited = failure.New(http.StatusTooManyRequests, "calendar_limited",
		"The service takes no more requests for now. Try again later.")
)

// connectedCalendars answers the console about the calendars that the person has
// connected.
type connectedCalendars struct {
	accounts *calendar.Accounts
	app      calendar.Keeper // the app at Google that the person has registered
	onMac    bool
}

// newConnectedCalendars returns the calendars that are kept in a folder. secrets returns
// where a secret is kept, service is the Google to ask, and run reaches the calendars of
// this Mac, or is nil when this computer is none.
func newConnectedCalendars(dir string, secrets func(name string) calendar.Keeper, service google.Service, run mac.Runner) connectedCalendars {
	c := connectedCalendars{app: secrets(googleAppSecret), onMac: run != nil}
	kinds := map[calendar.Kind]calendar.Access{
		calendar.KindAddress: {Open: func(kept calendar.Keeper) calendar.Source { return ical.NewAddress(kept) }},
		calendar.KindGoogle: {
			Open: func(kept calendar.Keeper) calendar.Source { return google.New(service, kept) },
			Ask: func(ctx context.Context, want calendar.Want, show func(string)) (string, error) {
				app, err := c.googleApp()
				if err != nil {
					return "", err
				}
				return google.SignIn(ctx, service, app, want, show)
			},
		},
	}
	if c.onMac {
		kinds[calendar.KindMac] = calendar.Access{
			Open: func(calendar.Keeper) calendar.Source { return mac.New(run) },
			// Whoever may read the calendars of a Mac may change them too.
			Ask: func(ctx context.Context, _ calendar.Want, show func(string)) (string, error) {
				show("") // macOS asks in a window of its own.
				return "", mac.New(run).Allow(ctx)
			},
		}
	}
	c.accounts = calendar.NewAccounts(dir, secrets, kinds)
	return c
}

// googleApp returns the app that the person has entered. It is none of the settings,
// which agents get.
func (c connectedCalendars) googleApp() (google.App, error) {
	raw, err := c.app.Load()
	if err != nil || raw == "" {
		return google.App{}, err
	}
	var app google.App
	if err := json.Unmarshal([]byte(raw), &app, jsonopt.Read); err != nil {
		return google.App{}, fmt.Errorf("read the app at Google: %w", err)
	}
	return app, nil
}

// calendarSettings is what is connected, and what can be.
//
//ts:export CalendarSettings
type calendarSettings struct {
	Accounts   []calendar.Account   `json:"accounts"`
	Connecting *calendar.Connecting `json:"connecting,omitzero"` // what the person is asked for now
	Mac        bool                 `json:"mac"`                 // this computer is one
	Google     googleAppSettings    `json:"google"`
}

// googleAppSettings is the app of the person at Google, without its secret.
//
//ts:export GoogleAppSettings
type googleAppSettings struct {
	ClientID  string `json:"client_id,omitempty"` // absent when no app is set
	HasSecret bool   `json:"has_secret"`
}

// GetCalendars handles GET /api/calendars. The console asks again while something is
// being connected or read.
func (c connectedCalendars) GetCalendars(w http.ResponseWriter, r *http.Request) {
	// First, so that an account which comes meanwhile is in the answer once or twice, and
	// not left out.
	connecting := c.accounts.Connecting()
	accounts, err := c.accounts.State()
	if err != nil {
		failCalendarsNotRead.Answer(w, r, err)
		return
	}
	app, err := c.googleApp()
	if err != nil {
		failCalendarsNotRead.Answer(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, calendarSettings{
		Accounts: accounts, Connecting: connecting, Mac: c.onMac,
		Google: googleAppSettings{ClientID: app.ClientID, HasSecret: app.ClientSecret != ""},
	})
}

// answer answers a request that changes something with what there is afterwards.
func (c connectedCalendars) answer(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		calendarFailure(err).Answer(w, r, err)
		return
	}
	c.GetCalendars(w, r)
}

func calendarFailure(err error) failure.Failure {
	for known, f := range map[error]failure.Failure{
		calendar.ErrNoSuchAccount: failCalendarNotFound, calendar.ErrConnected: failCalendarConnected,
		calendar.ErrNoSuchKind: failCalendarNoMac, ical.ErrAddress: failCalendarAddress,
	} {
		if errors.Is(err, known) {
			return f
		}
	}
	if f, ok := map[calendar.ProblemCode]failure.Failure{
		calendar.Unreachable: failCalendarUnreachable, calendar.Refused: failCalendarRefused, calendar.NotACalendar: failCalendarNoFile,
		calendar.TooLarge: failCalendarTooLarge, calendar.LocalNetwork: failCalendarLocal, calendar.Limited: failCalendarLimited,
	}[calendar.CodeOf(err)]; ok {
		return f
	}
	return failCalendarsNotSaved
}

type addCalendarRequest struct {
	Address string `json:"address"`
	Name    string `json:"name"` // empty for the one that the calendar has
}

// AddCalendarAddress handles POST /api/calendars/addresses. The address is a secret and
// is in no answer.
func (c connectedCalendars) AddCalendarAddress(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[addCalendarRequest](w, r)
	if !ok {
		return
	}
	address, err := ical.ParseAddress(req.Address)
	if err == nil {
		err = c.accounts.Add(r.Context(), calendar.KindAddress, address, ical.Host(address), req.Name)
	}
	c.answer(w, r, err)
}

// ConnectMacCalendars handles POST /api/calendars/mac. It has macOS ask the person, and
// answers before they have said anything.
func (c connectedCalendars) ConnectMacCalendars(w http.ResponseWriter, r *http.Request) {
	c.answer(w, r, c.accounts.Connect(r.Context(), calendar.KindMac))
}

// ConnectGoogleCalendars handles POST /api/calendars/google. The answer has the page on
// which the person allows it.
func (c connectedCalendars) ConnectGoogleCalendars(w http.ResponseWriter, r *http.Request) {
	if c.hasApp(w, r) {
		c.answer(w, r, c.accounts.Connect(r.Context(), calendar.KindGoogle))
	}
}

// AllowCalendarChanges handles POST /api/calendars/accounts/{id}/changes for an account at
// Google that is only read. The answer has the page on which the person allows changes.
func (c connectedCalendars) AllowCalendarChanges(w http.ResponseWriter, r *http.Request) {
	if c.hasApp(w, r) {
		c.answer(w, r, c.accounts.Allow(r.Context(), r.PathValue("id")))
	}
}

// hasApp reports whether the person can be asked by Google. It answers the request when
// it returns false.
func (c connectedCalendars) hasApp(w http.ResponseWriter, r *http.Request) bool {
	app, err := c.googleApp()
	if err != nil {
		failCalendarsNotRead.Answer(w, r, err)
		return false
	}
	if app.ClientID == "" {
		failCalendarNoApp.Answer(w, r, nil)
		return false
	}
	return true
}

// CancelCalendars handles DELETE /api/calendars/connecting: the person does not want to
// connect it any more, or has read why it did not work.
func (c connectedCalendars) CancelCalendars(w http.ResponseWriter, r *http.Request) {
	c.accounts.Cancel()
	c.GetCalendars(w, r)
}

// SetGoogleApp handles PUT /api/calendars/google/app. Without a client ID there is none
// any more. Without a secret the one of the same client ID stays, as the console does not
// know it. A connection belongs to the app with which it was made and goes on.
func (c connectedCalendars) SetGoogleApp(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[google.App](w, r)
	if !ok {
		return
	}
	app := google.App{ClientID: strings.TrimSpace(req.ClientID), ClientSecret: strings.TrimSpace(req.ClientSecret)}
	if err := c.saveGoogleApp(app); err != nil {
		failCalendarsNotSaved.Answer(w, r, err)
		return
	}
	c.GetCalendars(w, r)
}

func (c connectedCalendars) saveGoogleApp(app google.App) error {
	if app.ClientID == "" {
		return c.app.Delete()
	}
	if app.ClientSecret == "" {
		// One that cannot be read is replaced.
		if before, err := c.googleApp(); err == nil && before.ClientID == app.ClientID {
			app.ClientSecret = before.ClientSecret
		}
	}
	raw, err := json.Marshal(app, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("encode the app at Google: %w", err)
	}
	return c.app.Save(string(raw))
}

type updateCalendarRequest struct {
	Name   string          `json:"name"`   // empty when it stays
	Hidden map[string]bool `json:"hidden"` // by the IDs of the calendars; the others stay as they are
}

// UpdateCalendarAccount handles PATCH /api/calendars/accounts/{id}.
func (c connectedCalendars) UpdateCalendarAccount(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[updateCalendarRequest](w, r)
	if !ok {
		return
	}
	c.answer(w, r, c.accounts.Change(r.PathValue("id"), req.Name, req.Hidden))
}

// RemoveCalendarAccount handles DELETE /api/calendars/accounts/{id}.
func (c connectedCalendars) RemoveCalendarAccount(w http.ResponseWriter, r *http.Request) {
	c.answer(w, r, c.accounts.Remove(r.Context(), r.PathValue("id")))
}

// ReloadCalendars handles POST /api/calendars/reload. It answers when everything was
// read. What could not be read has a problem in the answer.
func (c connectedCalendars) ReloadCalendars(w http.ResponseWriter, r *http.Request) {
	c.answer(w, r, c.accounts.Reload(r.Context()))
}
