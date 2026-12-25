// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

const (
	maxFile      = 20 << 20 // bytes, once it is unpacked
	maxRedirects = 5
	patience     = 30 * time.Second // for a whole file
)

// ErrAddress means that a text is no address that a calendar is read from.
var ErrAddress = errors.New("ical: not an https address")

var (
	errTooLarge     = &calendar.Error{Code: calendar.TooLarge, Err: errors.New("ical: the file is too large")}
	errLocalNetwork = &calendar.Error{Code: calendar.LocalNetwork, Err: errLocal}
)

// ParseAddress returns the address in the text of a person. Services write webcal in
// place of https so that the browser opens a program for calendars. Without
// encryption an address can only be one of this computer.
func ParseAddress(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil { // It has the address in it, which is a secret.
		return "", ErrAddress
	}
	if u.Scheme == "webcal" || u.Scheme == "webcals" {
		u.Scheme = "https"
	}
	if !allowed(u, isThisComputer(u.Hostname())) {
		return "", ErrAddress
	}
	return u.String(), nil
}

// allowed reports whether a file may be read at u. here says that the person gave an
// address of this computer.
func allowed(u *url.URL, here bool) bool {
	return u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http" && here && isThisComputer(u.Hostname()))
}

func isThisComputer(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.Unmap().IsLoopback()
}

// Host returns the part of an address that is no secret, to show which one it is.
func Host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// An Address is the calendar in the file at an address. The address is a secret:
// whoever has it can read the calendar. So it is in no error, no log and no trace.
//
// Calendars asks for the file. Events answers from what it has read then, or asks when
// that has not happened yet.
type Address struct {
	kept calendar.Keeper

	mu   sync.Mutex
	from string // the address of the file
	file *File  // nil when none was read
	etag string // with which the service knows whether the file has changed
}

var _ calendar.Source = (*Address)(nil)

// NewAddress returns the calendar at the address that kept has.
func NewAddress(kept calendar.Keeper) *Address { return &Address{kept: kept} }

// theCalendar is the ID of the only one in a file.
const theCalendar = "calendar"

// Calendars implements [calendar.Source].
func (a *Address) Calendars(ctx context.Context) ([]calendar.Calendar, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.refresh(ctx); err != nil {
		return nil, err
	}
	return []calendar.Calendar{{ID: theCalendar, Name: cmp.Or(a.file.Name, Host(a.from)), Color: a.file.Color}}, nil
}

// Events implements [calendar.Source].
func (a *Address) Events(ctx context.Context, _ string, from, to time.Time) ([]calendar.Event, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file == nil {
		if err := a.refresh(ctx); err != nil {
			return nil, err
		}
	}
	return a.file.Events(from, to), nil
}

// refresh reads the file when it is another one than before. The caller holds mu.
func (a *Address) refresh(ctx context.Context) error {
	address, err := a.kept.Load()
	if err != nil {
		return &calendar.Error{Code: calendar.NotKept, Err: fmt.Errorf("ical: load the address: %w", err)}
	}
	if address == "" {
		return &calendar.Error{Code: calendar.NotKept, Err: errors.New("ical: the address is not kept any more")}
	}
	if address != a.from {
		a.from, a.file, a.etag = address, nil, ""
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	data, etag, err := fetch(ctx, address, a.etag)
	if err != nil {
		return err
	}
	if data == nil && a.file != nil {
		return nil
	}
	f, err := Parse(data)
	if err != nil {
		return err
	}
	if owner := ownerIn(address); owner != "" {
		f.Owner = owner
	}
	a.file, a.etag = f, etag
	return nil
}

// ownerIn returns the email address in the path of Google's addresses, or "":
// /calendar/ical/ana%40example.com/private-…/basic.ics.
func ownerIn(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	rest, isGoogle := strings.CutPrefix(u.Path, "/calendar/ical/")
	owner, _, _ := strings.Cut(rest, "/")
	if !isGoogle || !strings.Contains(owner, "@") {
		return ""
	}
	return owner
}

// fetch reads the file at an address. The data is nil when it is still the one with
// the etag.
//
// The requests are made without an http.Client, whose errors have the address in them,
// and which tells each page that it is led to where it came from.
func fetch(ctx context.Context, address, etag string) (data []byte, newTag string, err error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, "", ErrAddress
	}
	here := isThisComputer(u.Hostname())
	t := newTransport(here)
	for range maxRedirects + 1 {
		if !allowed(u, here) {
			return nil, "", &calendar.Error{Code: calendar.Unreachable, Err: errors.New("ical: led to an address without encryption")}
		}
		// The dialer has the last word. But a computer without IPv6 does not get that far,
		// and would say something else about such an address.
		if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !mayAsk(ip, here) {
			return nil, "", errLocalNetwork
		}
		resp, err := ask(ctx, t, u, etag)
		if err != nil {
			return nil, "", err
		}
		next, data, err := answer(resp, u)
		_ = resp.Body.Close() // it was read, or is of no use
		if next == nil {
			return data, resp.Header.Get("ETag"), err
		}
		u = next
	}
	return nil, "", &calendar.Error{Code: calendar.Unreachable, Err: errors.New("ical: led from one address to the next without an end")}
}

func ask(ctx context.Context, t http.RoundTripper, u *url.URL, etag string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "", nil)
	if err != nil {
		return nil, fmt.Errorf("ical: %w", err)
	}
	req.URL, req.Host = u, u.Host
	req.Header.Set("Accept", "text/calendar, */*;q=0.1")
	req.Header.Set("User-Agent", "Wallfacer")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if u.User != nil {
		password, _ := u.User.Password()
		req.SetBasicAuth(u.User.Username(), password)
	}
	resp, err := t.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if errors.Is(err, errLocal) {
		return nil, errLocalNetwork
	}
	return nil, &calendar.Error{Code: calendar.Unreachable, Err: fmt.Errorf("ical: ask for the file: %w", err)}
}

// answer returns where a response leads to, or what it has. The data is nil when the
// file has not changed.
func answer(resp *http.Response, u *url.URL) (next *url.URL, data []byte, err error) {
	failed := func(code calendar.ProblemCode) error {
		return &calendar.Error{Code: code, Err: fmt.Errorf("ical: the service answers %d", resp.StatusCode)}
	}
	switch resp.StatusCode {
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
		if err != nil {
			return nil, nil, &calendar.Error{Code: calendar.Unreachable, Err: fmt.Errorf("ical: read the file: %w", err)}
		}
		if len(data) > maxFile {
			return nil, nil, errTooLarge
		}
		return nil, data, nil // not nil: io.ReadAll returns an empty slice for nothing
	case http.StatusNotModified:
		return nil, nil, nil
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		to, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || to.String() == "" {
			return nil, nil, failed(calendar.Unreachable)
		}
		return u.ResolveReference(to), nil, nil
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return nil, nil, failed(calendar.Refused)
	case http.StatusTooManyRequests:
		return nil, nil, failed(calendar.Limited)
	}
	return nil, nil, failed(calendar.Unreachable)
}
