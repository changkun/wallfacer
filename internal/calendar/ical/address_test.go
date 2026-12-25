// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/ical"
	"latere.ai/x/wallfacer/internal/oteltest"
)

// secret is what no error, log or trace may have in it.
const secret = "private-0123456789abcdef"

// kept is a secret in memory.
type kept string

func (k *kept) Load() (string, error) { return string(*k), nil }
func (k *kept) Save(v string) error   { *k = kept(v); return nil }
func (k *kept) Delete() error         { *k = ""; return nil }

// at returns the calendar at an address.
func at(address string) *ical.Address { return ical.NewAddress(new(kept(address))) }

var christmas = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)

const daily = "UID:1\nDTSTART:20261201T090000Z\nRRULE:FREQ=DAILY\nSUMMARY:Standup"

// serve starts a service that answers each request with handle, on this computer.
func serve(t *testing.T, handle http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(handle)
	t.Cleanup(s.Close)
	return s
}

func TestAddress(t *testing.T) {
	t.Parallel()
	body, asked, unchanged := "X-WR-CALNAME:Work\nX-APPLE-CALENDAR-COLOR:#FF2968\n", 0, 0
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if asked++; r.URL.Path != "/"+secret+"/basic.ics" || r.URL.RawQuery != "a=b" {
			t.Errorf("asked for %s", r.URL)
		}
		if user, password, _ := r.BasicAuth(); user != "ana" || password != "pw" {
			t.Errorf("signed in as %q with %q", user, password)
		}
		tag := fmt.Sprintf(`"%d"`, len(body))
		if r.Header.Get("If-None-Match") == tag {
			unchanged++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", tag)
		_, _ = fmt.Fprint(w, strings.Replace(file(daily), "VERSION:2.0\n", body, 1))
	})
	a := at(strings.Replace(s.URL, "://", "://ana:pw@", 1) + "/" + secret + "/basic.ics?a=b")

	calendars, err := a.Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(calendars) != 1 || calendars[0].Name != "Work" || calendars[0].Color != "#ff2968" || calendars[0].Writable {
		t.Errorf("got %+v", calendars)
	}
	read := func(from time.Time, want ...string) {
		t.Helper()
		events, err := a.Events(t.Context(), calendars[0].ID, from, from.AddDate(0, 0, 1))
		if err != nil {
			t.Fatal(err)
		}
		wantEvents(t, events, want...)
	}
	read(christmas, "Fri 25.12. 09:00 to Fri 25.12. 09:00: Standup, of a series")
	if asked != 1 {
		t.Errorf("asked %d times for one file", asked)
	}
	// Nothing has changed, but there are other days to show.
	if _, err := a.Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	read(christmas.AddDate(0, 0, 1), "Sat 26.12. 09:00 to Sat 26.12. 09:00: Standup, of a series")
	if unchanged != 1 {
		t.Errorf("the file was read again %d times", asked-unchanged-1)
	}
	body = "X-WR-CALNAME:Other work\n"
	if calendars, err = a.Calendars(t.Context()); err != nil || calendars[0].Name != "Other work" {
		t.Errorf("got %+v, %v after a change", calendars, err)
	}
}

func TestAddress_WithoutAName(t *testing.T) {
	t.Parallel()
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, file(daily)) })
	calendars, err := at(s.URL).Calendars(t.Context())
	if err != nil || calendars[0].Name != "127.0.0.1" {
		t.Errorf("got %+v, %v, want the name of the service", calendars, err)
	}
}

// The addresses of Google say whose calendar it is, and so which answer counts.
func TestAddress_WhoseCalendarItIs(t *testing.T) {
	t.Parallel()
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, file("UID:1\nDTSTART:20261225T090000Z\nSUMMARY:x\nATTENDEE;PARTSTAT=DECLINED:mailto:ana@example.com"))
	})
	events, err := at(s.URL+"/calendar/ical/ana%40example.com/"+secret+"/basic.ics").Events(t.Context(), "", christmas, christmas.AddDate(0, 0, 1))
	if err != nil || len(events) != 1 || !events[0].People[0].Me {
		t.Errorf("got %+v, %v", events, err)
	}
}

// wantProblem fails unless err has the code and nothing of the address.
func wantProblem(t *testing.T, err error, code calendar.ProblemCode) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want %s", code)
		return
	}
	if calendar.CodeOf(err) != code {
		t.Errorf("got %s (%v), want %s", calendar.CodeOf(err), err, code)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("the error has the address in it: %v", err)
	}
}

func TestAddress_Problems(t *testing.T) {
	t.Parallel()
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + secret + "/loop":
			http.Redirect(w, r, r.URL.Path, http.StatusFound)
		case "/" + secret + "/page":
			_, _ = fmt.Fprint(w, "<html>Sign in</html>")
		case "/" + secret + "/large":
			_, _ = fmt.Fprint(w, "BEGIN:VCALENDAR\n")
			for range 21 {
				_, _ = fmt.Fprint(w, strings.Repeat("X:"+strings.Repeat("x", 61)+"\n", 1<<14))
			}
		case "/" + secret + "/cut":
			w.Header().Set("Content-Length", "1000")
			_, _ = fmt.Fprint(w, "BEGIN:VCALENDAR\n")
		case "/" + secret + "/nowhere":
			w.Header().Set("Location", "https://%zz/"+secret)
			w.WriteHeader(http.StatusFound)
		case "/" + secret + "/unencrypted":
			http.Redirect(w, r, "http://10.0.0.7/"+secret, http.StatusFound)
		case "/" + secret + "/local":
			http.Redirect(w, r, "https://10.0.0.7/"+secret, http.StatusFound)
		default:
			var status int
			_, _ = fmt.Sscanf(r.URL.Path, "/"+secret+"/%d", &status)
			w.WriteHeader(status)
		}
	})
	for path, code := range map[string]calendar.ProblemCode{
		"401": calendar.Refused, "403": calendar.Refused, "404": calendar.Refused, "410": calendar.Refused,
		"429": calendar.Limited, "500": calendar.Unreachable, "503": calendar.Unreachable, "204": calendar.Unreachable,
		"loop": calendar.Unreachable, "page": calendar.NotACalendar, "large": calendar.TooLarge, "cut": calendar.Unreachable,
		"nowhere": calendar.Unreachable, "unencrypted": calendar.Unreachable, "local": calendar.LocalNetwork,
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			a := at(s.URL + "/" + secret + "/" + path)
			_, err := a.Calendars(t.Context())
			wantProblem(t, err, code)
			_, err = a.Events(t.Context(), "", christmas, christmas)
			wantProblem(t, err, code)
		})
	}
	gone := httptest.NewServer(nil)
	gone.Close()
	_, err := at(gone.URL + "/" + secret).Calendars(t.Context())
	wantProblem(t, err, calendar.Unreachable)
	_, err = at("").Calendars(t.Context())
	wantProblem(t, err, calendar.NotKept)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = at(s.URL + "/" + secret + "/200").Calendars(ctx)
	wantProblem(t, err, calendar.Unreachable)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want one that says that it was ended", err)
	}
}

// What was read last is still there when the service cannot be reached.
func TestAddress_AfterAProblem(t *testing.T) {
	t.Parallel()
	status := http.StatusOK
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, file(daily))
	})
	a := at(s.URL)
	if _, err := a.Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	status = http.StatusBadGateway
	if _, err := a.Calendars(t.Context()); err == nil {
		t.Error("no error from a service that has a fault")
	}
	events, err := a.Events(t.Context(), "", christmas, christmas.AddDate(0, 0, 1))
	if err != nil || len(events) != 1 {
		t.Errorf("got %d events, %v", len(events), err)
	}
}

func TestAddress_InTheLocalNetwork(t *testing.T) {
	t.Parallel()
	for _, host := range []string{
		"10.0.0.7", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.100.100.100", "0.0.0.0", "255.255.255.255", "224.0.0.1",
		"[::]", "[fd00::1]", "[fe80::1]", "[fec0::1]", "[::ffff:10.0.0.7]", "[::ffff:100.100.100.100]", "[::10.0.0.7]", "[64:ff9b::a00:7]", "[2002:a00:7::1]",
	} {
		_, err := at("https://" + host + "/" + secret).Calendars(t.Context())
		wantProblem(t, err, calendar.LocalNetwork)
	}
}

// Whoever owns a name decides where it leads to, and can change it after a check.
func TestAddress_WithANameThatLeadsIntoTheLocalNetwork(t *testing.T) {
	asked := false
	s := serve(t, func(http.ResponseWriter, *http.Request) { asked = true })
	port := s.Listener.Addr().(*net.TCPAddr).Port
	for _, ip := range [][4]byte{{127, 0, 0, 1}, {192, 168, 1, 1}} {
		everyNameIs(t, ip)
		_, err := at(fmt.Sprintf("https://calendar.example.com:%d/%s", port, secret)).Calendars(t.Context())
		wantProblem(t, err, calendar.LocalNetwork)
	}
	if asked {
		t.Error("a service of this computer was asked")
	}
}

// everyNameIs has a server for names answer all of them with one address, until the
// test ends.
func everyNameIs(t *testing.T, ip [4]byte) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if err := m.Unpack(buf[:n]); err != nil {
				continue
			}
			m.Response, m.Additionals = true, nil
			if q := m.Questions[0]; q.Type == dnsmessage.TypeA {
				m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class}, Body: &dnsmessage.AResource{A: ip}}}
			}
			if answer, err := m.Pack(); err == nil {
				_, _ = conn.WriteTo(answer, from)
			}
		}
	}()
	before := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", conn.LocalAddr().String())
	}}
	t.Cleanup(func() {
		net.DefaultResolver = before
		_ = conn.Close()
		<-done
	})
}

func TestAddress_IsInNoTrace(t *testing.T) {
	rec := oteltest.Install(t)
	s := oteltest.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+secret {
			t.Errorf("asked for %s", r.URL)
		}
		_, _ = fmt.Fprint(w, file(daily))
	}))
	if _, err := at(strings.Replace(s.URL, "://", "://ana:"+secret+"@", 1) + "/" + secret + "?key=" + secret).Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.RequireTraceparent(t)
	if len(rec.Ended()) == 0 {
		t.Fatal("the request is in no trace")
	}
	for _, span := range rec.Ended() {
		if said := fmt.Sprint(span.Name(), span.Attributes(), span.Events(), span.Status()); strings.Contains(said, secret) {
			t.Errorf("the trace has the address: %s", said)
		}
	}
}

func TestParseAddress(t *testing.T) {
	t.Parallel()
	for _, address := range [][2]string{
		{" https://calendar.example.com/a%40b/x.ics?k=1 \n", "https://calendar.example.com/a%40b/x.ics?k=1"},
		{"webcal://p1.example.com/published/2/x", "https://p1.example.com/published/2/x"},
		{"webcals://example.com/x", "https://example.com/x"},
		{"http://127.0.0.1:8080/x.ics", "http://127.0.0.1:8080/x.ics"},
		{"http://localhost/x.ics", "http://localhost/x.ics"},
		{"http://[::1]:80/x.ics", "http://[::1]:80/x.ics"},
		{"http://calendar.example.com/x.ics", ""},
		{"http://192.168.1.1/x.ics", ""},
		{"calendar.example.com/x.ics", ""},
		{"file:///home/ana/x.ics", ""},
		{"https:///x.ics", ""},
		{"https://%zz/" + secret, ""},
		{"", ""},
	} {
		in, want := address[0], address[1]
		got, err := ical.ParseAddress(in)
		if got != want || (want == "") != errors.Is(err, ical.ErrAddress) {
			t.Errorf("%s: got %q, %v, want %q", in, got, err, want)
		}
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("the error has the address in it: %v", err)
		}
	}
	if got := ical.Host("https://ana:pw@calendar.example.com:8443/" + secret); got != "calendar.example.com" {
		t.Errorf("shown as %q", got)
	}
}
