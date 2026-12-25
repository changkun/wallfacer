// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// newChoice returns the choice of somebody who chose nothing, and the folder where the
// sound for whisper-cli is.
func newChoice(t *testing.T) (*speech.Choice, string) {
	t.Helper()
	dir := t.TempDir()
	return speech.New(filepath.Join(dir, "recording.json"), &speechtest.Keeper{}, filepath.Join(dir, "sound")), filepath.Join(dir, "sound")
}

func change(t *testing.T, c *speech.Choice, fn func(*speech.Settings)) {
	t.Helper()
	if err := c.Change(fn); err != nil {
		t.Fatal(err)
	}
}

func byProgram(p speechtest.Program) func(*speech.Settings) {
	return func(s *speech.Settings) { s.By, s.Program, s.Model = speech.ByProgram, p.Path, p.Model }
}

func listenerOf(t *testing.T, c *speech.Choice) (speech.Listener, speech.Hint) {
	t.Helper()
	l, hint, err := c.Listener()
	if err != nil {
		t.Fatal(err)
	}
	return l, hint
}

func TestProgram(t *testing.T) {
	p := speechtest.Whisper(t, speechtest.Listens)
	c, dir := newChoice(t)
	change(t, c, byProgram(p))
	l, hint := listenerOf(t, c)
	sound := speechtest.Join(speechtest.Tone(300, second), speechtest.Quiet(second), speechtest.Tone(500, second))
	lines, err := l.Listen(t.Context(), sound, hint)
	if want := []speech.Line{{Text: " Tone 300."}, {At: 2 * second, Text: " Tone 500."}}; err != nil || !slices.Equal(lines, want) {
		t.Fatalf("got %v, %v, want %v", lines, err, want)
	}
	if !l.Timed() {
		t.Error("its lines have times")
	}
	hint.Language, hint.Words = "de", []string{"Wallfacer", "Ben Ott"}
	if _, err := l.Listen(t.Context(), sound, hint); err != nil {
		t.Fatal(err)
	}
	calls := p.Calls(t)
	for i, want := range []string{"-m " + p.Model + " -f * -l auto -oj -of * -np", "-m " + p.Model + " -f * -l de -oj -of * -np --prompt Wallfacer, Ben Ott"} {
		call := slices.Clone(calls[i])
		call[3], call[8] = "*", "*"
		if got := strings.Join(call, " "); got != want {
			t.Errorf("it was started with %s, want %s", got, want)
		}
	}
	wantEmpty(t, dir)
}

// wantEmpty checks that no sound is left.
func wantEmpty(t *testing.T, dir string) {
	t.Helper()
	if left, err := os.ReadDir(dir); err != nil && !os.IsNotExist(err) || len(left) > 0 {
		t.Errorf("sound is left: %v, %v", left, err)
	}
}

func TestProgram_Problems(t *testing.T) {
	for does, want := range map[string]string{speechtest.Fails: "failed to initialize whisper context", speechtest.Silent: "wrote no answer"} {
		t.Run(does, func(t *testing.T) {
			c, dir := newChoice(t)
			change(t, c, byProgram(speechtest.Whisper(t, does)))
			l, hint := listenerOf(t, c)
			_, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint)
			if speech.ProblemOf(err) != speech.Failed || !strings.Contains(err.Error(), want) {
				t.Errorf("got %v, want %q in it", err, want)
			}
			wantEmpty(t, dir)
		})
	}
	t.Run("no program", func(t *testing.T) {
		c, _ := newChoice(t)
		p := speechtest.Whisper(t, speechtest.Listens)
		p.Path = p.Model // a file that is no program
		change(t, c, byProgram(p))
		l, hint := listenerOf(t, c)
		if _, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint); speech.ProblemOf(err) != speech.NoProgram {
			t.Errorf("got %v", err)
		}
	})
}

// TestProgram_Stopped checks that a program does not go on when nobody waits for it, and
// that the next one waits until it is gone.
func TestProgram_Stopped(t *testing.T) {
	p := speechtest.Whisper(t, speechtest.Hangs)
	c, dir := newChoice(t)
	change(t, c, byProgram(p))
	l, hint := listenerOf(t, c)
	started := func() bool { return len(p.Calls(t)) > 0 }

	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() {
		_, err := l.Listen(ctx, speechtest.Tone(300, second), hint)
		first <- err
	}()
	waittest.For(t, testwait.Limit, started)

	busy, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := l.Listen(busy, speechtest.Tone(300, second), hint); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second one: %v", err)
	}
	if n := len(p.Calls(t)); n != 1 {
		t.Errorf("%d programs were started at once", n)
	}
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	wantEmpty(t, dir)
}
