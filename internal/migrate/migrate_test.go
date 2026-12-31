// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/running"
)

// A home is the folder of a person, as an earlier version has left it.
type home struct {
	*testing.T
	backup.Place
}

// homeWith makes a folder with files, by their paths in it.
func homeWith(t *testing.T, files map[string]string) home {
	t.Helper()
	dir := t.TempDir()
	h := home{t, backup.Place{Config: dir, Data: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}}
	h.write(files)
	return h
}

func (h home) write(files map[string]string) {
	h.Helper()
	for name, content := range files {
		h.must(os.MkdirAll(filepath.Dir(h.path(name)), 0o755))
		h.must(os.WriteFile(h.path(name), []byte(content), 0o644))
	}
}

func (h home) path(name string) string { return filepath.Join(h.Config, filepath.FromSlash(name)) }

func (h home) must(err error) {
	h.Helper()
	if err != nil {
		h.Fatal(err)
	}
}

// migrated has the present version start in the folder.
func (h home) migrated() home {
	h.Helper()
	h.must(migrate.Run(h.Place))
	return h
}

func (h home) read(name string) string {
	h.Helper()
	raw, err := os.ReadFile(h.path(name))
	h.must(err)
	return string(raw)
}

func (h home) has(name string) bool {
	_, err := os.Lstat(h.path(name))
	return err == nil
}

// all returns the content of every file, by its path. Whoever is not interested in what was
// kept from before leaves it out.
func (h home) all(before bool) map[string]string {
	h.Helper()
	files := map[string]string{}
	h.must(filepath.WalkDir(h.Config, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		isBefore := strings.HasPrefix(d.Name(), backup.MigrationPrefix)
		switch {
		case d.IsDir() && isBefore && !before:
			return fs.SkipDir
		case !d.IsDir() && d.Name() != folderlock.Name:
			raw, err := os.ReadFile(path)
			rel, _ := filepath.Rel(h.Config, path)
			files[filepath.ToSlash(rel)] = string(raw)
			return err
		}
		return nil
	}))
	return files
}

// before returns the folder with what was replaced, which has to be the only one.
func (h home) before() string {
	h.Helper()
	found, err := filepath.Glob(h.path(backup.MigrationPrefix + "*"))
	h.must(err)
	if len(found) != 1 {
		h.Fatalf("folders from before = %v, want one", found)
	}
	return filepath.Base(found[0])
}

// fields reads an object of JSON.
func fields(t *testing.T, raw string) map[string]any {
	t.Helper()
	var all map[string]any
	if err := json.Unmarshal([]byte(raw), &all, jsonopt.Read); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	return all
}

const (
	aWorkspace = "0123456789abcdef"
	aTask      = "11111111-1111-4111-8111-111111111111"
	taskPath   = "data/" + aWorkspace + "/" + aTask + "/"
	aList      = `[{"id":"w1","folders":["/code"],"data_key":"` + aWorkspace + `"}]`
)

// earlier is a folder with something of each kind that has changed.
func earlier() map[string]string {
	return map[string]string{
		".env":                              "ANTHROPIC_API_KEY=sk-1\nWALLFACER_PLANNING_WINDOW_DAYS=7\n",
		"server.json":                       `{"server":"https://team.example","id":"c1"}`,
		"workspace-groups.json":             `[{"name":"Shop","workspaces":["/code/shop"]}]`,
		"planning/k/messages.jsonl":         `{"role":"assistant","content":"Hi","raw_output":"{\"type\":\"result\",\"result\":\"Hi\"}\n"}` + "\n",
		"planning/k/session.json":           `{"session_id":"s1"}`,
		"github/token.json":                 `{"token":"t"}`,
		"cookie-key":                        "a key of sessions that are gone",
		taskPath + "task.json":              `{"id":"` + aTask + `","prompt":"Do it","status":"done","schema_version":2,"model":"opus"}`,
		taskPath + "traces/0001.json":       `{"id":1,"event_type":"feedback","data":{"message":"Shorter"},"created_at":"2026-01-02T03:04:05Z"}`,
		taskPath + "outputs/turn-0001.json": `{"type":"result","result":"Done"}`,
	}
}

func TestAFolderIsConvertedOnce(t *testing.T) {
	h := homeWith(t, earlier())
	was := h.all(false)
	if due, err := migrate.Due(h.Place); err != nil || !due {
		t.Fatalf("due = %v, %v, want an earlier form to be found", due, err)
	}
	h.migrated()
	is := h.all(true)
	for _, name := range []string{"format.json", "data/format.json"} {
		if is[name] == "" {
			t.Errorf("%s does not say which form the folder has", name)
		}
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		t.Errorf("due = %v, %v after everything was converted", due, err)
	}
	if h.migrated(); !maps.Equal(is, h.all(true)) {
		t.Error("a second start has changed something")
	}

	// Everything that is not the same any more is still there as it was.
	before := h.before()
	for name, content := range was {
		switch name {
		case ".env":
			if kept := is[before+"/.env"]; kept != "WALLFACER_PLANNING_WINDOW_DAYS=7\n" {
				t.Errorf("kept of the settings %q, want no key among them", kept)
			}
		case "github/token.json":
			if h.has("github") || strings.Contains(strings.Join(slices.Collect(maps.Keys(is)), " "), "token.json") {
				t.Error("a borrowed token is still there")
			}
		case "cookie-key":
			if h.has(name) {
				t.Error("the key of the earlier sessions is still there")
			}
		default:
			now := strings.Replace(name, "planning/", "agent-sessions/", 1)
			if is[now] != content && is[before+"/"+now] != content {
				t.Errorf("%s is nowhere as it was", name)
			}
		}
	}
	if info, err := os.Stat(h.path(before)); err != nil || info.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" {
		t.Errorf("others can read what was kept: %v, %v", info.Mode(), err)
	}
}

// Whatever a start did not get done, because a file could not be read, the next one does.
func TestAConversionThatWasCutShortIsFinished(t *testing.T) {
	want := homeWith(t, earlier()).migrated().all(false)
	files := earlier()
	const output = taskPath + "outputs/turn-0001.json"
	delete(files, output)
	h := homeWith(t, files)
	h.must(os.MkdirAll(h.path(output), 0o755)) // a folder is in the way
	if err := migrate.Run(h.Place); err == nil {
		t.Fatal("the server starts with tasks that are not converted")
	}
	if !h.has("format.json") || h.has("data/format.json") {
		t.Error("it is not known that the chats are done and the tasks are not")
	}
	h.must(os.Remove(h.path(output)))
	h.write(map[string]string{output: earlier()[output]})
	is := h.migrated().all(false)
	if len(is) != len(want) {
		t.Errorf("files = %v, want as many as %v", slices.Sorted(maps.Keys(is)), slices.Sorted(maps.Keys(want)))
	}
	if is[taskPath+"task.json"] != want[taskPath+"task.json"] {
		// The time of the file stands for one that the task did not have.
		if a, b := fields(t, is[taskPath+"task.json"]), fields(t, want[taskPath+"task.json"]); a["model_override"] != b["model_override"] {
			t.Errorf("the task is %v, want %v", a, b)
		}
	}
}

func TestANewFolderHasThePresentForm(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing":        nil,
		"the settings":   {".env": "ANTHROPIC_API_KEY=key\n"},
		"a server began": {".env": "", "server.lock": "", "moved.json": "{}", "data/running/address": "localhost:8080"},
	} {
		h := homeWith(t, files)
		was := h.all(true)
		if due, err := migrate.Due(h.Place); err != nil || due {
			t.Errorf("%s: due = %v, %v before the first start", name, due, err)
		}
		h.migrated()
		if is := h.all(true); len(is) != len(was)+2 || !h.has("format.json") || !h.has("data/format.json") {
			t.Errorf("%s: files = %v, want the two that say which form the folder has", name, is)
		}
		// What is then made has the present form.
		h.write(map[string]string{"workspaces.json": "[]"})
		if due, err := migrate.Due(h.Place); err != nil || due {
			t.Errorf("%s: due = %v, %v after the first start", name, due, err)
		}
	}
	h := homeWith(t, nil)
	missing := backup.Place{Config: h.path("nowhere"), Data: h.path("nowhere/data"), EnvFile: h.path("nowhere/.env")}
	h.must(migrate.Run(missing))
	if h.has("nowhere") {
		t.Error("a folder was made for somebody who has none")
	}
}

// Other programs can have the folder ~/.latere before a Wallfacer has.
func TestTheFilesOfAnotherProgramStay(t *testing.T) {
	files := map[string]string{"github/token.json": "theirs", "cookie-key": "theirs", "other.json": "theirs"}
	h := homeWith(t, files).migrated()
	for name, content := range files {
		if !h.has(name) || h.read(name) != content {
			t.Errorf("%s is not as it was", name)
		}
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		t.Errorf("due = %v, %v after the start", due, err)
	}
}

func TestTheFolderOfALaterVersionIsLeftAlone(t *testing.T) {
	for _, name := range []string{"format.json", "data/format.json"} {
		files := earlier()
		files[name] = `{"format":99}`
		h := homeWith(t, files)
		was := h.all(true)
		if err := migrate.Run(h.Place); !errors.Is(err, migrate.ErrNewer) {
			t.Errorf("with %s of a later version: %v", name, err)
		}
		if !maps.Equal(was, h.all(true)) {
			t.Errorf("with %s of a later version something has changed", name)
		}
	}
}

func TestAFolderInUseIsNotConverted(t *testing.T) {
	h := homeWith(t, earlier())
	was := h.all(true)
	lock, err := folderlock.Use(h.Config)
	h.must(err)
	if err := migrate.Run(h.Place); !errors.Is(err, migrate.ErrInUse) {
		t.Errorf("while another one uses the folder: %v", err)
	}
	if !maps.Equal(was, h.all(true)) {
		t.Error("something has changed while another one uses the folder")
	}
	lock.Close()
	h.migrated()
	lock, err = folderlock.Use(h.Config)
	h.must(err)
	defer lock.Close()
	h.migrated() // which has nothing to do, so that several can start
}

func TestAnotherOneCanStartBesideItWithTasksOfItsOwn(t *testing.T) {
	h := homeWith(t, earlier()).migrated()
	lock, err := folderlock.Use(h.Config)
	h.must(err)
	defer lock.Close()
	p := h.Place
	for _, folder := range []string{"nowhere", "empty", "taken"} {
		p.Data = filepath.Join(t.TempDir(), folder)
		switch folder {
		case "empty":
			h.must(os.Mkdir(p.Data, 0o755))
		case "taken": // as a server does before it converts anything
			server, err := running.Take(p.Data)
			h.must(err)
			defer server.Close()
		}
		h.must(migrate.Run(p))
		// The tasks that it then makes have the present form.
		h.must(os.Mkdir(filepath.Join(p.Data, "0123456789abcdef"), 0o755))
		h.must(migrate.Run(p))
	}
}

// A number that cannot be read may stand for anything.
func TestADamagedNumberEndsTheStart(t *testing.T) {
	h := homeWith(t, map[string]string{"format.json": "{"})
	if err := migrate.Run(h.Place); err == nil {
		t.Error("the folder is used although nobody knows its form")
	}
	if _, err := migrate.Due(h.Place); err == nil {
		t.Error("nobody is told that the form is not known")
	}
}

func TestTasksInAnotherFolderKeepThereWhatTheyWere(t *testing.T) {
	h := homeWith(t, map[string]string{".env": ""})
	h.Data = t.TempDir()
	dir := filepath.Join(h.Data, aWorkspace, aTask)
	h.must(os.MkdirAll(dir, 0o755))
	h.must(os.WriteFile(filepath.Join(dir, "task.json"), []byte(`{"id":"`+aTask+`","prompt":"Do it"}`), 0o644))
	h.migrated()
	kept, err := filepath.Glob(filepath.Join(h.Data, backup.MigrationPrefix+"*", aWorkspace, aTask, "task.json"))
	if err != nil || len(kept) != 1 {
		t.Errorf("kept = %v, %v", kept, err)
	}
}
