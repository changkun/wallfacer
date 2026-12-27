// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A Line is something that somebody said.
type Line struct {
	// At is when it began, counted from the beginning, or Untimed.
	At      time.Duration
	Speaker string // empty when it is not known
	Text    string
}

// Untimed is the time of a line that has none.
const Untimed time.Duration = -1

// AddTranscript puts the lines behind those that the note has. Who speaks is one of its
// people from then on. A note that was written up can be written up once more, because
// the agent did not know them.
func (f Folder) AddTranscript(id string, lines []Line) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return Note{}, err
	}
	if n.IsCopy() {
		return Note{}, ErrNotYours
	}
	if err := f.addLines(id, &n.Record, lines); err != nil {
		return Note{}, err
	}
	n.WriteUp.wantsMore()
	if err := f.writeRecord(id, n.Record); err != nil {
		return Note{}, err
	}
	f.renewIndex()
	return f.read(id)
}

func (f Folder) addLines(id string, r *Record, lines []Line) error {
	if len(lines) == 0 {
		return nil
	}
	before, err := f.load(id, transcriptFile)
	if err != nil {
		return err
	}
	if err := f.write(id, transcriptFile, strings.TrimLeft(strings.TrimSpace(before)+"\n\n"+written(lines), "\n")); err != nil {
		return err
	}
	for _, l := range lines {
		r.People = withPeople(r.People, l.Speaker)
	}
	return nil
}

// Lines returns the transcript of a note. There are none when it has no transcript.
func (f Folder) Lines(id string) ([]Line, error) {
	changing.Lock()
	defer changing.Unlock()
	if !f.has(id) {
		return nil, ErrNotFound
	}
	content, err := f.load(id, transcriptFile)
	return readLines(content), err
}

// written is the content of transcript.md: a paragraph for each line, as in
//
//	[0:12:05] **Anna:** We ship on Friday.
func written(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		if l.At >= 0 {
			fmt.Fprintf(&b, "[%s] ", clock(l.At))
		}
		if name := oneLine(strings.ReplaceAll(l.Speaker, "*", "")); name != "" {
			fmt.Fprintf(&b, "**%s:** ", name)
		}
		b.WriteString(oneLine(l.Text) + "\n\n")
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// writtenLine is a paragraph of transcript.md.
var writtenLine = regexp.MustCompile(`^(?:\[(\d+:\d\d:\d\d)\]\s*)?(?:\*\*(.+?):\*\*\s*)?(.*)$`)

// readLines reads what written wrote, also after somebody has edited it.
func readLines(content string) []Line {
	lines := []Line{}
	for paragraph := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n\n") {
		paragraph = oneLine(paragraph)
		if paragraph == "" || strings.HasPrefix(paragraph, "# ") {
			continue
		}
		m := writtenLine.FindStringSubmatch(paragraph)
		at := Untimed
		if m[1] != "" {
			at = timeOf(m[1])
		}
		lines = append(lines, Line{At: at, Speaker: m[2], Text: m[3]})
	}
	return lines
}

// clock writes a time as hours, minutes and seconds.
func clock(at time.Duration) string {
	s := int(at.Seconds())
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

// timeOf reads hours, minutes and seconds, of which the hours can be missing. What is
// behind a point or a comma is part of a second.
func timeOf(s string) time.Duration {
	s, _, _ = strings.Cut(strings.ReplaceAll(s, ",", "."), ".")
	seconds := 0
	for part := range strings.SplitSeq(s, ":") {
		n, _ := strconv.Atoi(part) // the patterns let only digits through
		seconds = seconds*60 + n
	}
	return time.Duration(seconds) * time.Second
}
