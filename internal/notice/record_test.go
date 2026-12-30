// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
)

func titlesOf(t *testing.T, c *notice.Crier) []string {
	t.Helper()
	told, err := c.Told()
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 0, len(told))
	for _, n := range told {
		titles = append(titles, n.Title)
	}
	return titles
}

// A notice goes from the screen by itself, and is still found after that and after the server
// was started again.
func TestToldIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	synctest.Test(t, func(t *testing.T) {
		c := notice.NewCrier(nil)
		if got := titlesOf(t, c); len(got) != 0 {
			t.Errorf("a crier without a record has told %q", got)
		}
		c.Keep(notice.NewRecord(path))
		c.Say(t.Context(), notice.Notice{Title: "first", Workspace: "one"})
		time.Sleep(13 * 24 * time.Hour)
		c.Say(t.Context(), notice.Notice{Title: "second", Workspace: "two"})

		again := notice.NewCrier(nil)
		kept := notice.NewRecord(path)
		again.Keep(kept)
		if got, want := titlesOf(t, again), []string{"second", "first"}; !slices.Equal(got, want) {
			t.Errorf("told %q, want %q", got, want)
		}
		if err := kept.Forget("two"); err != nil {
			t.Fatal(err)
		}
		if got, want := titlesOf(t, again), []string{"first"}; !slices.Equal(got, want) {
			t.Errorf("without the workspace told %q, want %q", got, want)
		}
		time.Sleep(24 * time.Hour)
		if got := titlesOf(t, again); len(got) != 0 {
			t.Errorf("after two weeks told %q", got)
		}
	})
}

func TestToldHasAnEnd(t *testing.T) {
	c := notice.NewCrier(nil)
	c.Keep(notice.NewRecord(filepath.Join(t.TempDir(), "notices.json")))
	for i := range 60 {
		c.Say(t.Context(), notice.Notice{Title: fmt.Sprint(i)})
	}
	if got := titlesOf(t, c); len(got) != 50 || got[0] != "59" || got[49] != "10" {
		t.Errorf("told %d: %q", len(got), got)
	}
}

// A file that cannot be read is an error for who asks, and no reason not to tell the person.
func TestToldThatCannotBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := notice.NewCrier(nil)
	c.Keep(notice.NewRecord(path))
	page, stop := c.Listen(true)
	defer stop()
	c.Say(t.Context(), notice.Notice{Title: "still said"})
	if got := read(page); !slices.Equal(got, []string{"still said"}) {
		t.Errorf("the page gets %q", got)
	}
	if told, err := c.Told(); err == nil {
		t.Errorf("told %v from a file that is broken", told)
	}
}
