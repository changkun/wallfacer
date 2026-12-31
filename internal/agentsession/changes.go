// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"latere.ai/x/pkg/sanitize"
)

// A Change is one thing that the agent of a chat wants done on the board. It writes each into
// its answer, see chat.md: a new task as a block `task`, all else as a line of a block `board`.
//
//ts:export ChatChange
type Change struct {
	// ID is the same whenever the same answer is read. That of a new task stands for its title
	// and its text alone, so what is proposed twice in a chat is one task.
	ID   string     `json:"id"`
	Kind ChangeKind `json:"kind"`
	// Line is the line of the message at which the block of the change begins, counted from 0,
	// and Lines is how many it has with both of its fences. All that stands in one block has the
	// same ones.
	Line  int `json:"line"`
	Lines int `json:"lines"`
	// Title is that of the new task, or of the one that is changed.
	Title string `json:"title,omitempty"`
	// Text is what the agent of a new task is told, a message, or a line that is no change.
	Text string `json:"text,omitempty"`
	// Task is the task that is changed or, once it is there, the one that was made. An agent may
	// write the first characters of its ID.
	Task string `json:"task,omitempty"`
	// After are the tasks that have to land first.
	After []Awaited `json:"after,omitempty"`

	State ChangeState `json:"state,omitempty"`
	// Why is one sentence that says why it was refused.
	Why string `json:"why,omitempty"`
}

// An Awaited is a task that another one waits for: one of the board or, with the ID of its
// change, one that the same answer proposes.
//
//ts:export ChatAwaited
type Awaited struct {
	Task   string `json:"task,omitempty"`
	Change string `json:"change,omitempty"`
	Title  string `json:"title,omitempty"`
}

// ChangeState says how far a change is.
//
//ts:export ChatChangeState
type ChangeState string

// The states of a change. Nothing has become of a new one.
const (
	ChangeOpen    ChangeState = ""
	ChangeDone    ChangeState = "done"
	ChangeRefused ChangeState = "refused"
)

// ChangeKind is what a change does.
//
//ts:export ChatChangeKind
type ChangeKind string

// The kinds of changes. Whatever else an agent writes is ChangeUnread and is never done:
// nothing merges, releases or deletes, and nothing changes a setting.
const (
	ChangeTask    ChangeKind = "task"    // makes a task
	ChangeStart   ChangeKind = "start"   // starts one of the backlog
	ChangeMessage ChangeKind = "message" // writes to the agent of one
	ChangeAfter   ChangeKind = "after"   // has one wait for others
	ChangeFirst   ChangeKind = "first"   // puts one at the top of the backlog
	ChangeStop    ChangeKind = "stop"    // stops the agent of one, and keeps its work
	ChangeCancel  ChangeKind = "cancel"  // gives one up with its work
	ChangeUnread  ChangeKind = "unread"  // is a line that says none of these
)

// longestQuotedLine is how much of what an agent has written stands in a sentence.
const longestQuotedLine = 80

var (
	fenceLine = regexp.MustCompile("^([ \t]*)(`{3,}|~{3,})[ \t]*(.*)$")
	blockName = regexp.MustCompile(`^(task|board)\b[ \t]*`)
	afterLine = regexp.MustCompile(`(?i)^after:(.*)`)
	taskID    = regexp.MustCompile(`^[0-9a-f]{8}[0-9a-f-]{0,28}$`)
)

// ReadChanges returns the changes that an answer asks for, in their order. One that nobody can
// carry out is refused already. at is the time of the message, which tells the same line in two
// answers apart.
func ReadChanges(answer string, at time.Time) []Change {
	var all []Change
	for _, b := range changeBlocks(answer) {
		if b.isTask {
			all = append(all, b.task())
		} else {
			all = append(all, b.changes(at)...)
		}
	}
	nameAwaited(all)
	refuseCircles(all)
	return all
}

// A changeBlock is a block of code that asks for changes.
type changeBlock struct {
	isTask      bool
	info        string // what stands behind its name
	indent      string
	line, lines int
	inside      []string
}

// changeBlocks finds the blocks of an answer. One within another block of code only shows how it
// is written. The last one may have no end: agents forget it.
func changeBlocks(answer string) (blocks []changeBlock) {
	var open changeBlock
	var fence string // that ends the open block, or empty between blocks
	reads := false   // the open block asks for changes
	lines := strings.Split(answer, "\n")
	for i, line := range lines {
		var indent, opens, info string
		if m := fenceLine.FindStringSubmatch(line); m != nil {
			indent, opens, info = m[1], m[2], m[3]
		}
		switch ends := fence != "" && strings.HasPrefix(opens, fence) && strings.TrimSpace(info) == ""; {
		case ends && reads:
			open.lines = i + 1 - open.line
			blocks = append(blocks, open)
			fence, reads = "", false
		case ends:
			fence = ""
		case fence != "":
			open.inside = append(open.inside, line)
		case opens != "":
			name := blockName.FindString(info)
			fence, reads = opens, name != ""
			open = changeBlock{isTask: strings.HasPrefix(name, "task"), info: strings.TrimSpace(info[len(name):]), indent: indent, line: i}
		}
	}
	if reads {
		open.lines = len(lines) - open.line
		blocks = append(blocks, open)
	}
	return blocks
}

// task reads a block `task`. The first line of its text can say what it waits for.
func (b changeBlock) task() Change {
	lines := make([]string, len(b.inside))
	for i, line := range b.inside {
		if rest, indented := strings.CutPrefix(line, b.indent); indented {
			lines[i] = rest
		} else {
			lines[i] = strings.TrimLeftFunc(line, unicode.IsSpace)
		}
	}
	written := strings.TrimSpace(strings.Join(lines, "\n"))
	text, after := written, ""
	if m := afterLine.FindStringSubmatch(written); m != nil {
		text, after = strings.TrimSpace(written[len(m[0]):]), m[1]
	}
	title := plainTitle(b.info)
	if title == "" {
		title, _, _ = strings.Cut(text, "\n")
	}
	c := Change{ID: shortName(title + "\n" + written), Kind: ChangeTask, Line: b.line, Lines: b.lines, Title: title, Text: text, After: awaited(after)}
	if c.Text == "" {
		c.Text = title
	}
	if c.Text == "" {
		c.refuse("The task is empty.")
	}
	return c
}

// plainTitle returns a title without the marks that agents put around it.
func plainTitle(title string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimLeft(strings.TrimSpace(title), "\"“*`"), "\"”*`"))
}

// changes reads the lines of a block `board`.
func (b changeBlock) changes(at time.Time) (all []Change) {
	for _, line := range b.inside {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		c := readLine(line)
		c.ID, c.Line, c.Lines = shortName(at.UTC().Format(time.RFC3339Nano)+"\n"+line), b.line, b.lines
		all = append(all, c)
	}
	return all
}

// readLine reads a line such as "message 1a2b3c4d: Leave running entries out."
func readLine(line string) Change {
	word, rest, _ := strings.Cut(line, " ")
	c := Change{Kind: ChangeKind(word)}
	id, more, _ := strings.Cut(rest, ":")
	id, more = strings.ToLower(strings.Trim(id, " \t`\"")), strings.TrimSpace(more)
	switch c.Kind {
	case ChangeMessage:
		c.Text = more
	case ChangeAfter:
		c.After = awaited(more)
	case ChangeStart, ChangeFirst, ChangeStop, ChangeCancel:
	default:
		c = Change{Kind: ChangeUnread, Text: line}
		c.refuse("“%s” is none of start, message, after, first, stop and cancel.", sanitize.Truncate(line, longestQuotedLine))
		return c
	}
	if !taskID.MatchString(id) {
		c.refuse("“%s” does not name a task by its ID.", sanitize.Truncate(line, longestQuotedLine))
		return c
	}
	c.Task = id
	switch {
	case c.Kind == ChangeMessage && more == "":
		c.refuse("The message to %s is empty.", id)
	case c.Kind == ChangeAfter && len(c.After) == 0:
		c.refuse("“%s” does not say which task comes first.", sanitize.Truncate(line, longestQuotedLine))
	}
	return c
}

// awaited returns the tasks that a text names, as they are written there.
func awaited(text string) (all []Awaited) {
	for name := range strings.SplitSeq(text, ",") {
		if name = plainTitle(name); name != "" {
			all = append(all, Awaited{Title: name})
		}
	}
	return all
}

// nameAwaited finds out which tasks are meant by what the changes of an answer wait for: a task
// of the same answer by its title, which can have commas, or one of the board by its ID.
func nameAwaited(all []Change) {
	made := func(title string) *Awaited {
		i := slices.IndexFunc(all, func(c Change) bool { return c.Kind == ChangeTask && strings.EqualFold(c.Title, title) })
		if i < 0 {
			return nil
		}
		return &Awaited{Change: all[i].ID, Title: all[i].Title}
	}
	for i := range all {
		c := &all[i]
		if len(c.After) == 0 {
			continue
		}
		var titles []string
		for _, a := range c.After {
			titles = append(titles, a.Title)
		}
		if one := made(strings.Join(titles, ", ")); one != nil {
			c.After = []Awaited{*one}
			continue
		}
		for j, title := range titles {
			if one := made(title); one != nil {
				c.After[j] = *one
			} else if id := strings.ToLower(title); taskID.MatchString(id) {
				c.After[j] = Awaited{Task: id}
			} else {
				c.refuse("“%s” is neither a task of this answer nor the ID of one.", sanitize.Truncate(title, longestQuotedLine))
			}
		}
	}
}

// refuseCircles refuses the new tasks of which none can come first.
func refuseCircles(all []Change) {
	free := map[string]bool{}
	for range all {
		for _, c := range all {
			if !slices.ContainsFunc(c.After, func(a Awaited) bool { return a.Change != "" && !free[a.Change] }) {
				free[c.ID] = true
			}
		}
	}
	for i := range all {
		if !free[all[i].ID] {
			all[i].refuse("The tasks would wait for each other.")
		}
	}
}

func (c *Change) refuse(format string, about ...any) {
	if c.State == ChangeOpen {
		c.Refuse(fmt.Sprintf(format, about...))
	}
}

// Refuse has the change never be done, for a reason of one sentence.
func (c *Change) Refuse(why string) { c.State, c.Why = ChangeRefused, why }

// Said names the change in a few words, as the agent has written them.
func (c Change) Said() string {
	switch c.Kind {
	case ChangeTask:
		return "task “" + c.Title + "”"
	case ChangeUnread:
		return c.Text
	}
	return strings.TrimSpace(string(c.Kind) + " " + c.Task[:min(8, len(c.Task))]) // utf8-safe: an ID
}

// shortName stands for a text. Two texts have the same one only by a very rare accident. The
// tasks that were made in a chat keep it, so it stays as it is.
func shortName(text string) string {
	a, b := uint32(0xdeadbeef), uint32(0x41c6ce57)
	for _, c := range utf16.Encode([]rune(text)) {
		a = (a ^ uint32(c)) * 2654435761
		b = (b ^ uint32(c)) * 1597334677
	}
	return fmt.Sprintf("%08x%08x", a, b)
}
