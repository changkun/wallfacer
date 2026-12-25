// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package google

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/schedule"
)

const (
	pageOfCalendars = 250  // the most that Google gives at once
	pageOfEvents    = 2500 // too
	maxPages        = 4    // of the events of one calendar
)

// Calendars are the calendars of the Google account that a person has connected.
type Calendars struct {
	service Service
	kept    calendar.Keeper

	mu      sync.Mutex
	token   string // for the requests, and only in memory
	until   time.Time
	changes bool // the person has allowed them, as is known with the token
}

var _ calendar.Writer = (*Calendars)(nil)

// New returns the calendars of the account whose connection, as [SignIn] returned it,
// is in kept.
func New(service Service, kept calendar.Keeper) *Calendars {
	return &Calendars{service: service, kept: kept}
}

// listEntry is an entry of the list of calendars.
type listEntry struct {
	ID              string `json:"id"`
	Summary         string `json:"summary"`
	SummaryOverride string `json:"summaryOverride"` // the name that the person gave to it
	BackgroundColor string `json:"backgroundColor"`
	AccessRole      string `json:"accessRole"`
	Primary         bool   `json:"primary"`
	Selected        bool   `json:"selected"` // it is shown in Google Calendar
}

// Calendars implements [calendar.Source].
func (c *Calendars) Calendars(ctx context.Context) ([]calendar.Calendar, error) {
	// Of a calendar that is shared only as free or busy there is nothing to show.
	query := url.Values{"maxResults": {strconv.Itoa(pageOfCalendars)}, "minAccessRole": {"reader"}}
	entries, err := pages[listEntry](ctx, c, "/users/me/calendarList", query)
	if err != nil {
		return nil, err
	}
	account := ""
	if i := slices.IndexFunc(entries, func(e listEntry) bool { return e.Primary }); i >= 0 {
		account = entries[i].ID // the address of the person
	}
	c.mu.Lock()
	changes := c.changes
	c.mu.Unlock()
	all := make([]calendar.Calendar, 0, len(entries))
	for _, e := range entries {
		mine := e.AccessRole == "owner" // those of others are not in the right to change events
		all = append(all, calendar.Calendar{
			ID: e.ID, Account: account, Name: cmp.Or(e.SummaryOverride, e.Summary, e.ID), Color: e.BackgroundColor,
			Hidden: !e.Selected && !e.Primary, Writable: mine && changes, OnlyRead: mine && !changes,
		})
	}
	return all, nil
}

// event is one of Google. A list has a series as its occurrences.
type event struct {
	ID                string     `json:"id"`
	RecurringEventID  string     `json:"recurringEventId"` // that of the series, of an occurrence
	ETag              string     `json:"etag"`
	Recurrence        []string   `json:"recurrence"` // of a series
	ICalUID           string     `json:"iCalUID"`
	Status            string     `json:"status"`
	EventType         string     `json:"eventType"`
	HTMLLink          string     `json:"htmlLink"`
	Summary           string     `json:"summary"`
	Description       string     `json:"description"`
	Location          string     `json:"location"`
	Start             when       `json:"start"`
	End               when       `json:"end"`
	OriginalStartTime *when      `json:"originalStartTime"` // of an occurrence
	Organizer         attendee   `json:"organizer"`
	Attendees         []attendee `json:"attendees"`
	AttendeesOmitted  bool       `json:"attendeesOmitted"`
	Locked            bool       `json:"locked"`
	HangoutLink       string     `json:"hangoutLink"`
	ConferenceData    struct {
		EntryPoints []struct {
			Type string `json:"entryPointType"`
			URI  string `json:"uri"`
		} `json:"entryPoints"`
	} `json:"conferenceData"`
}

// eventFields are those of them that are asked for in a list.
const eventFields = "nextPageToken,items(id,iCalUID,status,eventType,htmlLink,summary,description,location,start,end,originalStartTime," +
	"organizer,attendees(email,displayName,self,resource,responseStatus),attendeesOmitted,locked,hangoutLink,conferenceData/entryPoints(entryPointType,uri))"

type when struct {
	Date     string    `json:"date"` // of a whole day
	DateTime time.Time `json:"dateTime,omitzero"`
	TimeZone string    `json:"timeZone"`
}

type attendee struct {
	Email          string `json:"email"`
	DisplayName    string `json:"displayName"`
	Self           bool   `json:"self"`
	Resource       bool   `json:"resource"`
	ResponseStatus string `json:"responseStatus"`
}

// Events implements [calendar.Source].
func (c *Calendars) Events(ctx context.Context, id string, from, to time.Time) ([]calendar.Event, error) {
	items, err := pages[event](ctx, c, "/calendars/"+url.PathEscape(id)+"/events", url.Values{
		"singleEvents": {"true"}, "orderBy": {"startTime"}, "maxResults": {strconv.Itoa(pageOfEvents)}, "fields": {eventFields},
		"timeMin": {from.Format(time.RFC3339)}, "timeMax": {to.Format(time.RFC3339)},
	})
	if err != nil {
		return nil, err
	}
	all := make([]calendar.Event, 0, len(items))
	for _, item := range items {
		// Where somebody works on a day is an event for Google, and one for every day.
		if item.Status == "cancelled" || item.EventType == "workingLocation" {
			continue
		}
		e, err := item.read(from.Location())
		if err != nil {
			return nil, fmt.Errorf("google: the time of an event: %w", err)
		}
		all = append(all, e)
	}
	return calendar.Clean(all, from, to), nil
}

func (e event) read(here *time.Location) (calendar.Event, error) {
	start, err := e.Start.in(here)
	if err != nil {
		return calendar.Event{}, err
	}
	end, err := e.End.in(here)
	if err != nil {
		return calendar.Event{}, err
	}
	out := calendar.Event{
		UID: e.ICalUID, Start: start, End: end, AllDay: e.Start.Date != "",
		Title: e.Summary, Place: e.Location, Text: e.Description, Call: e.call(), Link: e.HTMLLink,
		Fixed: e.fixed(),
	}
	if out.Fixed == "" {
		out.ID = e.ID
	}
	if e.OriginalStartTime != nil {
		at, err := e.OriginalStartTime.in(here)
		if err != nil {
			return calendar.Event{}, err
		}
		out.Occurrence = &at
	}
	var people []calendar.Person
	for _, a := range e.Attendees {
		if !a.Resource {
			people = append(people, a.read())
		}
	}
	out.People = calendar.WithHost(e.Organizer.read(), people)
	return out, nil
}

// in returns the time here. Google writes the days of a whole day without a zone.
func (w when) in(here *time.Location) (time.Time, error) {
	if w.Date != "" {
		return time.ParseInLocation(time.DateOnly, w.Date, here)
	}
	if w.DateTime.IsZero() {
		return time.Time{}, errors.New("there is none")
	}
	return w.DateTime.In(here), nil
}

// fixed says why the event is not one that can be changed. A room is a guest too.
func (e event) fixed() calendar.Fixed {
	switch {
	case e.EventType != "" && e.EventType != "default", e.Locked:
		return calendar.SpecialKind
	case !e.Organizer.Self, e.AttendeesOmitted, slices.ContainsFunc(e.Attendees, func(a attendee) bool { return !a.Self }):
		return calendar.WithOthers
	}
	return ""
}

func (e event) call() string {
	for _, p := range e.ConferenceData.EntryPoints {
		if p.Type == "video" { // the others are telephone numbers
			return p.URI
		}
	}
	return e.HangoutLink
}

func (a attendee) read() calendar.Person {
	p := calendar.Person{Name: a.DisplayName, Email: a.Email, Me: a.Self}
	switch answer := calendar.Answer(a.ResponseStatus); answer {
	case calendar.Accepted, calendar.Declined, calendar.Tentative:
		p.Answer = answer
	}
	return p
}

// pages returns the items of a list, which Google gives in pages.
func pages[T any](ctx context.Context, c *Calendars, path string, query url.Values) ([]T, error) {
	var all []T
	for range maxPages {
		var page struct {
			Items []T    `json:"items"`
			Next  string `json:"nextPageToken"`
		}
		if err := c.get(ctx, path+"?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if page.Next == "" {
			break
		}
		query.Set("pageToken", page.Next)
	}
	return all, nil
}

// get reads what is at a path of the API.
func (c *Calendars) get(ctx context.Context, path string, out any) error {
	status, body, err := c.ask(ctx, request{method: http.MethodGet, path: path})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return refusal(status, body)
	}
	if err := json.Unmarshal(body, out, jsonopt.Read); err != nil {
		return fmt.Errorf("google: read the answer: %w", err)
	}
	return nil
}

// request is what the API is asked.
type request struct {
	method, path string
	body         map[string]any // nil for none
	ifMatch      string         // the state in which the thing at path has to be
}

// ask sends a request with a token. One can end before its time, and then nothing was
// done, so the API is asked once more with a new one.
func (c *Calendars) ask(ctx context.Context, r request) (status int, body []byte, err error) {
	token, err := c.accessToken(ctx, "")
	if err != nil {
		return 0, nil, err
	}
	status, body, err = c.askWith(ctx, token, r)
	if err == nil && status == http.StatusUnauthorized {
		if token, err = c.accessToken(ctx, token); err != nil {
			return 0, nil, err
		}
		status, body, err = c.askWith(ctx, token, r)
	}
	return status, body, err
}

func (c *Calendars) askWith(ctx context.Context, token string, r request) (status int, body []byte, err error) {
	var raw []byte
	if r.body != nil {
		if raw, err = json.Marshal(r.body, jsonopt.Write); err != nil {
			return 0, nil, fmt.Errorf("google: encode the request: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.method, c.service.API+r.path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, fmt.Errorf("google: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.ifMatch != "" {
		req.Header.Set("If-Match", r.ifMatch)
	}
	if status, body, err = send(req); err != nil {
		err = fmt.Errorf("%w: %w", errSent, err)
	}
	return status, body, err
}

// errSent is in the error of a request that was sent, or about to be, and has no answer.
var errSent = errors.New("google: there is no answer")

// refusal returns the error in an answer of the API.
func refusal(status int, body []byte) error {
	var answer struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	// One that is no JSON is told by its status.
	_ = json.Unmarshal(body, &answer, jsonopt.Read)
	reason := ""
	if len(answer.Error.Errors) > 0 {
		reason = answer.Error.Errors[0].Reason
	}
	code := calendar.Failed
	switch {
	case reason == "accessNotConfigured":
		code = calendar.APIOff
	case reason == "insufficientPermissions":
		code = calendar.Denied
	case status == http.StatusTooManyRequests, slices.Contains([]string{"rateLimitExceeded", "userRateLimitExceeded", "quotaExceeded"}, reason):
		code = calendar.Limited
	case status == http.StatusUnauthorized:
		code = calendar.Ended
	case status == http.StatusNotFound:
		code = calendar.Refused
	case status >= http.StatusInternalServerError:
		code = calendar.Unreachable
	}
	return &calendar.Error{Code: code, Err: fmt.Errorf("google: status %d, %.50q", status, reason)}
}

// accessToken returns a token for a request, and never the one that Google did not
// accept.
func (c *Calendars) accessToken(ctx context.Context, refused string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := schedule.Clock{}.Now()
	if c.token != "" && c.token != refused && now.Before(c.until) {
		return c.token, nil
	}
	g, err := c.grant()
	if err != nil {
		return "", err
	}
	got, err := askForTokens(ctx, c.service, g.App, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {g.RefreshToken}})
	if err != nil {
		return "", err
	}
	if got.RefreshToken != "" && got.RefreshToken != g.RefreshToken {
		g.RefreshToken = got.RefreshToken
		raw, err := g.encode()
		if err == nil {
			err = c.kept.Save(raw)
		}
		if err != nil {
			return "", &calendar.Error{Code: calendar.NotKept, Err: fmt.Errorf("google: keep the connection: %w", err)}
		}
	}
	c.changes = g.Changes
	// A minute less, for the time that a request takes.
	c.token, c.until = got.AccessToken, now.Add(time.Duration(got.ExpiresIn)*time.Second-time.Minute)
	return c.token, nil
}

func (c *Calendars) grant() (grant, error) {
	raw, err := c.kept.Load()
	if err != nil {
		return grant{}, &calendar.Error{Code: calendar.NotKept, Err: fmt.Errorf("google: load the connection: %w", err)}
	}
	var g grant
	if err := json.Unmarshal([]byte(raw), &g, jsonopt.Read); err != nil || g.RefreshToken == "" {
		return grant{}, &calendar.Error{Code: calendar.NotKept, Err: errors.New("google: the connection is not kept any more")}
	}
	return g, nil
}

// End tells Google that the connection is not used any more. It ends every connection
// of the person with this app.
func (c *Calendars) End(ctx context.Context) error {
	g, err := c.grant()
	if err != nil {
		return err
	}
	status, _, err := post(ctx, c.service.Revoke, url.Values{"token": {g.RefreshToken}})
	if err != nil {
		return err
	}
	// 400 is for one that has ended already.
	if status != http.StatusOK && status != http.StatusBadRequest {
		return fmt.Errorf("google: end the connection: status %d", status)
	}
	return nil
}
