// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// A shop is a repository whose commits and tags have a time of their own.
type shop struct {
	*testing.T
	dir     string
	tags    bool
	work    []shipping.Work
	origins shipping.Origins
	now     time.Time
}

// noon is when the first commit was made.
var noon = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func newShop(t *testing.T) *shop {
	s := &shop{T: t, dir: testrepo.New(t, "read.me", "shop"), tags: true, now: noon}
	s.write("web/app.js", "first\n")
	return s
}

func (s *shop) git(args ...string) string {
	s.Helper()
	date := s.now.Format(time.RFC3339)
	cmd := exec.CommandContext(s.Context(), "git", append([]string{"-C", s.dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write commits a file an hour after what came before, and returns the commit.
func (s *shop) write(file, text string) string {
	s.Helper()
	s.now = s.now.Add(time.Hour)
	at := filepath.Join(s.dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		s.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		s.Fatal(err)
	}
	s.git("add", ".")
	s.git("commit", "-q", "-m", "write "+file)
	return s.git("rev-parse", "HEAD")
}

// land is write as the work of a task.
func (s *shop) land(title, file, text string) shipping.TaskName {
	s.Helper()
	base := s.git("rev-parse", "HEAD")
	made := s.now
	tip := s.write(file, text)
	s.work = append(s.work, shipping.Work{Task: task(title), Folder: s.dir, Base: base, Tip: tip, Made: made})
	return s.work[len(s.work)-1].Task
}

// release makes a version, an hour later.
func (s *shop) release(tag string) time.Time {
	s.Helper()
	s.now = s.now.Add(time.Hour)
	s.git("tag", "-a", "-m", tag, tag)
	return s.now
}

// about makes the last work one that is for an error.
func (s *shop) about(id string) { s.work[len(s.work)-1].About = about(id) }

func about(id string) *store.About {
	return &store.About{Kind: store.AboutError, Source: "logs", ID: id, Title: "it was " + id}
}

func (s *shop) production(now time.Time, faults ...production.Found) shipping.Production {
	s.Helper()
	source, err := shipping.NewStates(computer.New(), nil).Read(s.Context(), s.dir, nil, nil, 0)
	if err != nil {
		s.Fatal(err)
	}
	source.Name, source.Tags = "shop", s.tags
	state := production.State{Source: production.Source{ID: "logs", Kind: production.Command}, Faults: faults, At: now}
	return s.origins.Production(s.Context(), computer.New(), []production.State{state}, []shipping.Source{source}, s.work, now)
}

// happens returns a new fault that began and ended at a time.
func happens(id string, at time.Time, places ...string) production.Found {
	return production.Found{New: true, ID: id, Title: id, At: places, First: at, Last: at}
}

func only(t *testing.T, p shipping.Production) shipping.ErrorNote {
	t.Helper()
	if len(p.Errors) != 1 {
		t.Fatalf("errors = %+v", p.Errors)
	}
	return p.Errors[0]
}

func names(tasks []shipping.TaskName) (all []string) {
	for _, t := range tasks {
		all = append(all, t.Title)
	}
	return all
}

func TestAnErrorNamesTheReleaseAndTheTask(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	old := s.land("Old work", "web/app.js", "first\nsecond\n")
	s.release("v0.7.0")
	report := s.land("Report", "web/report.js", "const week = 1\n")
	s.land("Menus", "web/app.js", "first\nsecond\nthird\n")
	s.write("web/list.js", "of nobody\n")
	s.land("Lists", "admin/list.js", "one\n")
	released := s.release("v0.8.0")
	s.land("Later", "web/report.js", "// moved\nconst week = 1\n")
	at := released.Add(2 * time.Hour)
	tip := s.git("rev-parse", "v0.8.0^{commit}")

	named := func(name string) production.Found {
		f := happens("e", at, "web/report.js:1")
		f.Release = name
		return f
	}
	for name, tc := range map[string]struct {
		fault  production.Found
		since  string
		tasks  []string
		likely bool
	}{
		"by its time":                     {happens("e", at, "web/report.js:1"), "v0.8.0", []string{report.Title}, true},
		"with a path of the build":        {happens("e", at, "webpack:///./web/report.js:1"), "v0.8.0", []string{report.Title}, true},
		"in the place above":              {happens("e", at, "lib/none.js:3", "/srv/shop/web/report.js:1"), "v0.8.0", []string{report.Title}, true},
		"by a tag":                        {named("v0.8.0"), "v0.8.0", []string{report.Title}, true},
		"by a name":                       {named("shop@0.8.0"), "v0.8.0", []string{report.Title}, true},
		"by a commit":                     {named("shop@" + tip[:12]), "v0.8.0", []string{report.Title}, true},
		"by a version that is not here":   {named("shop@9.9.9"), "shop@9.9.9", nil, false},
		"in a line of the release before": {happens("e", at, "web/app.js:2"), "v0.8.0", []string{"Lists", "Menus", report.Title}, false},
		"in a file that exists twice":     {happens("e", at, "list.js:1"), "v0.8.0", []string{"Lists", "Menus", report.Title}, false},
		"in a line that is not there":     {happens("e", at, "web/report.js:40"), "v0.8.0", []string{"Lists", "Menus", report.Title}, false},
		"before":                          {happens("e", released.Add(-time.Minute), "web/app.js:2"), "v0.7.0", []string{old.Title}, true},
		"before the first release":        {happens("e", noon), "", nil, false},
	} {
		note := only(t, s.production(at.Add(time.Hour), tc.fault))
		since := ""
		if note.Since != nil {
			since = note.Since.Tag
		}
		if since != tc.since || !slices.Equal(names(note.Tasks), tc.tasks) || note.Likely != tc.likely {
			t.Errorf("%s: since %q from %q, likely %v; want %q, %q, %v", name, since, names(note.Tasks), note.Likely, tc.since, tc.tasks, tc.likely)
		}
	}
}

func TestEachLandingCanBeARelease(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.tags = false
	s.land("Long ago", "web/old.js", "old\n")
	s.now = s.now.Add(48 * time.Hour)
	report := s.land("Report", "web/report.js", "const week = 1\n")
	s.land("Menus", "web/app.js", "first\nsecond\n")
	at := s.now.Add(time.Minute)

	note := only(t, s.production(at, happens("e", at, "web/report.js:1")))
	if note.Since == nil || note.Since.Tag != "" || note.Since.Landing != "Menus" || note.Since.Repository != "shop" {
		t.Errorf("since %+v", note.Since)
	}
	if !note.Likely || !slices.Equal(names(note.Tasks), []string{report.Title}) {
		t.Errorf("from %q, likely %v", names(note.Tasks), note.Likely)
	}
	note = only(t, s.production(at, happens("e", at, "web/old.js:1")))
	if note.Likely || !slices.Equal(names(note.Tasks), []string{"Menus", report.Title}) {
		t.Errorf("a line of long ago: from %q, likely %v", names(note.Tasks), note.Likely)
	}
}

func TestWhatBecomesOfARepair(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	broke := s.release("v0.8.0").Add(time.Minute)
	stage := func(now time.Time, faults ...production.Found) string {
		t.Helper()
		p := s.production(now, faults...)
		if len(p.Errors) == 0 {
			return "nothing"
		}
		note, said := only(t, p), ""
		if r := note.Repair; r != nil {
			said = string(r.Stage) + r.Tag
		}
		if note.Waits {
			said += " waits"
		}
		return strings.TrimSpace(said)
	}
	want := func(when, want, got string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %s, want %s", when, got, want)
		}
	}
	e := happens("e", broke)
	want("before anybody does something", "waits", stage(broke, e))

	s.work = append(s.work, shipping.Work{Task: task("Repair"), Made: broke, Open: true, About: about("e")})
	want("a task is made", "in_work", stage(broke, e))
	s.work[0].Open = false
	want("it ended without work", "waits", stage(broke, e))
	s.work[0].Open, s.work[0].Dropped = false, true
	want("it was cancelled", "waits", stage(broke, e))

	s.land("Second repair", "web/app.js", "right\n")
	s.about("e")
	want("its work landed", "landed", stage(s.now, e))
	released := s.release("v0.8.1")
	want("it is released", "releasedv0.8.1", stage(released.Add(time.Minute), e))
	e.Last = released.Add(10 * time.Minute)
	want("the old version runs on", "releasedv0.8.1", stage(released.Add(20*time.Minute), e))
	want("a day later", "gonev0.8.1", stage(released.Add(24*time.Hour), e))
	want("the source has it no more", "gonev0.8.1", stage(released.Add(24*time.Hour)))
	want("a week and a day later", "nothing", stage(released.Add(8*24*time.Hour), e))
	want("a week and a day later, without it", "nothing", stage(released.Add(8*24*time.Hour)))
	e.Last = released.Add(2 * time.Hour)
	want("it happens again", "backv0.8.1 waits", stage(released.Add(3*time.Hour), e))
	s.work = append(s.work, shipping.Work{Task: task("Third repair"), Made: s.now.Add(3 * time.Hour), Open: true, About: about("e")})
	want("another task is made", "in_work", stage(released.Add(4*time.Hour), e))
	slices.Reverse(s.work)
	want("whatever the order of the tasks", "in_work", stage(released.Add(4*time.Hour), e))
}

func TestWhatNeedsARepairComesFirst(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	at := s.release("v0.8.0").Add(time.Hour)
	s.work = append(s.work, shipping.Work{Task: task("Repair"), Made: at, Open: true, About: about("in work")})
	old := happens("old", at)
	old.New = false
	aside := happens("aside", at)
	aside.AsideAt = at.Add(time.Minute)
	p := s.production(at, happens("in work", at.Add(time.Hour)), happens("first", at), old, happens("last", at.Add(time.Minute)), aside)
	ids := func(notes []shipping.ErrorNote) (all []string) {
		for _, n := range notes {
			all = append(all, n.Fault.ID)
		}
		return all
	}
	if got := ids(p.Errors); !slices.Equal(got, []string{"last", "first", "in work"}) {
		t.Errorf("errors: %q", got)
	}
	if got := ids(p.Older); !slices.Equal(got, []string{"old", "aside"}) || !p.Older[1].Aside || p.Older[0].Waits || p.Older[1].Waits {
		t.Errorf("older: %q", got)
	}

	// What was put aside comes back with a version that has it too.
	s.write("web/app.js", "other\n")
	newer := s.release("v0.8.1")
	if p := s.production(newer, aside); len(p.Older) != 1 {
		t.Errorf("a version came, and it did not happen in it: %q", ids(p.Errors))
	}
	aside.Last = newer.Add(time.Minute)
	if p := s.production(newer.Add(time.Hour), aside); len(p.Errors) != 1 {
		t.Errorf("it happened in the version after: older %q", ids(p.Older))
	}
}
