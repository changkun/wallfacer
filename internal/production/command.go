// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package production

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"os/exec"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

const (
	// endsIn is how long a command may take.
	endsIn = 30 * time.Second
	// atMost is how many faults one source has. More than a person reads is not read.
	atMost = 100
	// titleLength is how much of a title is kept, in characters.
	titleLength = 300
	// placesKept is how many places of one fault are kept.
	placesKept = 30
)

// command prints what is wrong, one JSON object in a line. Its other output is what it
// has to say when it fails.
type command struct{ Source }

func (c command) read(ctx context.Context) ([]Fault, error) {
	ctx, stop := context.WithTimeoutCause(ctx, endsIn, errSlow)
	defer stop()
	out, said := &capped{limit: 1 << 20}, &capped{limit: 4 << 10}
	err := shell.Print(ctx, c.Folder, c.Command, out, said)
	if err != nil {
		// Some programs say what failed where their result should be.
		return nil, c.failed(err, cmp.Or(strings.TrimSpace(said.String()), sanitize.Truncate(strings.TrimSpace(out.String()), said.limit)))
	}
	if out.over {
		return nil, problem(NotRead, "it printed more than %d bytes", out.limit)
	}
	return faultsIn(out.Bytes(), time.Now())
}

func (c command) try(ctx context.Context) error {
	_, err := c.read(ctx)
	return err
}

var errSlow = errors.New("the command did not end in time")

func (c command) failed(err error, said string) error {
	of := problem(NoCommand, "%w", err)
	if _, ended := errors.AsType[*exec.ExitError](err); ended {
		of.Problem = Failed
	}
	if errors.Is(err, errSlow) {
		of.Problem = TooSlow
	}
	of.Said = said
	return of
}

func (c command) more(_ context.Context, f Fault) (Fault, error) { return f, nil }

// faultsIn reads what a command printed. A line that is no object is refused as a whole:
// half of an answer would make the other half look repaired.
func faultsIn(out []byte, now time.Time) ([]Fault, error) {
	var all []Fault
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, len(out)+1)
	for n := 1; lines.Scan(); n++ {
		line := bytes.TrimSpace(lines.Bytes())
		if len(line) == 0 {
			continue
		}
		var f Fault
		if err := json.Unmarshal(line, &f, jsonopt.Read); err != nil {
			return nil, problem(NotRead, "line %d: %w", n, err)
		}
		if f.ID == "" || f.Title == "" {
			return nil, problem(NotRead, "line %d has no id or no title", n)
		}
		all = append(all, f)
	}
	if err := lines.Err(); err != nil {
		return nil, problem(NotRead, "%w", err)
	}
	return shortened(all, now), nil
}

// shortened keeps the last atMost faults, with texts that a page can show. A time that the
// source did not say is now: it is wrong now.
func shortened(all []Fault, now time.Time) []Fault {
	for i := range all {
		f := &all[i]
		f.Title = sanitize.Truncate(oneLine(f.Title), titleLength)
		f.At = f.At[:min(len(f.At), placesKept)]
		if f.Last.IsZero() {
			f.Last = now
		}
		if f.First.IsZero() || f.First.After(f.Last) {
			f.First = f.Last
		}
		if !IsWebPage(f.URL) {
			f.URL = ""
		}
	}
	return newestFirst(all)[:min(len(all), atMost)]
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// capped keeps the beginning of what is written to it.
type capped struct {
	bytes.Buffer
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := c.limit - c.Len()
	if len(p) > room {
		c.over = true
		c.Buffer.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.Buffer.Write(p)
}
