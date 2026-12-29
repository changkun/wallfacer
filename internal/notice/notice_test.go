// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
)

// system is what a computer shows, or cannot.
type system struct {
	shown []string
	err   error
}

func (s *system) show(_ context.Context, n notice.Notice) error {
	if s.err == nil {
		s.shown = append(s.shown, n.Title)
	}
	return s.err
}

// read returns the titles that wait on ch.
func read(ch <-chan notice.Notice) []string {
	var titles []string
	for len(ch) > 0 {
		titles = append(titles, (<-ch).Title)
	}
	return titles
}

func TestNoticeGoesToWhereThePersonSeesIt(t *testing.T) {
	ctx := t.Context()
	var s system
	c := notice.NewCrier(s.show)

	c.Say(ctx, notice.Notice{Title: "no page"})
	quiet, stopQuiet := c.Listen(false)
	defer stopQuiet()
	c.Say(ctx, notice.Notice{Title: "a page that is only seen when one looks"})
	loud, stopLoud := c.Listen(true)
	c.Say(ctx, notice.Notice{Title: "a page that shows it"})
	stopLoud()
	c.Say(ctx, notice.Notice{Title: "that page is closed"})

	if want := []string{"no page", "a page that is only seen when one looks", "that page is closed"}; !slices.Equal(s.shown, want) {
		t.Errorf("the system shows %q, want %q", s.shown, want)
	}
	if got, want := read(loud), []string{"a page that shows it"}; !slices.Equal(got, want) {
		t.Errorf("the page shows %q, want %q", got, want)
	}
	if got, want := read(quiet), []string{"a page that is only seen when one looks", "a page that shows it", "that page is closed"}; !slices.Equal(got, want) {
		t.Errorf("the quiet page has %q, want %q", got, want)
	}
}

func TestNoticeThatNobodySawWaitsForAPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := system{err: errors.New("no desktop")}
		c := notice.NewCrier(s.show)
		c.Say(t.Context(), notice.Notice{Title: "old"})
		time.Sleep(50 * time.Minute)
		c.Say(t.Context(), notice.Notice{Title: "new"})
		time.Sleep(20 * time.Minute)
		page, stop := c.Listen(false)
		defer stop()
		if got, want := read(page), []string{"new"}; !slices.Equal(got, want) {
			t.Errorf("the page gets %q, want %q", got, want)
		}
		again, stopAgain := c.Listen(false)
		defer stopAgain()
		if got := read(again); len(got) != 0 {
			t.Errorf("the next page gets %q too", got)
		}
	})
}

// TestNoticeWithoutASystem holds that a computer which shows nothing by itself, as a Mac,
// keeps a notice for the next page, and gives it once.
func TestNoticeWithoutASystem(t *testing.T) {
	c := notice.NewCrier(nil)
	c.Say(t.Context(), notice.Notice{Title: "no page"})
	first, stop := c.Listen(false)
	defer stop()
	c.Say(t.Context(), notice.Notice{Title: "a page that is only seen when one looks"})
	if got, want := read(first), []string{"no page", "a page that is only seen when one looks"}; !slices.Equal(got, want) {
		t.Errorf("the page gets %q, want %q", got, want)
	}
	next, stopNext := c.Listen(true)
	defer stopNext()
	if got := read(next); len(got) != 0 {
		t.Errorf("the next page gets %q too", got)
	}
}

// The system can take a while to say that it shows nothing.
func TestNoticeReachesAPageThatOpensMeanwhile(t *testing.T) {
	var c *notice.Crier
	var page <-chan notice.Notice
	c = notice.NewCrier(func(context.Context, notice.Notice) error {
		page, _ = c.Listen(false)
		return errors.New("no desktop")
	})
	c.Say(t.Context(), notice.Notice{Title: "now"})
	if got, want := read(page), []string{"now"}; !slices.Equal(got, want) {
		t.Errorf("the page gets %q, want %q", got, want)
	}
	next, _ := c.Listen(false)
	if got := read(next); len(got) != 0 {
		t.Errorf("the next page gets %q too", got)
	}
}

// A page that takes nothing any more, as in a computer that sleeps, holds up
// neither the others nor the system.
func TestPageThatIsStuck(t *testing.T) {
	s := system{err: errors.New("no desktop")}
	c := notice.NewCrier(s.show)
	for range 100 {
		c.Say(t.Context(), notice.Notice{Title: "early"})
	}
	_, stop := c.Listen(true)
	defer stop()
	s.err = nil
	c.Say(t.Context(), notice.Notice{Title: "late"})
	if want := []string{"late"}; !slices.Equal(s.shown, want) {
		t.Errorf("the system shows %q, want %q", s.shown, want)
	}
}

// programs puts a folder with these programs before the others of the computer.
func programs(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))
}

// TestSystem_ShowsNothingUnderTheNameOfAnother holds that macOS, where only a script could
// show a message, and Windows show none, whatever programs there are.
func TestSystem_ShowsNothingUnderTheNameOfAnother(t *testing.T) {
	programs(t, map[string]string{"osascript": "exit 0", "notify-send": "exit 0"})
	if want := runtime.GOOS != "darwin" && runtime.GOOS != "windows"; (notice.System() != nil) != want {
		t.Errorf("%s shows messages: %v, want %v", runtime.GOOS, !want, want)
	}
	t.Setenv("PATH", t.TempDir())
	if notice.System() != nil {
		t.Error("a computer without a program for messages shows them")
	}
}

func TestSystemIsGivenTheTextsAsTheyAre(t *testing.T) {
	said := filepath.Join(t.TempDir(), "said")
	programs(t, map[string]string{"notify-send": `for a in "$@"; do printf '%s\n' "$a"; done > '` + said + "'"})
	show := notice.System()
	if show == nil {
		t.Skip("this system has no command that shows a message")
	}
	n := notice.Notice{Title: `-e "quit"`, Text: `$(date) at 9 <img>`}
	if err := show(t.Context(), n); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(said)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--app-name=Wallfacer\n--\n" + n.Title + "\n$(date) at 9 &lt;img&gt;\n"; string(got) != want {
		t.Errorf("the command gets %q, want %q", got, want)
	}

	programs(t, map[string]string{"notify-send": "echo 'no display' >&2\nexit 3"})
	if err := show(t.Context(), n); err == nil || !strings.Contains(err.Error(), "no display") {
		t.Errorf("a command that fails answers %v", err)
	}
}

func TestAddress_OpensTheWorkspace(t *testing.T) {
	for _, tt := range []struct{ path, workspace, want string }{
		{"/board?task=t1", "w1", "/board?task=t1&ws=w1"},
		{"/shipping", "w1", "/shipping?ws=w1"},
		{"/schedule?event=e1", "", "/schedule?event=e1"},
		{":", "w1", ":"},
	} {
		if got := (notice.Notice{Path: tt.path, Workspace: tt.workspace}).Address(); got != tt.want {
			t.Errorf("%s in %q: %s, want %s", tt.path, tt.workspace, got, tt.want)
		}
	}
}
