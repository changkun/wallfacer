// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package production_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/production/productiontest"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) {
	// The addresses of these tests are on this computer, or nowhere.
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy"} {
		_ = os.Unsetenv(name)
	}
	os.Exit(m.Run())
}

// keys are the keys of a computer, by source.
type keys struct {
	mu   sync.Mutex
	kept map[string]string
}

type key struct {
	keys *keys
	name string
}

func (k *keys) of(name string) production.Keeper { return key{k, name} }

func (k key) Load() (string, error) {
	k.keys.mu.Lock()
	defer k.keys.mu.Unlock()
	return k.keys.kept[k.name], nil
}

func (k key) Save(value string) error {
	k.keys.mu.Lock()
	defer k.keys.mu.Unlock()
	k.keys.kept[k.name] = value
	return nil
}

func (k key) Delete() error {
	k.keys.mu.Lock()
	defer k.keys.mu.Unlock()
	delete(k.keys.kept, k.name)
	return nil
}

type office struct {
	data string
	keys *keys
	*production.Desk
}

func newOffice(t *testing.T) *office {
	o := &office{data: t.TempDir(), keys: &keys{kept: map[string]string{}}}
	o.Desk = production.Open(t.Context(), o.data, computer.New(), o.keys.of)
	return o
}

// again is the office after a restart.
func (o *office) again(t *testing.T) *office {
	return &office{o.data, o.keys, production.Open(t.Context(), o.data, computer.New(), o.keys.of)}
}

func (o *office) connect(t *testing.T, s production.Source, key string) production.Source {
	t.Helper()
	s, err := o.Connect(t.Context(), s, key)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	testwait.Tick(t) // new is what began after this
	return s
}

// now returns what the only source says when it is asked now.
func (o *office) now(t *testing.T) production.State {
	t.Helper()
	states, err := o.Read(t.Context(), 0)
	if err != nil || len(states) != 1 {
		t.Fatalf("states = %+v, %v", states, err)
	}
	return states[0]
}

func titles(faults []production.Found) (all []string) {
	for _, f := range faults {
		all = append(all, f.Title)
	}
	return all
}

func wantProblem(t *testing.T, err error, want production.Problem) {
	t.Helper()
	if got := production.ProblemOf(err); got != want {
		t.Errorf("problem = %q (%v), want %q", got, err, want)
	}
}

func TestAnAddressIsDownAfterTwoMisses(t *testing.T) {
	t.Parallel()
	var status atomic.Int64
	status.Store(http.StatusOK)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status.Load() == http.StatusFound {
			http.Redirect(w, r, "http://nowhere.invalid/", http.StatusFound)
			return
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer app.Close()
	o := newOffice(t)
	o.connect(t, production.Source{Kind: production.Address, Address: app.URL + "/health"}, "")

	if s := o.now(t); len(s.Faults) != 0 || s.Err != nil || s.At.IsZero() {
		t.Errorf("while it answers: %+v", s)
	}
	status.Store(http.StatusServiceUnavailable)
	if s := o.now(t); len(s.Faults) != 0 {
		t.Errorf("after one miss: %+v", s.Faults)
	}
	s := o.now(t)
	if got := titles(s.Faults); !slices.Equal(got, []string{"Returned 503 Service Unavailable"}) || !s.Faults[0].New {
		t.Fatalf("after two: %+v", s.Faults)
	}
	first := s.Faults[0].ID
	if s = o.now(t); s.Faults[0].ID != first || s.Faults[0].Count != 3 {
		t.Errorf("it is the same fault for as long as it lasts: %+v", s.Faults)
	}

	// Without a network a name cannot be looked up, and that is not the fault of the app.
	status.Store(http.StatusFound)
	if s = o.now(t); s.Err == nil || len(s.Faults) != 1 {
		t.Errorf("a name that nobody knows: %+v, want the last answer with a problem", s)
	}
	wantProblem(t, s.Err, production.NoAnswer)

	status.Store(http.StatusNoContent)
	if s = o.now(t); len(s.Faults) != 0 || s.Err != nil {
		t.Errorf("when it answers again: %+v", s)
	}
	app.Close()
	o.now(t)
	if s = o.now(t); len(s.Faults) != 1 || !strings.HasPrefix(s.Faults[0].Title, "Not reachable from this computer: ") || strings.Contains(s.Faults[0].Title, app.URL) {
		t.Errorf("when nothing listens: %+v", s.Faults)
	}
}

func TestASourceIsConnectedWhenItAnswers(t *testing.T) {
	t.Parallel()
	broken := httptest.NewServer(http.NotFoundHandler())
	defer broken.Close()
	service := productiontest.NewSentry(t)
	sentry := production.Source{Kind: production.Sentry, Address: service.URL, Organization: productiontest.Organization}
	with := func(s production.Source, fn func(*production.Source)) production.Source {
		fn(&s)
		return s
	}
	o := newOffice(t)
	for name, tc := range map[string]struct {
		source  production.Source
		key     string
		field   string
		problem production.Problem
	}{
		"an address that is none":         {production.Source{Kind: production.Address, Address: "tally.example"}, "", "address", ""},
		"a page that is not there":        {production.Source{Kind: production.Address, Address: broken.URL}, "", "", production.NoAnswer},
		"no command":                      {production.Source{Kind: production.Command, Folder: t.TempDir()}, "", "command", ""},
		"a command that fails":            {production.Source{Kind: production.Command, Folder: t.TempDir(), Command: "exit 3"}, "", "", production.Failed},
		"a command without its folder":    {production.Source{Kind: production.Command, Folder: filepath.Join(t.TempDir(), "gone"), Command: "exit 0"}, "", "", production.NoCommand},
		"another kind":                    {production.Source{Kind: "pager"}, "", "kind", ""},
		"no organization":                 {with(sentry, func(s *production.Source) { s.Organization = " " }), productiontest.Key, "organization", ""},
		"no key":                          {sentry, "", "key", ""},
		"a wrong key":                     {sentry, "sntrys_old", "", production.Refused},
		"an organization of others":       {with(sentry, func(s *production.Source) { s.Organization = "other" }), productiontest.Key, "", production.NotFound},
		"a key without encryption":        {with(sentry, func(s *production.Source) { s.Address = "http://errors.example" }), productiontest.Key, "address", ""},
		"a server that is something else": {with(sentry, func(s *production.Source) { s.Address = broken.URL }), productiontest.Key, "", production.NotFound},
	} {
		_, err := o.Connect(t.Context(), tc.source, tc.key)
		if tc.field != "" {
			if of, ok := errors.AsType[*production.FieldError](err); !ok || of.Field != tc.field {
				t.Errorf("%s: %v, want the field %s", name, err, tc.field)
			}
			continue
		}
		if production.ProblemOf(err) != tc.problem {
			t.Errorf("%s: %v, want %s", name, err, tc.problem)
		}
	}
	if has, err := o.Has(); has || err != nil || len(o.keys.kept) != 0 {
		t.Errorf("a source that was refused is kept: %v, %v, keys %v", has, err, o.keys.kept)
	}
}

// printing has a command that prints the file.
func printing(file string) production.Source {
	return production.Source{Kind: production.Command, Folder: filepath.Dir(file), Command: testenv.Show(filepath.Base(file))}
}

func write(t *testing.T, file string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestACommandPrintsWhatIsWrong(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "errors.txt")
	old := `{"id": "1", "title": "deadline\n  exceeded", "first": "2026-01-01T00:00:00Z", "last": "2026-01-02T00:00:00Z", "url": "javascript:alert(1)"}`
	write(t, file, old, "")
	o := newOffice(t)
	o.connect(t, printing(file), "")

	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	write(t, file, old, fmt.Sprintf(`{"id": "2", "title": "week is undefined", "at": ["web/app.js:14"], "count": 41, "people": 12, "first": %q, "last": %q, "release": "v0.8.0", "url": "https://logs.example/2", "more": 1}`, later, later), `{"id": "3", "title": "no time"}`)
	s := o.now(t)
	if s.Err != nil || !slices.Equal(titles(s.Faults), []string{"week is undefined", "no time", "deadline exceeded"}) {
		t.Fatalf("faults = %q, %v", titles(s.Faults), s.Err)
	}
	newest := s.Faults[0]
	if newest.Count != 41 || newest.People != 12 || newest.Release != "v0.8.0" || !slices.Equal(newest.At, []string{"web/app.js:14"}) || newest.URL != "https://logs.example/2" {
		t.Errorf("the fault = %+v", newest)
	}
	if !newest.New || !s.Faults[1].New || s.Faults[2].New || s.Faults[2].URL != "" {
		t.Errorf("new = %v, %v, %v; the address of the old one = %q", newest.New, s.Faults[1].New, s.Faults[2].New, s.Faults[2].URL)
	}

	// Half of an answer would make the rest look repaired.
	write(t, file, `{"id": "2", "title": "week is undefined"}`, "Permission denied")
	if s = o.now(t); len(s.Faults) != 3 {
		t.Errorf("after an answer that cannot be read: %q", titles(s.Faults))
	}
	wantProblem(t, s.Err, production.NotRead)

	write(t, file, "")
	if s = o.now(t); len(s.Faults) != 0 || s.Err != nil {
		t.Errorf("when nothing is wrong: %+v", s)
	}
}

func TestWhatACommandPrintsHasLimits(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "errors.txt")
	write(t, file)
	o := newOffice(t)
	o.connect(t, printing(file), "")

	many := make([]string, 0, 120)
	for i := range 120 {
		many = append(many, fmt.Sprintf(`{"id": "%d", "title": "error %[1]d", "first": "2026-01-01T00:00:00Z", "last": "2026-01-01T00:%02d:%02dZ"}`, i, i/60, i%60))
	}
	write(t, file, many...)
	if s := o.now(t); s.Err != nil || len(s.Faults) != 100 || s.Faults[0].Title != "error 119" {
		t.Errorf("of 120 errors there are %d, %v, the first is %q", len(s.Faults), s.Err, s.Faults[0].Title)
	}
	for name, line := range map[string]string{
		"without an id":    `{"title": "week is undefined"}`,
		"without a title":  `{"id": "1"}`,
		"with a megabyte":  `{"id": "1", "title": "` + strings.Repeat("x", 1<<20) + `"}`,
		"that is no error": `42`,
	} {
		write(t, file, line)
		if s := o.now(t); production.ProblemOf(s.Err) != production.NotRead || len(s.Faults) != 100 {
			t.Errorf("a line %s: %v, and %d errors stay", name, s.Err, len(s.Faults))
		}
	}
}

func TestAWorkspaceHasOnlySoManySources(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "errors.txt")
	write(t, file)
	o := newOffice(t)
	for range 10 {
		o.connect(t, printing(file), "")
	}
	if _, err := o.Connect(t.Context(), printing(file), ""); !errors.Is(err, production.ErrMany) {
		t.Errorf("err = %v", err)
	}
}

func TestACommandThatFailsSaysWhy(t *testing.T) {
	t.Parallel()
	_, err := newOffice(t).Connect(t.Context(), production.Source{Kind: production.Command, Folder: t.TempDir(), Command: "echo half && echo no such host>&2 && exit 3"}, "")
	of, ok := errors.AsType[*production.SourceError](err)
	if !ok || of.Problem != production.Failed || of.Said != "no such host" {
		t.Errorf("err = %+v", of)
	}
}

// ends is a place where a command prints something and ends in one way.
type ends struct {
	place.Commands
	with   func(ctx context.Context) error
	prints string
}

func (e ends) Print(ctx context.Context, _, _ string, _ place.Most) (place.Printed, error) {
	return place.Printed{Out: []byte(e.prints)}, e.with(ctx)
}

// A command that is too slow has not failed.
func TestHowACommandEnds(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		with func(ctx context.Context) error
		want production.Problem
		says string
	}{
		"with a code":            {func(context.Context) error { return &place.Exited{Code: 3, Text: "exit status 3"} }, production.Failed, "failed: exit status 3"},
		"without having started": {func(context.Context) error { return errors.New("no shell") }, production.NoCommand, "no_command: no shell"},
		"not in time":            {func(ctx context.Context) error { <-ctx.Done(); return context.Cause(ctx) }, production.TooSlow, "too_slow: the command did not end in time"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, keys := t.TempDir(), &keys{kept: map[string]string{}}
			synctest.Test(t, func(t *testing.T) {
				desk := production.Open(t.Context(), data, ends{with: c.with, prints: " half\n"}, keys.of)
				_, err := desk.Connect(t.Context(), production.Source{Kind: production.Command, Command: "errors"}, "")
				if production.ProblemOf(err) != c.want || err.Error() != c.says || production.SaidIn(err) != "half" {
					t.Errorf("err = %v, which is %q, and it said %q", err, production.ProblemOf(err), production.SaidIn(err))
				}
			})
		})
	}
}

// What a command has left behind can hold its output open for ever. All that it had to say is there.
func TestACommandThatLeavesSomethingBehind(t *testing.T) {
	t.Parallel()
	in := ends{with: func(context.Context) error { return &place.Exited{Text: "still open"} }, prints: `{"id":"1","title":"broken"}`}
	desk := production.Open(t.Context(), t.TempDir(), in, (&keys{kept: map[string]string{}}).of)
	s, err := desk.Connect(t.Context(), production.Source{Kind: production.Command, Command: "errors"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if states, err := desk.Read(t.Context(), time.Hour); err != nil || len(states) != 1 || states[0].Source.ID != s.ID || len(states[0].Faults) != 1 {
		t.Errorf("the sources are %+v (%v)", states, err)
	}
}

func TestSentryIsAskedForWhatARepairNeeds(t *testing.T) {
	t.Parallel()
	service := productiontest.NewSentry(t)
	o := newOffice(t)
	// The address of a page there is enough.
	source := o.connect(t, production.Source{Kind: production.Sentry, Organization: service.URL + "/organizations/acme/issues/?project=web", Environment: "production"}, " "+productiontest.Key+"\n")
	if source.Address != service.URL || source.Organization != "acme" || source.Project != "web" {
		t.Errorf("the source = %+v", source)
	}
	if q := service.Asked()[0].Query(); q.Get("project") != "web" || q.Get("environment") != "production" || q.Get("query") != "is:unresolved" {
		t.Errorf("asked for %v", q)
	}

	now := time.Now()
	fresh := productiontest.Issue{ID: "7", Title: "TypeError: week is undefined", Count: 41, Users: 12, First: now.Add(time.Minute), Last: now.Add(time.Hour), Release: "tally@0.8.0", Frames: []productiontest.Frame{
		{File: "node_modules/ui/index.js", Line: 3}, {File: "web/main.js", Line: 80, InApp: true}, {File: "web/app.js", Line: 14, InApp: true},
	}}
	old := productiontest.Issue{ID: "3", Title: "deadline exceeded", Count: 3, First: now.Add(-time.Hour), Last: now}
	service.Set(old, fresh)
	s := o.now(t)
	if s.Err != nil || !slices.Equal(titles(s.Faults), []string{fresh.Title, old.Title}) {
		t.Fatalf("faults = %+v, %v", s.Faults, s.Err)
	}
	if f := s.Faults[0]; f.Count != 41 || f.People != 12 || f.Release != "tally@0.8.0" || !slices.Equal(f.At, []string{"web/app.js:14", "web/main.js:80"}) || !f.New {
		t.Errorf("the new one = %+v", f)
	}
	// It is asked about a fault once, and about an old one only when somebody looks at it.
	if n := len(service.Asked()); n != 3 {
		t.Errorf("%d questions, want the list, the issue and its event", n)
	}
	o.now(t)
	if n := len(service.Asked()); n != 1 {
		t.Errorf("%d questions for the next answer, want 1", n)
	}
	_, f, err := o.Look(t.Context(), source.ID, "3")
	if err != nil || f.Title != old.Title || len(f.At) != 0 {
		t.Errorf("the old one = %+v, %v", f, err)
	}
	if _, _, err := o.Look(t.Context(), source.ID, "4"); !errors.Is(err, production.ErrUnknown) {
		t.Errorf("a fault that is not there: %v", err)
	}

	// The key is kept apart, and nothing about people is kept at all.
	raw, err := os.ReadFile(filepath.Join(o.data, "production.json"))
	if err != nil || strings.Contains(string(raw), productiontest.Key) {
		t.Errorf("the file has the key: %s, %v", raw, err)
	}

	// Its limit holds for all who ask.
	service.Limit(time.Now().Add(time.Hour))
	s = o.now(t)
	wantProblem(t, s.Err, production.Limited)
	service.Asked()
	if s = o.now(t); len(service.Asked()) != 0 || len(s.Faults) != 2 {
		t.Errorf("it is asked during its limit, or its answer is gone: %+v", s)
	}
}

func TestAPersonIsToldOnceOfWhatIsNew(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "errors.txt")
	write(t, file, `{"id": "1", "title": "old", "first": "2026-01-01T00:00:00Z"}`)
	o := newOffice(t)
	source := o.connect(t, printing(file), "")
	untold := func(o *office) []string {
		t.Helper()
		faults, err := o.Untold([]production.State{o.now(t)})
		if err != nil {
			t.Fatal(err)
		}
		var all []string
		for _, n := range faults {
			all = append(all, n.Title)
		}
		return all
	}
	if got := untold(o); len(got) != 0 {
		t.Errorf("told of %q, which was wrong before", got)
	}
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	write(t, file, `{"id": "1", "title": "old", "first": "2026-01-01T00:00:00Z"}`, fmt.Sprintf(`{"id": "2", "title": "new", "first": %q, "last": %q}`, later, later), fmt.Sprintf(`{"id": "3", "title": "aside", "first": %q, "last": %q}`, later, later))
	if err := o.PutAside(source.ID, "3"); err != nil {
		t.Fatal(err)
	}
	if got := untold(o); !slices.Equal(got, []string{"new"}) {
		t.Errorf("told of %q", got)
	}
	o = o.again(t)
	if got := untold(o); len(got) != 0 {
		t.Errorf("told of %q again after a restart", got)
	}
	aside := o.now(t).Faults
	if i := slices.IndexFunc(aside, func(f production.Found) bool { return f.ID == "3" }); i < 0 || aside[i].AsideAt.IsZero() {
		t.Errorf("what was put aside = %+v", aside)
	}

	if err := o.Forget(source.ID); err != nil {
		t.Fatal(err)
	}
	if states, err := o.again(t).Read(t.Context(), 0); err != nil || len(states) != 0 {
		t.Errorf("after the source was forgotten: %+v, %v", states, err)
	}
	if err := o.Forget(source.ID); !errors.Is(err, production.ErrUnknown) {
		t.Errorf("forgotten twice: %v", err)
	}
}

// A script seldom knows when an error began.
func TestAnErrorBeginsWhenItIsThereFirst(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "errors.txt")
	write(t, file, `{"id": "1", "title": "from before"}`)
	o := newOffice(t)
	o.connect(t, printing(file), "")
	write(t, file, `{"id": "1", "title": "from before"}`, `{"id": "2", "title": "new"}`, `{"id": "3", "title": "long over", "last": "2026-01-02T00:00:00Z"}`)
	by := func(s production.State, id string) production.Found {
		t.Helper()
		i := slices.IndexFunc(s.Faults, func(f production.Found) bool { return f.ID == id })
		if i < 0 {
			t.Fatalf("%s is not among %q, %v", id, titles(s.Faults), s.Err)
		}
		return s.Faults[i]
	}
	first := o.now(t)
	if by(first, "1").New || !by(first, "2").New || by(first, "3").New {
		t.Errorf("new = %v, %v and %v, want only the second", by(first, "1").New, by(first, "2").New, by(first, "3").New)
	}
	began := by(first, "2").First
	for name, o := range map[string]*office{"with the next answer": o, "after a restart": o.again(t)} {
		if s := o.now(t); by(s, "1").New || !by(s, "2").First.Equal(began) {
			t.Errorf("%s the first is new: %v, and the second began at %v, want %v", name, by(s, "1").New, by(s, "2").First, began)
		}
	}
}

func TestWhatIsGoneForLongIsForgotten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "errors.txt")
	write(t, file)
	const half = 60 * 24 * time.Hour
	synctest.Test(t, func(t *testing.T) {
		o := newOffice(t)
		o.connect(t, printing(file), "")
		told := func(lines ...string) (all []string) {
			t.Helper()
			time.Sleep(half)
			write(t, file, lines...)
			news, err := o.Untold([]production.State{o.now(t)})
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range news {
				all = append(all, n.Title)
			}
			return all
		}
		const stays, other = `{"id": "1", "title": "stays"}`, `{"id": "2", "title": "other"}`
		for i, step := range []struct {
			lines []string
			want  string
		}{
			{[]string{stays}, "stays"}, {[]string{stays}, ""}, {[]string{stays, other}, "other"},
			{nil, ""}, {[]string{other}, ""}, {nil, ""}, {nil, ""}, {[]string{`{"id": "3", "title": "third"}`}, "third"}, {[]string{stays}, "stays"},
		} {
			if got := strings.Join(told(step.lines...), ", "); got != step.want {
				t.Errorf("step %d: told of %q, want %q", i, got, step.want)
			}
		}
	})
}

// Else a page would say for five minutes that an address answers, after one question that had
// no answer.
func TestAnAddressInDoubtIsAskedAgainSoon(t *testing.T) {
	var down atomic.Bool
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer app.Close()
	synctest.Test(t, func(t *testing.T) {
		o := newOffice(t)
		o.connect(t, production.Source{Kind: production.Address, Address: app.URL}, "")
		faults := func(age time.Duration) int {
			t.Helper()
			states, err := o.Read(t.Context(), age)
			if err != nil || states[0].Err != nil {
				t.Fatal(err, states)
			}
			return len(states[0].Faults)
		}
		down.Store(true)
		if n := faults(0); n != 0 {
			t.Errorf("after one question it is down: %d faults", n)
		}
		time.Sleep(time.Minute)
		if n := faults(5 * time.Minute); n != 1 {
			t.Errorf("a minute later it is not known: %d faults", n)
		}
	})
}

func TestTheKeysGoWithTheirSources(t *testing.T) {
	t.Parallel()
	service := productiontest.NewSentry(t)
	o := newOffice(t)
	sentry := production.Source{Kind: production.Sentry, Address: service.URL, Organization: productiontest.Organization}
	first := o.connect(t, sentry, productiontest.Key)
	o.connect(t, sentry, productiontest.Key)
	if err := o.Forget(first.ID); err != nil || len(o.keys.kept) != 1 {
		t.Errorf("after one was forgotten: %v, %d keys", err, len(o.keys.kept))
	}
	if err := o.ForgetKeys(); err != nil || len(o.keys.kept) != 0 {
		t.Errorf("after the workspace was deleted: %v, %d keys", err, len(o.keys.kept))
	}
}

// Many pages ask at the same time, and the service gets one question.
func TestOneAnswerIsForAll(t *testing.T) {
	t.Parallel()
	service := productiontest.NewSentry(t)
	o := newOffice(t)
	o.connect(t, production.Source{Kind: production.Sentry, Address: service.URL, Organization: productiontest.Organization}, productiontest.Key)
	service.Asked()
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if _, err := o.Read(t.Context(), time.Minute); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if n := len(service.Asked()); n != 1 {
		t.Errorf("%d questions, want 1", n)
	}
}

// A page that is closed, or that wants to be there soon, does not wait for a slow source.
// What the source says is there for the next one.
func TestASlowSourceKeepsNobodyWaiting(t *testing.T) {
	t.Parallel()
	answer, asked := make(chan struct{}), make(chan struct{}, 8)
	var slow atomic.Bool
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		if slow.Load() {
			asked <- struct{}{}
			<-answer
		}
	}))
	defer app.Close()
	o := newOffice(t)
	open, shut := context.WithCancel(t.Context())
	o.Desk = production.Open(open, o.data, computer.New(), o.keys.of)
	o.connect(t, production.Source{Kind: production.Address, Address: app.URL}, "")
	slow.Store(true)

	soon, leave := context.WithCancel(t.Context())
	go func() {
		<-asked
		leave()
	}()
	if states, err := o.Read(soon, 0); err != nil || len(states) != 1 || !states[0].At.IsZero() {
		t.Errorf("a page that left has %+v, %v", states, err)
	}
	close(answer)
	if states, err := o.Read(t.Context(), time.Hour); err != nil || states[0].At.IsZero() {
		t.Errorf("the next one has %+v, %v", states, err)
	}
	shut()
	o.Wait()
}
