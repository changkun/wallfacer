// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/place"
)

// does is a place whose only agent does what a test says.
type does struct {
	place.Place
	work func(ctx context.Context, told place.Told) (int, error)
}

func (d does) Ask(ctx context.Context, _ place.Run, told place.Told) (int, error) {
	return d.work(ctx, told)
}

// answers has an agent give its answer.
func answers(t *testing.T, told place.Told) {
	t.Helper()
	line := []byte(`{"type":"result","subtype":"success","is_error":false,"result":"done","stop_reason":"end_turn"}` + "\n")
	for _, to := range []io.Writer{told.Agent, told.Stdout} {
		if _, err := to.Write(line); err != nil {
			t.Error(err)
		}
	}
}

func askOn(t *testing.T, silence time.Duration, run agentRun, work func(ctx context.Context, told place.Told) (int, error)) (*agentResult, error) {
	t.Helper()
	r := &Runner{place: does{work: work}, atWork: atwork.New(), silence: silence, worktreesDir: t.TempDir()}
	res, err := r.runOn(t.Context(), harness.Pick{Harness: harness.Claude}, run)
	if left := r.atWork.In(""); len(left) > 0 {
		t.Errorf("%+v is still at work", left)
	}
	return res, err
}

// An agent that is asked to end has a moment to put its things away. What it says then counts.
func TestAnAgentThatIsStoppedCanFinish(t *testing.T) {
	t.Parallel()
	asked := false
	run := agentRun{role: "impl", launched: func(stop func()) { stop() }}
	res, err := askOn(t, 0, run, func(ctx context.Context, told place.Told) (int, error) {
		told.Began(func() { asked = true })
		if ctx.Err() != nil {
			t.Errorf("the agent is ended at once: %v", context.Cause(ctx))
		}
		answers(t, told)
		return 0, nil
	})
	if err != nil || !asked || res.Output.Answer != "done" {
		t.Errorf("asked to end: %t, and the answer is %+v (%v)", asked, res, err)
	}
}

// What an agent prints shows that it works, wherever it prints it, and nothing else does.
func TestAnAgentThatOnlyWarnsIsNotSilent(t *testing.T) {
	t.Parallel()
	const limit = time.Minute
	for name, c := range map[string]struct {
		to  func(told place.Told) io.Writer
		cut bool
	}{
		"warnings": {to: func(told place.Told) io.Writer { return told.Stderr }},
		"output":   {to: func(told place.Told) io.Writer { return told.Stdout }},
		"nothing":  {to: func(place.Told) io.Writer { return io.Discard }, cut: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				_, err := askOn(t, limit, agentRun{role: "impl"}, func(ctx context.Context, told place.Told) (int, error) {
					time.Sleep(2 * limit) // it waits for others to end
					if ctx.Err() != nil {
						t.Error("an agent that has not begun is silent")
					}
					told.Began(func() {})
					for range 4 {
						time.Sleep(limit - time.Second)
						_, _ = io.WriteString(c.to(told), "no event\n")
					}
					if (ctx.Err() != nil) != c.cut {
						t.Errorf("ended: %v, want %t", context.Cause(ctx), c.cut)
					}
					answers(t, told)
					return 0, nil
				})
				if (err != nil) != c.cut {
					t.Errorf("the run ends with %v", err)
				}
			})
		})
	}
}

// The live log of a task has all that its agents print, in whole lines.
func TestTheLiveLogHasAllThatIsPrinted(t *testing.T) {
	t.Parallel()
	var live bytes.Buffer
	_, err := askOn(t, 0, agentRun{role: "impl", live: &live}, func(_ context.Context, told place.Told) (int, error) {
		told.Began(func() {})
		answers(t, told)
		for to, text := range map[io.Writer]string{told.Stdout: "the la", told.Stderr: "a warn"} {
			_, _ = io.WriteString(to, text)
		}
		if strings.Contains(live.String(), "la") {
			t.Errorf("half a line is shown: %q", live.String())
		}
		_, _ = io.WriteString(told.Stdout, "st line")
		_, _ = io.WriteString(told.Stderr, "ing\nand another")
		return 0, nil
	})
	got := strings.Split(strings.TrimSuffix(live.String(), "\n"), "\n")
	slices.Sort(got[1:])
	if want := []string{"a warning", "and another", "the last line"}; err != nil || !slices.Equal(got[1:], want) {
		t.Errorf("the log has %q (%v), want the answer and %q", got, err, want)
	}
}
