// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package production

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/loopback"
)

const (
	sentryHost = "https://sentry.io"
	// sentryDays is how long ago a fault may have happened last.
	sentryDays = "14d"
	// largest is how much of an answer is read. An event can have the variables of every
	// frame.
	largest = 8 << 20
)

// asSentry returns the source for the service, or a [FieldError]. The address of a page
// there says the organization and the project, so it can be entered in place of them.
func (s Source) asSentry() (Source, error) {
	of := Source{ID: s.ID, Kind: s.Kind, Since: s.Since, Address: s.Address, Organization: s.Organization, Project: s.Project, Environment: s.Environment}
	if u, err := url.Parse(of.Organization); err == nil && u.Host != "" {
		of.readPage(u)
	}
	if of.Address != "" {
		u, err := url.Parse(of.Address)
		if err != nil || u.Hostname() == "" || u.User != nil || !encrypted(u) {
			return of, &FieldError{"address"}
		}
		of.Address = u.Scheme + "://" + u.Host
	}
	if of.Organization == "" || strings.ContainsAny(of.Organization, "/?# ") {
		return of, &FieldError{"organization"}
	}
	return of, nil
}

// encrypted reports whether nobody on the way can read the key, which goes there with every
// question.
func encrypted(u *url.URL) bool {
	return u.Scheme == "https" || u.Scheme == "http" && loopback.Host(u.Hostname())
}

// readPage takes what it needs from the address of a page of the service, such as
// https://acme.sentry.io/issues/?project=12 or https://sentry.io/organizations/acme/.
func (s *Source) readPage(u *url.URL) {
	s.Organization = ""
	if name, public := strings.CutSuffix(u.Host, ".sentry.io"); public && name != "us" && name != "de" {
		s.Organization = name
	} else if u.Host != "sentry.io" && s.Address == "" {
		s.Address = u.Scheme + "://" + u.Host
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, part := range parts[:len(parts)-1] {
		switch part {
		case "organizations":
			s.Organization = parts[i+1]
		case "projects":
			s.Project = cmp.Or(s.Project, parts[i+1])
		}
	}
	s.Project = cmp.Or(s.Project, u.Query().Get("project"))
}

// sentry asks the service with the key of the person, which only has to read.
type sentry struct {
	Source
	key string
}

func (s sentry) read(ctx context.Context) ([]Fault, error) {
	query := url.Values{"query": {"is:unresolved"}, "statsPeriod": {sentryDays}, "sort": {"date"}, "limit": {strconv.Itoa(atMost)}}
	if s.Project != "" {
		query.Set("project", s.Project)
	}
	if s.Environment != "" {
		query.Set("environment", s.Environment)
	}
	var issues []struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		Count     string    `json:"count"`
		UserCount int       `json:"userCount"`
		FirstSeen time.Time `json:"firstSeen"`
		LastSeen  time.Time `json:"lastSeen"`
		Permalink string    `json:"permalink"`
	}
	if err := s.get(ctx, "/issues/?"+query.Encode(), &issues); err != nil {
		return nil, err
	}
	all := make([]Fault, 0, len(issues))
	for _, i := range issues {
		count, _ := strconv.Atoi(i.Count) // a number that is none is not shown
		all = append(all, Fault{ID: i.ID, Title: i.Title, Count: count, People: i.UserCount, First: i.FirstSeen, Last: i.LastSeen, URL: i.Permalink})
	}
	return shortened(all, time.Now()), nil
}

func (s sentry) try(ctx context.Context) error {
	_, err := s.read(ctx)
	return err
}

// more adds the first release and the places in the code, which the list does not have.
// Without an event there are no places.
func (s sentry) more(ctx context.Context, f Fault) (Fault, error) {
	var issue struct {
		FirstRelease *struct {
			Version string `json:"version"`
		} `json:"firstRelease"`
	}
	path := "/issues/" + url.PathEscape(f.ID) + "/"
	if err := s.get(ctx, path, &issue); err != nil {
		return f, err
	}
	if issue.FirstRelease != nil {
		f.Release = issue.FirstRelease.Version
	}
	var event sentryEvent
	if err := s.get(ctx, path+"events/latest/", &event); err != nil && ProblemOf(err) != NotFound {
		return f, err
	}
	f.At = event.places()
	return f, nil
}

// sentryEvent is what is read of an event: nothing about the person it happened to, their
// request or what they did before.
type sentryEvent struct {
	Entries []struct {
		Type string `json:"type"`
		Data struct {
			Values []struct {
				Stacktrace *struct {
					Frames []sentryFrame `json:"frames"`
				} `json:"stacktrace"`
			} `json:"values"`
		} `json:"data"`
	} `json:"entries"`
}

type sentryFrame struct {
	Filename string `json:"filename"`
	LineNo   int    `json:"lineNo"`
	InApp    bool   `json:"inApp"`
}

// places returns where the last exception was, the innermost place first. The service
// lists the outermost first. Those of libraries are left out when it knows them.
func (e sentryEvent) places() []string {
	var frames []sentryFrame
	for _, entry := range e.Entries {
		if entry.Type != "exception" {
			continue
		}
		for _, value := range entry.Data.Values {
			if value.Stacktrace != nil && len(value.Stacktrace.Frames) > 0 {
				frames = value.Stacktrace.Frames
			}
		}
	}
	if slices.ContainsFunc(frames, func(f sentryFrame) bool { return f.InApp }) {
		frames = slices.DeleteFunc(frames, func(f sentryFrame) bool { return !f.InApp })
	}
	var places []string
	for _, f := range slices.Backward(frames) {
		if f.Filename != "" && f.LineNo > 0 && len(places) < placesKept {
			places = append(places, f.Filename+":"+strconv.Itoa(f.LineNo))
		}
	}
	return places
}

// services asks a service. An answer that leads to another address would have the key sent
// there, so it is not followed.
var services = &http.Client{
	Timeout:       answersIn,
	Transport:     otel.Transport(nil),
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// get asks for path below the organization.
func (s sentry) get(ctx context.Context, path string, into any) error {
	address := cmp.Or(s.Address, sentryHost) + "/api/0/organizations/" + url.PathEscape(s.Organization) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return problem(NoAnswer, "%w", err) // it was checked when it was saved
	}
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Accept", "application/json")
	resp, err := services.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return problem(NoAnswer, "%w", err)
	}
	defer func() { _ = resp.Body.Close() }() // it was only read
	if resp.StatusCode != http.StatusOK {
		return answered(resp)
	}
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, largest), into, jsonopt.Read); err != nil {
		// The answer is not in the error, because it can have data of users.
		return problem(NotRead, "the answer to %s is not what it should be", strings.SplitN(path, "?", 2)[0])
	}
	return nil
}

// answered returns the problem that a status stands for.
func answered(resp *http.Response) error {
	of := problem(NoAnswer, "status %d", resp.StatusCode)
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		of.Problem = Refused
	case http.StatusNotFound:
		of.Problem = NotFound
	case http.StatusTooManyRequests:
		of.Problem = Limited
		of.Again = time.Now().Add(time.Minute)
		if at, err := strconv.ParseInt(resp.Header.Get("X-Sentry-Rate-Limit-Reset"), 10, 64); err == nil {
			of.Again = time.Unix(at, 0)
		}
	}
	return of
}

// IsWebPage reports whether text is the address of a page that a browser can open.
func IsWebPage(text string) bool {
	u, err := url.Parse(text)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// newestFirst sorts by when they happened last.
func newestFirst(all []Fault) []Fault {
	slices.SortStableFunc(all, func(a, b Fault) int { return b.Last.Compare(a.Last) })
	return all
}
