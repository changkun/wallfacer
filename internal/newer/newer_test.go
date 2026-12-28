// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package newer_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/oteltest"
)

const tags = "https://github.com/changkun/wallfacer/releases/tag/"

// service stands in for GitHub. It leads whoever asks for the newest release to an
// address, or answers with an error when it has none.
type service struct {
	*httptest.Server

	mu    sync.Mutex
	to    string
	asked []http.Header
}

// newService starts one outside of a bubble of synctest, in which it would keep the time
// from passing.
func newService(t *testing.T, to string) *service {
	t.Helper()
	s := &service{to: to}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.URL.String() != "/releases/latest" {
			t.Errorf("%s is asked for", r.URL)
		}
		s.asked = append(s.asked, r.Header)
		if s.to == "" {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, s.to, http.StatusFound)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *service) leadTo(to string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.to = to
}

func (s *service) requests() []http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

func (s *service) looker(version string) *newer.Looker { return s.lookerFor(version, "") }

func (s *service) lookerFor(version, program string) *newer.Looker {
	return newer.NewLooker(s.URL+"/releases", version, program)
}

// versionOf returns the version that a Looker has found, or empty.
func versionOf(l *newer.Looker) string {
	if found := l.Newer(); found != nil {
		return found.Version
	}
	return ""
}

func TestLooker_FindsOnlyWhatIsNewer(t *testing.T) {
	for name, tt := range map[string]struct {
		running, to, want string
	}{
		"a newer one":                        {"0.8.0", tags + "v0.9.0", "0.9.0"},
		"a newer one, compared as a number":  {"0.9.0", tags + "v0.10.0", "0.10.0"},
		"this one was given with a v":        {"v0.8.0", tags + "v0.9.0", "0.9.0"},
		"the same":                           {"0.9.0", tags + "v0.9.0", ""},
		"an older one":                       {"0.10.0", tags + "v0.9.0", ""},
		"a pre-release":                      {"0.8.0", tags + "v0.9.0-rc.1", ""},
		"the release of this pre-release":    {"0.9.0-rc.1", tags + "v0.9.0", "0.9.0"},
		"a tag that is no version":           {"0.8.0", tags + "nightly", ""},
		"a tag that is part of a longer one": {"0.8.0", tags + "v0.9.0/files", ""},
		"there is no release":                {"0.8.0", "https://github.com/changkun/wallfacer/releases", ""},
		"the service fails":                  {"0.8.0", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newService(t, tt.to)
			synctest.Test(t, func(t *testing.T) {
				l := s.looker(tt.running)
				l.Look(true)
				defer l.Look(false)
				synctest.Wait()
				if got := versionOf(l); got != tt.want {
					t.Errorf("found %q, want %q", got, tt.want)
				}
				if tt.want != "" && l.Newer().Page != s.URL+"/releases/tag/v"+tt.want {
					t.Errorf("its page is %s", l.Newer().Page)
				}
				if got := len(s.requests()); got != 1 {
					t.Errorf("%d requests, want one that follows nothing", got)
				}
			})
		})
	}
}

func TestLooker_AsksOnceADay(t *testing.T) {
	s := newService(t, "")
	synctest.Test(t, func(t *testing.T) {
		l := s.looker("0.8.0")
		l.Look(true)
		defer l.Look(false)
		check := func(when string, requests int, want string) {
			t.Helper()
			synctest.Wait()
			if got := len(s.requests()); got != requests || versionOf(l) != want {
				t.Errorf("%s: %d requests and %q, want %d and %q", when, got, versionOf(l), requests, want)
			}
		}
		check("the service is down", 1, "")
		s.leadTo(tags + "v0.9.0")
		time.Sleep(23 * time.Hour)
		check("before a day is over", 1, "")
		time.Sleep(time.Hour)
		check("a day later", 2, "0.9.0")
		s.leadTo("")
		time.Sleep(24 * time.Hour)
		check("it is down again", 3, "0.9.0")
		s.leadTo(tags + "v0.8.0")
		time.Sleep(24 * time.Hour)
		check("the release was withdrawn", 4, "")
	})
}

// Not even with a trace that goes on at the services that a person uses.
func TestLooker_SaysNothingOfThePerson(t *testing.T) {
	oteltest.Install(t)
	s := newService(t, tags+"v0.9.0")
	synctest.Test(t, func(t *testing.T) {
		l := s.looker("0.8.0")
		l.Look(true)
		defer l.Look(false)
		synctest.Wait()
		sent := maps.Clone(s.requests()[0])
		if sent.Get("User-Agent") != "wallfacer" {
			t.Errorf("the program calls itself %q", sent.Get("User-Agent"))
		}
		sent.Del("User-Agent")
		sent.Del("Connection") // that it is not kept
		if len(sent) != 0 {
			t.Errorf("it also sends %v", sent)
		}
	})
}

func TestLooker_SwitchedOff(t *testing.T) {
	s := newService(t, tags+"v0.9.0")
	synctest.Test(t, func(t *testing.T) {
		l := s.looker("0.8.0")
		l.Look(false)
		l.Look(true)
		l.Look(true)
		synctest.Wait()
		l.Look(false)
		if got := versionOf(l); got != "" {
			t.Errorf("%q is still known", got)
		}
		time.Sleep(72 * time.Hour)
		synctest.Wait()
		if got := len(s.requests()); got != 1 {
			t.Errorf("%d requests, want the one from before", got)
		}
		l.Look(true)
		defer l.Look(false)
		synctest.Wait()
		if got := versionOf(l); got != "0.9.0" {
			t.Errorf("switched on again, it finds %q", got)
		}
	})
}

// Whoever switches it off while the service takes its time does not wait for the answer.
func TestLooker_SwitchedOffWhileItAsks(t *testing.T) {
	asked := make(chan struct{})
	gone := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(asked)
		<-r.Context().Done()
		close(gone)
	}))
	defer slow.Close()
	l := newer.NewLooker(slow.URL, "0.8.0", "")
	l.Look(true)
	<-asked
	l.Look(false)
	<-gone
	if got := versionOf(l); got != "" {
		t.Errorf("found %q", got)
	}
}

func TestLooker_WithoutAVersion(t *testing.T) {
	s := newService(t, tags+"v0.9.0")
	synctest.Test(t, func(t *testing.T) {
		for _, l := range []*newer.Looker{new(newer.Looker), s.looker(""), s.looker("dev")} {
			l.Look(true)
			time.Sleep(48 * time.Hour)
			synctest.Wait()
			if got := versionOf(l); got != "" {
				t.Errorf("found %q", got)
			}
			l.Look(false)
		}
		if got := len(s.requests()); got != 0 {
			t.Errorf("%d requests, want none", got)
		}
	})
}

// An address that cannot be asked is no reason to stop, and none to bother anybody.
func TestLooker_WithoutAService(t *testing.T) {
	for _, address := range []string{"http://127.0.0.1:0", ":no address"} {
		synctest.Test(t, func(t *testing.T) {
			l := newer.NewLooker(address, "0.8.0", "")
			l.Look(true)
			defer l.Look(false)
			synctest.Wait()
			if got := versionOf(l); got != "" {
				t.Errorf("found %q", got)
			}
		})
	}
}
