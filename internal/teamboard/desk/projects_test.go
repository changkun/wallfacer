// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk_test

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
)

const appRepository = "example.com/acme/app"

// plans is an office in which each has a clone of the repository.
func plans(t *testing.T) *office {
	t.Helper()
	o := newOffice(t)
	o.hers.places, o.his.places = map[string]string{appRepository: "/ada/app"}, map[string]string{appRepository: "/bob/app"}
	return o
}

func (c *computer) makes(name, goal string) project.Project {
	c.t.Helper()
	p, err := c.tasks.Projects().Create(name, goal)
	c.ok(err)
	return p
}

func (c *computer) changes(id string, change project.Change) {
	c.t.Helper()
	_, err := c.tasks.Projects().Change(id, change)
	c.ok(err)
}

func (c *computer) project(id string) project.Project {
	c.t.Helper()
	p, err := c.tasks.Projects().Find(id)
	c.ok(err)
	return p
}

// specsOf returns the paths of the specs of a project here, all of which are in the clone.
func (c *computer) specsOf(id string) []string {
	c.t.Helper()
	var paths []string
	for _, s := range c.project(id).Specs {
		if s.Folder != c.places[appRepository] {
			c.t.Errorf("the spec %s is in %s", s.Path, s.Folder)
		}
		paths = append(paths, s.Path)
	}
	slices.Sort(paths)
	return paths
}

func (c *computer) givesSpec(id, path string) {
	c.t.Helper()
	c.ok(c.tasks.Projects().TakeSpecs(id, []project.Spec{{Folder: c.places[appRepository], Path: path}}))
}

// both has the two computers be in step.
func (o *office) both() {
	o.t.Helper()
	o.hers.sync()
	o.his.sync()
	o.hers.sync()
}

// leads has somebody lead a project that is hers.
func (o *office) leads(who servertest.Member, id string) {
	o.t.Helper()
	o.hers.ok(o.hers.at.HandOn(o.t.Context(), o.hers.Board(), id, teamboard.NewLead{Person: who.ID}))
	o.both()
}

func ref[T any](v T) *T { return &v }

func TestProjectsAreTheSameForAll(t *testing.T) {
	o := plans(t)
	o.his.sync() // his first project has the name that every one has at first
	general := "Everything else"
	o.hers.changes(project.First, project.Change{Name: &general})
	reports := o.hers.makes("Reports", "Fast reports")
	o.hers.givesSpec(reports.ID, "specs/reports.md")
	o.hers.write("Totals", func(opts *store.TaskCreateOptions) { opts.Project = reports.ID })
	o.both()

	got := o.his.project(reports.ID)
	if got.Name != "Reports" || got.Goal != "Fast reports" || !got.Created.Equal(reports.Created) || !slices.Equal(o.his.specsOf(reports.ID), []string{"specs/reports.md"}) {
		t.Errorf("Bob has %+v", got)
	}
	if !slices.ContainsFunc(o.his.shown, func(p project.Project) bool { return p.ID == reports.ID }) {
		t.Error("nobody is told that there is another project")
	}
	if first := o.his.project(project.First); first.Name != general {
		t.Errorf("his first project is %q", first.Name)
	}
	if k := o.his.card("Totals"); k.Project != reports.ID {
		t.Errorf("the card belongs to %q", k.Project)
	}
	passes("Totals", o.hers, o.his)
	if mine := o.his.has("Totals"); mine.Project != reports.ID {
		t.Errorf("his task belongs to %q", mine.Project)
	}

	// Closed by its lead, it is closed for all, and opened again by the owner of the board.
	o.leads(o.bob, reports.ID)
	o.his.changes(reports.ID, project.Change{Closed: ref(true)})
	o.his.sync()
	o.hers.sync()
	if o.hers.project(reports.ID).Closed.IsZero() {
		t.Error("it is still open for her")
	}
	o.hers.changes(reports.ID, project.Change{Closed: ref(false)})
	o.both()
	if !o.his.project(reports.ID).Closed.IsZero() {
		t.Error("it is still closed for him")
	}
	o.Down(true)
	o.hers.located = 0
	if err := o.hers.Sync(t.Context(), false); err != nil {
		t.Errorf("nothing has changed, and the server is asked: %v", err)
	}
	if o.hers.located > 0 {
		t.Error("nothing has changed, and git is asked about each folder")
	}
}

// Each has changed another part of a project before they hear of each other.
func TestAProjectThatBothHaveChanged(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "")
	for _, path := range []string{"specs/a.md", "specs/b.md"} {
		o.hers.givesSpec(p.ID, path)
	}
	o.both()
	o.leads(o.bob, p.ID)

	o.hers.changes(p.ID, project.Change{Name: ref("Statistics")})
	o.hers.givesSpec(p.ID, "specs/hers.md")
	o.hers.givesSpec(project.First, "specs/a.md")
	o.his.changes(p.ID, project.Change{Goal: ref("Fast ones"), Alone: ref(true)})
	o.his.givesSpec(p.ID, "specs/his.md")
	o.his.givesSpec(project.First, "specs/b.md")
	o.both()
	for _, c := range []*computer{o.hers, o.his} {
		if got := c.project(p.ID); got.Name != "Statistics" || got.Goal != "Fast ones" || !slices.Equal(c.specsOf(p.ID), []string{"specs/hers.md", "specs/his.md"}) {
			t.Errorf("it is %+v", got)
		}
	}
	if o.hers.project(p.ID).Alone || !o.his.project(p.ID).Alone {
		t.Error("what agents may do by themselves is the choice of each, for their own computer")
	}

	// The same part: whoever comes first at the server has the last word.
	o.hers.changes(p.ID, project.Change{Name: ref("Hers")})
	o.his.changes(p.ID, project.Change{Name: ref("His")})
	o.both()
	if hers, his := o.hers.project(p.ID).Name, o.his.project(p.ID).Name; hers != his {
		t.Errorf("it is %q for her and %q for him", hers, his)
	}
}

// What a project is called is up to its lead. A computer that did not know this yet takes it
// back, and what everybody may do goes on.
func TestAProjectOfSomebodyElse(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "Fast reports")
	mine := o.his.makes("Mine", "")
	for _, id := range []string{p.ID, project.First} {
		if !o.his.MayChangeProject(id) {
			t.Error("before he has heard of the board, he may not change what is his alone")
		}
	}
	o.both()
	for id, may := range map[string]bool{p.ID: false, project.First: false, mine.ID: true, "new": true} {
		if o.his.MayChangeProject(id) != may || !o.hers.MayChangeProject(id) {
			t.Errorf("for %q he may: %v, and she may: %v", id, !may, o.hers.MayChangeProject(id))
		}
	}
	o.his.changes(p.ID, project.Change{Name: ref("His"), Goal: ref("Slow ones"), Closed: ref(true)})
	o.his.givesSpec(p.ID, "specs/his.md")
	o.his.changes(project.First, project.Change{Name: ref("All else")})
	o.his.givesSpec(project.First, "specs/his/part.md") // below one that the other project names
	o.both()
	for _, c := range []*computer{o.hers, o.his} {
		if got := c.project(p.ID); got.Name != "Reports" || got.Goal != "Fast reports" || !got.Closed.IsZero() || !slices.Equal(c.specsOf(p.ID), []string{"specs/his.md"}) {
			t.Errorf("it is %+v", got)
		}
		if got := c.project(project.First); got.Name != "General" || !slices.Equal(c.specsOf(project.First), []string{"specs/his/part.md"}) {
			t.Errorf("the first one is %+v", got)
		}
	}

	o.leads(o.bob, p.ID)
	o.his.changes(p.ID, project.Change{Goal: ref("Slow ones")})
	o.both()
	if got := o.hers.project(p.ID); got.Goal != "Slow ones" || !o.his.MayChangeProject(p.ID) {
		t.Errorf("it is %+v", got)
	}
}

// Both make a project of one name while they do not hear of each other. There are two then,
// with everything that belongs to them.
func TestTwoProjectsOfOneName(t *testing.T) {
	o := plans(t)
	hers, his := o.hers.makes("Reports", "hers"), o.his.makes("Reports", "his")
	o.both()
	for _, c := range []*computer{o.hers, o.his} {
		if c.project(hers.ID).Goal != "hers" || c.project(his.ID).Goal != "his" {
			t.Errorf("there are not both: %+v, %+v", c.project(hers.ID), c.project(his.ID))
		}
	}
}

// What only this computer can have stays here, and says nothing about the others.
func TestSpecsThatTheOthersDoNotHave(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "")
	o.hers.givesSpec(p.ID, "specs/a.md")
	elsewhere := project.Spec{Folder: "/ada/notes", Path: "specs/private.md"}
	o.hers.ok(o.hers.tasks.Projects().TakeSpecs(p.ID, []project.Spec{elsewhere}))
	o.both()
	if got := o.his.specsOf(p.ID); !slices.Equal(got, []string{"specs/a.md"}) {
		t.Errorf("Bob has %v", got)
	}
	o.his.givesSpec(p.ID, "specs/b.md")
	o.both()
	if !slices.Contains(o.hers.project(p.ID).Specs, elsewhere) || len(o.hers.project(p.ID).Specs) != 3 {
		t.Errorf("she has %+v", o.hers.project(p.ID).Specs)
	}

	// She has the clone in another folder from now on. The specs are where they were.
	o.hers.places = map[string]string{appRepository: "/ada/new"}
	o.hers.changes(p.ID, project.Change{Goal: ref("Fast ones")})
	o.both()
	if got := o.his.specsOf(p.ID); !slices.Equal(got, []string{"specs/a.md", "specs/b.md"}) || o.his.project(p.ID).Goal != "Fast ones" {
		t.Errorf("Bob has %v", got)
	}
	for _, path := range []string{"specs/a.md", "specs/b.md"} {
		if !slices.Contains(o.hers.project(p.ID).Specs, project.Spec{Folder: "/ada/new", Path: path}) {
			t.Errorf("she has %+v", o.hers.project(p.ID).Specs)
		}
	}
}

// The others get to know of specs in the app when she moves them to the repository.
func TestSpecsThatAreInTheApp(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "")
	o.hers.keeps = o.hers.places[appRepository]
	o.hers.givesSpec(p.ID, "specs/a.md")
	o.both()
	if got := o.his.specsOf(p.ID); len(got) != 0 {
		t.Errorf("Bob has %v", got)
	}
	o.hers.keeps = ""
	o.hers.changes(p.ID, project.Change{Goal: ref("Fast ones")})
	o.both()
	if got := o.his.specsOf(p.ID); !slices.Equal(got, []string{"specs/a.md"}) {
		t.Errorf("after the move Bob has %v", got)
	}
}

// A workspace that nobody shares any more can be shared again, with the projects that it has.
func TestProjectsOfAWorkspaceThatIsSharedAgain(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "Fast reports")
	o.hers.sync()
	o.hers.ok(o.hers.Leave(t.Context()))
	o.hers.changes(p.ID, project.Change{Goal: ref("Good reports")})
	again := o.Share("App again", o.ada.Computer())
	hers := *o.hers
	hers.Desk = desk.New(again, o.hers.at, o.hers.tasks, &hers)
	hers.sync()
	news, _ := hers.News(0)
	if len(news.View.Projects) != 1 || news.View.Projects[0].Goal != "Good reports" {
		t.Fatalf("the new board has %+v", news.View.Projects)
	}
	theirs := news.View.Projects[0]
	theirs.Goal = "Nice reports"
	_, err := hers.at.PutProject(t.Context(), again, theirs)
	hers.ok(err)
	hers.sync()
	if got := hers.project(p.ID).Goal; got != "Nice reports" {
		t.Errorf("what somebody else has written is lost for %q", got)
	}
}

// It is tried again the next time that the server is asked.
func TestAProjectThatTheServerDoesNotTake(t *testing.T) {
	o := plans(t)
	there, err := url.Parse(o.URL)
	o.hers.ok(err)
	broken := true
	o.URL = servesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		if broken && r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/projects") {
			httpjson.WriteError(w, http.StatusUnprocessableEntity, httpjson.Error{Code: "project_invalid", Message: "The project cannot be stored."})
			return
		}
		httputil.NewSingleHostReverseProxy(there).ServeHTTP(w, r)
	})
	p := o.hers.makes("Reports", "")
	o.hers.sync()
	broken = false
	o.hers.sync()
	o.his.sync()
	if got := o.his.project(p.ID); got.Name != "Reports" {
		t.Errorf("he has %+v", got)
	}
}

// A project that cannot be stored on one side does not stop the tasks.
func TestAProjectThatCannotBeStored(t *testing.T) {
	o := plans(t)
	p := o.hers.makes("Reports", "")
	o.hers.write("Work")
	o.hers.sync()
	file := filepath.Join(o.his.tasks.DataDir(), "projects.json")
	o.his.ok(os.WriteFile(file, []byte("{"), 0o600))
	passes("Work", o.hers, o.his)
	o.his.has("Work")
	o.his.ok(os.Remove(file))
	o.his.sync()
	if got := o.his.project(p.ID); got.Name != "Reports" {
		t.Errorf("he has %+v", got)
	}
}
