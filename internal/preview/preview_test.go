// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/preview"
)

// previews returns those of a computer, which end with the test.
func previews(t *testing.T) *preview.Previews {
	// The folders of a test are deleted where the first one was asked for. That has to come
	// after the end of the previews, because Windows deletes no folder that is in use.
	t.TempDir()
	p := preview.New()
	t.Cleanup(p.Close)
	return p
}

func of(name string) preview.Key { return preview.Key{Workspace: "w", Of: name} }

// one is an app of one program in a folder.
func one(dir, start string) preview.App {
	return preview.App{Programs: []preview.Place{preview.Program{Name: "web", Folder: dir, Start: start}.In(dir)}}
}

func start(t *testing.T, p *preview.Previews, key preview.Key, app preview.App) {
	t.Helper()
	if err := p.Start(key, app); err != nil {
		t.Fatal(err)
	}
}

// await returns the programs of a preview once they are as fn says.
func await(t *testing.T, p *preview.Previews, of string, what string, fn func(...preview.ProgramState) bool) []preview.ProgramState {
	t.Helper()
	changed, stop := p.Watch()
	defer stop()
	late := time.After(20 * time.Second)
	for {
		var now []preview.ProgramState
		for _, s := range p.Of("w") {
			if s.Of == of {
				now = s.Programs
			}
		}
		if fn(now...) {
			return now
		}
		select {
		case <-changed:
		case <-late:
			t.Fatalf("%s: waited for %s, and it is %+v\n%s", of, what, now, output(p, of, "web"))
		}
	}
}

func allRun(programs ...preview.ProgramState) bool {
	return len(programs) > 0 && !slices.ContainsFunc(programs, func(s preview.ProgramState) bool { return s.Phase != preview.Running })
}

func allEnded(programs ...preview.ProgramState) bool {
	return len(programs) > 0 && !slices.ContainsFunc(programs, func(s preview.ProgramState) bool { return s.Phase != preview.Ended })
}

// past is a context that has ended, for a read that does not wait.
var past = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

// output returns what a program has printed so far.
func output(p *preview.Previews, name, program string) string {
	r, ok := p.Output(of(name), program)
	if !ok {
		return ""
	}
	var all strings.Builder
	for {
		chunk, err := r.ReadChunk(past)
		all.Write(chunk)
		if err != nil {
			return all.String()
		}
	}
}

// follow returns what a program prints until its end.
func follow(t *testing.T, p *preview.Previews, name, program string) string {
	t.Helper()
	r, ok := p.Output(of(name), program)
	if !ok {
		t.Fatalf("there is no %s of %s", program, name)
	}
	var all strings.Builder
	for {
		chunk, err := r.ReadChunk(t.Context())
		all.Write(chunk)
		if errors.Is(err, io.EOF) {
			return all.String()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// says waits until the program of a preview has printed a text.
func says(t *testing.T, p *preview.Previews, name, text string) {
	t.Helper()
	r, ok := p.Output(of(name), "web")
	for said := ""; ok && !strings.Contains(said, text); {
		chunk, err := r.ReadChunk(t.Context())
		if err != nil {
			t.Fatalf("%s did not say %q but %q: %v", name, text, said, err)
		}
		said += string(chunk)
	}
}

func get(t *testing.T, address string) string {
	t.Helper()
	resp, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func same(t *testing.T, a, b string) bool {
	t.Helper()
	x, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(x, y)
}

func TestAPageAtThePortThatTheProgramWasGiven(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	start(t, p, of("a"), one(dir, app("page")))
	web := await(t, p, "a", "a page", allRun)[0]
	if !web.Framed || !same(t, get(t, web.Address), dir) {
		t.Errorf("%+v answers from %s, want %s", web, get(t, web.Address), dir)
	}
	if !strings.HasPrefix(web.Address, "http://localhost:") {
		t.Errorf("address = %s", web.Address)
	}
}

func TestAPageBelowTheOneAtThePort(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(t.TempDir(), app("page", "below")))
	if web := await(t, p, "a", "a page", allRun)[0]; !strings.HasPrefix(web.Address, "http://localhost:") || !strings.HasSuffix(web.Address, "/below") {
		t.Errorf("address = %q", web.Address)
	}
}

func TestAPageAtTheAddressThatTheProgramPrints(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(t.TempDir(), app("elsewhere")))
	web := await(t, p, "a", "a page", allRun)[0]
	if !strings.HasPrefix(web.Address, "http://localhost:") || !strings.HasSuffix(web.Address, "/app/") {
		t.Errorf("address = %q", web.Address)
	}
	get(t, web.Address)
	if said := output(p, "a", "web"); strings.Contains(said, "\x1b") || !strings.Contains(said, "➜  Local:   http://") {
		t.Errorf("output = %q", said)
	}
}

// What listens at the port need not be a page.
func TestAPageBesideAPortForPrograms(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(t.TempDir(), app("talk")))
	if web := await(t, p, "a", "a page", allRun)[0]; !strings.HasSuffix(web.Address, "/app/") {
		t.Errorf("address = %q", web.Address)
	}
}

func TestWhetherThePageCanBeInsideTheConsole(t *testing.T) {
	p := previews(t)
	for says, want := range map[string]bool{"denies": false, "for-itself": false, "for-the-console": true} {
		start(t, p, of(says), one(t.TempDir(), app("page", says)))
		if web := await(t, p, says, "a page", allRun)[0]; web.Framed != want {
			t.Errorf("a page that %s: %+v", says, web)
		}
	}
}

func TestAnAppThatEndsKeepsItsOutput(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(t.TempDir(), app("exit", "3")))
	web := await(t, p, "a", "the end", allEnded)[0]
	if web.End != preview.EndedItself || web.Code == nil || *web.Code != 3 || web.Address != "" {
		t.Errorf("%+v", web)
	}
	if said := follow(t, p, "a", "web"); !strings.HasPrefix(said, "$ ") || !strings.HasSuffix(strings.TrimSpace(said), "gives up") {
		t.Errorf("output = %q", said)
	}
}

func TestAnAppWithoutItsFolderDoesNotStart(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(filepath.Join(t.TempDir(), "gone"), app("page")))
	web := await(t, p, "a", "the end", allEnded)[0]
	if web.End != preview.EndedNotStarted || !strings.Contains(follow(t, p, "a", "web"), "gone") {
		t.Errorf("%+v: %q", web, follow(t, p, "a", "web"))
	}
}

// Two tasks and the folder of the person run beside each other.
func TestEachPreviewHasItsOwnPort(t *testing.T) {
	p, addresses := previews(t), map[string]bool{}
	for _, name := range []string{"a", "b", preview.Folder} {
		start(t, p, of(name), one(t.TempDir(), app("page")))
	}
	for _, name := range []string{"a", "b", preview.Folder} {
		addresses[await(t, p, name, "a page", allRun)[0].Address] = true
	}
	if len(addresses) != 3 {
		t.Errorf("addresses = %v", addresses)
	}
}

func TestStartingAgainKeepsTheAddress(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	start(t, p, of("a"), one(dir, app("page", "ends-slowly")))
	before := await(t, p, "a", "a page", allRun)[0].Address
	first, _ := p.Output(of("a"), "web")
	start(t, p, of("a"), one(dir, app("page")))
	// The states are those of the new one at once.
	if after := await(t, p, "a", "a page again", allRun)[0].Address; after != before {
		t.Errorf("the page was at %s and is at %s", before, after)
	}
	for {
		if _, err := first.ReadChunk(t.Context()); errors.Is(err, io.EOF) {
			break // the first one has ended
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

func TestStoppingEndsWhatTheProgramStarted(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	start(t, p, of("a"), one(dir, app("parent", "page")))
	address := await(t, p, "a", "a page", allRun)[0].Address
	r, _ := p.Output(of("a"), "web")
	if !p.Stop(of("a")) {
		t.Fatal("there was nothing to stop")
	}
	if resp, err := http.Get(address); err == nil {
		_ = resp.Body.Close()
		t.Error("the page still answers")
	}
	if left := p.Of("w"); len(left) != 0 {
		t.Errorf("left: %+v", left)
	}
	if err := os.RemoveAll(dir); err != nil { // on Windows not while a program is in it
		t.Error(err)
	}
	if p.Stop(of("a")) {
		t.Error("it was stopped twice")
	}
	var said strings.Builder
	for {
		chunk, err := r.ReadChunk(t.Context())
		said.Write(chunk)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" && !strings.Contains(said.String(), "says goodbye") {
		t.Errorf("it was not asked to end: %q", said.String())
	}
}

// The folder of a task is deleted when its work has landed.
func TestAFolderIsLeftBeforeItIsDeleted(t *testing.T) {
	p, tasks := previews(t), t.TempDir()
	for _, name := range []string{"a", "ab"} {
		dir := filepath.Join(tasks, name, "tally")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		start(t, p, of(name), one(dir, app("silent")))
		says(t, p, name, "works")
	}
	if !p.RunsIn(filepath.Join(tasks, "a")) || p.RunsIn(filepath.Join(tasks, "b")) {
		t.Error("it is not known where a preview runs")
	}
	p.StopIn(filepath.Join(tasks, "a"))
	left := p.Of("w")
	if len(left) != 1 || left[0].Of != "ab" {
		t.Errorf("left: %+v", left)
	}
	if err := os.RemoveAll(filepath.Join(tasks, "a")); err != nil {
		t.Error(err)
	}
}

func TestWhatIsPreparedOnceInEachCopy(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	count := func() int {
		raw, err := os.ReadFile(filepath.Join(dir, "prepared"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return len(raw)
	}
	program := func(name string) preview.Place {
		return preview.Program{Name: name, Folder: dir, Prepare: app("append", "prepared"), Start: app("print", "PORT")}.In(dir)
	}
	run := func(how preview.Preparation) {
		t.Helper()
		// Two programs of one folder share what is prepared there.
		start(t, p, of("a"), preview.App{Prepare: how, Programs: []preview.Place{program("web"), program("jobs")}})
		await(t, p, "a", "the end", allEnded)
	}
	for _, c := range []struct {
		how  preview.Preparation
		want int
	}{{preview.PrepareNever, 0}, {preview.PrepareOnce, 1}, {preview.PrepareOnce, 1}, {preview.PrepareAgain, 2}} {
		if run(c.how); count() != c.want {
			t.Errorf("prepared %d times, want %d", count(), c.want)
		}
	}
	// A copy that is made again has nothing in it.
	p.StopIn(dir)
	if p.RunsIn(dir) {
		t.Error("a preview that has ended runs")
	}
	if run(preview.PrepareOnce); count() != 3 {
		t.Errorf("prepared %d times after the folder was deleted, want 3", count())
	}
}

func TestAnAppIsNotStartedWhenItCouldNotBePrepared(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	start(t, p, of("a"), preview.App{Programs: []preview.Place{
		preview.Program{Name: "web", Folder: dir, Prepare: app("exit", "4"), Start: app("append", "started")}.In(dir),
		preview.Program{Name: "api", Folder: dir, Start: app("page")}.In(dir),
	}})
	// The other one runs all the same.
	both := await(t, p, "a", "one page", func(s ...preview.ProgramState) bool {
		return len(s) == 2 && s[0].Phase == preview.Ended && s[1].Phase == preview.Running
	})
	if web := both[0]; web.End != preview.EndedPreparing || web.Code == nil || *web.Code != 4 {
		t.Errorf("%+v", web)
	}
	if _, err := os.Stat(filepath.Join(dir, "started")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("it was started: %v", err)
	}
}

func TestTheVariablesOfAProgram(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "ours")
	t.Setenv("FROM_THE_TERMINAL", "yes")
	folder, task := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(task, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "web", ".env.local"), []byte("SECRET=sesame\nPORT=3000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := previews(t)
	start(t, p, of("a"), preview.App{Programs: []preview.Place{
		preview.Program{
			Name: "web", Folder: folder, Within: "web", Variables: ".env.local",
			Start: app("print", "SECRET", "PORT", "JOB_QUEUE_PORT", "JOB_QUEUE_URL", "WALLFACER_SERVER_API_KEY", "FROM_THE_TERMINAL", "BROWSER", "{port}"),
		}.In(task),
		preview.Program{Name: "job queue", Folder: folder, Start: app("print", "SECRET", "PORT")}.In(task),
	}})
	await(t, p, "a", "the end", allEnded)
	values := func(program string) map[string]string {
		of := map[string]string{}
		for line := range strings.Lines(follow(t, p, "a", program)) {
			if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
				of[name] = value
			}
		}
		return of
	}
	web, queue := values("web"), values("job queue")
	for name, want := range map[string]string{
		"SECRET": "sesame", "WALLFACER_SERVER_API_KEY": "", "FROM_THE_TERMINAL": "yes", "BROWSER": "none",
		"JOB_QUEUE_PORT": queue["PORT"], "JOB_QUEUE_URL": "http://localhost:" + queue["PORT"],
	} {
		if web[name] != want {
			t.Errorf("web has %s=%q, want %q", name, web[name], want)
		}
	}
	if web["PORT"] == "3000" || web["PORT"] == queue["PORT"] || web["PORT"] == "" {
		t.Errorf("the ports are %q and %q", web["PORT"], queue["PORT"])
	}
	if _, ok := web[web["PORT"]]; !ok {
		t.Errorf("{port} was not replaced: %v", web)
	}
	if queue["SECRET"] != "" {
		t.Error("the variables of one program went to the other")
	}
	if _, err := os.Stat(filepath.Join(task, "web", ".env.local")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the variables are in the copy: %v", err)
	}
}

func TestAProgramWithoutItsVariablesDoesNotStart(t *testing.T) {
	p, dir := previews(t), t.TempDir()
	start(t, p, of("a"), preview.App{Programs: []preview.Place{
		preview.Program{Name: "web", Folder: dir, Variables: ".env.local", Start: app("page")}.In(t.TempDir()),
	}})
	web := await(t, p, "a", "the end", allEnded)[0]
	if web.End != preview.EndedNotStarted || !strings.Contains(follow(t, p, "a", "web"), ".env.local") {
		t.Errorf("%+v: %q", web, follow(t, p, "a", "web"))
	}
}

// A page that talks to another program prints where that one is.
func TestAPageIsNotTakenFromAnotherProgram(t *testing.T) {
	p := previews(t)
	start(t, p, of("a"), one(t.TempDir(), app("elsewhere")))
	other := await(t, p, "a", "a page", allRun)[0].Address
	start(t, p, of("b"), one(t.TempDir(), "echo proxy to "+other+" && "+app("elsewhere")))
	if web := await(t, p, "b", "a page", allRun)[0]; web.Address == other || web.Address == "" {
		t.Errorf("address = %q, and that of the other one is %q", web.Address, other)
	}
}

func TestOnlySoManyRunAtOnce(t *testing.T) {
	p := previews(t)
	for i := range preview.AtOnce {
		app := one(t.TempDir(), app("silent"))
		app.Label = fmt.Sprintf("Task %d", i)
		start(t, p, of(app.Label), app)
	}
	err := p.Start(of("another"), one(t.TempDir(), app("silent")))
	full, ok := errors.AsType[*preview.FullError](err)
	if !ok || len(full.Running) != preview.AtOnce || full.Running[0] != "Task 0" {
		t.Fatalf("err = %v", err)
	}
	// Starting one of them again is not another one, and one that has ended does not count.
	start(t, p, of("Task 0"), one(t.TempDir(), app("exit", "0")))
	await(t, p, "Task 0", "the end", allEnded)
	start(t, p, of("another"), one(t.TempDir(), app("silent")))
}

func TestNothingRunsAfterTheClose(t *testing.T) {
	p := preview.New()
	start(t, p, of("a"), one(t.TempDir(), app("page")))
	address := await(t, p, "a", "a page", allRun)[0].Address
	p.Close()
	if resp, err := http.Get(address); err == nil {
		_ = resp.Body.Close()
		t.Error("the page still answers")
	}
	if err := p.Start(of("a"), one(t.TempDir(), app("page"))); !errors.Is(err, preview.ErrClosed) {
		t.Errorf("err = %v", err)
	}
}

func TestTidyTellsWhatIsWrong(t *testing.T) {
	good := preview.Program{Name: "web", Folder: "/tally", Start: "npm run dev"}
	with := func(fn func(*preview.Program)) preview.Program { p := good; fn(&p); return p }
	for name, c := range map[string]struct {
		programs []preview.Program
		want     error
	}{
		"no name":           {[]preview.Program{with(func(p *preview.Program) { p.Name = " " })}, preview.ErrName},
		"a name of digits":  {[]preview.Program{with(func(p *preview.Program) { p.Name = "1" })}, preview.ErrName},
		"the same name":     {[]preview.Program{good, with(func(p *preview.Program) { p.Name = "WEB" })}, preview.ErrTwice},
		"the same variable": {[]preview.Program{with(func(p *preview.Program) { p.Name = "a b" }), with(func(p *preview.Program) { p.Name = "a-b" })}, preview.ErrTwice},
		"no command":        {[]preview.Program{with(func(p *preview.Program) { p.Start = "" })}, preview.ErrStart},
		"outside":           {[]preview.Program{with(func(p *preview.Program) { p.Within = "../other" })}, preview.ErrWithin},
		"a whole path":      {[]preview.Program{with(func(p *preview.Program) { p.Within = "/etc" })}, preview.ErrWithin},
		"too many":          {make([]preview.Program, preview.MostPrograms+1), preview.ErrMany},
	} {
		if _, err := preview.Tidy(c.programs); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	tidy, err := preview.Tidy([]preview.Program{{Name: " web ", Folder: "/tally", Within: "./frontend/", Start: " npm run dev\n"}, {Name: "api", Within: ".", Start: "make"}})
	if err != nil || tidy[0] != (preview.Program{Name: "web", Folder: "/tally", Within: "frontend", Start: "npm run dev"}) || tidy[1].Within != "" {
		t.Errorf("%+v, %v", tidy, err)
	}
}
