// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package page_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/page"
)

// write puts files into the folder, the first one as the oldest.
func write(t *testing.T, f page.Folder, names ...string) {
	t.Helper()
	at := time.Now().Add(-time.Hour)
	for i, name := range names {
		path := filepath.Join(f.Dir(), filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		changed := at.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, changed, changed); err != nil {
			t.Fatal(err)
		}
	}
}

// listed returns the paths in the list, with a + before one that belongs to another.
func listed(t *testing.T, f page.Folder) []string {
	t.Helper()
	files, err := f.List()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(files))
	for i, file := range files {
		if names[i] = file.Path; file.Part {
			names[i] = "+" + file.Path
		}
	}
	return names
}

func TestList(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name        string
		files, want []string
	}{
		{"nothing", nil, nil},
		{"the one that changed last first", []string{"a.html", "c.htm", "b.html"}, []string{"b.html", "c.htm", "a.html"}},
		{"a picture beside pages is one itself", []string{"plan.html", "map.svg"}, []string{"map.svg", "plan.html"}},
		{"what a page is made of, and what no browser shows", []string{"plan.html", "plan.css", "plan.json", "main.go"}, []string{"plan.html"}},
		{"a folder that begins with an index", []string{"month/index.html", "month/days.html", "month/img/clock.svg", "month/more/index.html"}, []string{"+month/more/index.html", "+month/img/clock.svg", "+month/days.html", "month/index.html"}},
		{"a folder without an index", []string{"month/days.html", "month/hours.html", "month/clock.svg"}, []string{"+month/clock.svg", "month/hours.html", "month/days.html"}},
		{"a folder of pictures", []string{"screens/a.png", "screens/b.png"}, []string{"screens/b.png", "screens/a.png"}},
		{"hidden folders and packages", []string{".cache/a.html", "node_modules/b.html", "a.html"}, []string{"a.html"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := page.Of(t.TempDir())
			write(t, f, tt.files...)
			if got := listed(t, f); !slices.Equal(got, tt.want) {
				t.Errorf("listed %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := page.Of(t.TempDir())
	write(t, f, "plan.html", "month/index.html", "month/days.html", "month/style.css", "week/mon.html", "week/tue.html")
	for _, name := range []string{"", ".", "month", "month/days.html", "../plan.html", "gone.html"} {
		if err := f.Delete(name); !errors.Is(err, page.ErrNotFound) {
			t.Errorf("delete %q: %v, want that there is no such page", name, err)
		}
	}
	for _, name := range []string{"month/index.html", "week/mon.html"} {
		if err := f.Delete(name); err != nil {
			t.Fatal(err)
		}
	}
	if got := listed(t, f); !slices.Equal(got, []string{"week/tue.html", "plan.html"}) {
		t.Errorf("%v are left, want the others alone", got)
	}
	if _, err := os.Stat(filepath.Join(f.Dir(), "month")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("what the page was made of is still there: %v", err)
	}
}

// TestTell holds that an agent, which works elsewhere, gets the whole path, and gets the same
// text each time.
func TestTell(t *testing.T) {
	t.Chdir(t.TempDir())
	f := page.Of("data")
	told := f.Tell()
	if !filepath.IsAbs(f.Dir()) || !strings.Contains(told, f.Dir()) {
		t.Errorf("an agent is told %q, want the whole path of the folder", told)
	}
	if err := f.Make(); err != nil {
		t.Fatal(err)
	}
	write(t, f, "plan.html")
	if again := f.Tell(); again != told {
		t.Errorf("an agent is told %q, and before %q", again, told)
	}
	if info, err := os.Stat(filepath.Join("data", "pages")); err != nil || !info.IsDir() {
		t.Errorf("the folder was not made: %v", err)
	}
}

// TestNoFolder holds that a folder that cannot be there is an error, and not one without pages.
func TestNoFolder(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := page.Of(file)
	what := file + " is not a folder" // on every system: Windows calls it missing, as before the first page
	if _, err := f.List(); err == nil || !strings.Contains(err.Error(), what) {
		t.Errorf("list the pages: %v, want that %s", err, what)
	}
	if err := f.Make(); err == nil {
		t.Error("no error when it is made")
	}
	if err := f.Delete("plan.html"); err == nil || !strings.Contains(err.Error(), what) {
		t.Errorf("delete a page: %v, want that %s", err, what)
	}
}

// TestLockedFolder holds that a folder which cannot be read hides only its own pages, and that a
// page which cannot be deleted is an error and stays.
func TestLockedFolder(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("nothing is locked for this user")
	}
	f := page.Of(t.TempDir())
	write(t, f, "plan.html", "month/index.html", "secret/index.html")
	lock := func(name string, mode os.FileMode) {
		at := filepath.Join(f.Dir(), name)
		if err := os.Chmod(at, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(at, 0o755) }) // the temporary folder would stay otherwise
	}
	lock("secret", 0)
	lock("month", 0o555)
	want := []string{"month/index.html", "plan.html"}
	if got := listed(t, f); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if err := f.Delete("month/index.html"); err == nil {
		t.Error("no error when the page cannot be deleted")
	}
	if got := listed(t, f); !slices.Equal(got, want) {
		t.Errorf("after that got %v, want %v", got, want)
	}
}

// TestIn finds the pages that agents have written into a repository.
func TestIn(t *testing.T) {
	t.Parallel()
	repository := t.TempDir()
	f := page.In(repository)
	write(t, f, "plan.html")
	if got := listed(t, f); !slices.Equal(got, []string{"plan.html"}) || f.Dir() != filepath.Join(repository, "artifacts") {
		t.Errorf("%v in %s", got, f.Dir())
	}
}
