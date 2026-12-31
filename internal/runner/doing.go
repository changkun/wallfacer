// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/audit"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
)

// doing follows the events of an agent that works on a task, and has the list of those at work say
// what it does at this moment. It hears one event at a time.
type doing struct {
	at     *atwork.Work
	copies []workingCopy
	open   []openTool // that have begun and not ended, the last one last
}

// openTool is a tool in use.
type openTool struct {
	id     string
	action atwork.Action
}

// follow returns a doing for an agent that works in these copies of the folders of its task.
func follow(at *atwork.Work, copies []string) *doing {
	return &doing{at: at, copies: copiesIn(copies)}
}

// hear takes the next event. A helper works for the same task, so what it does counts like what the
// agent does itself, and the tool that has started it says nothing beside that.
func (d *doing) hear(e harness.Event) {
	since := time.UnixMilli(e.At).UTC()
	switch e.Kind {
	case harness.KindToolCallStart:
		if e.Tool == nil || e.Tool.StartsAgent() {
			break
		}
		d.open = append(d.open, openTool{e.Tool.ID, actionOf(*e.Tool, d.copies, since)})
	case harness.KindToolCallEnd:
		d.end(e, since)
	case harness.KindResult, harness.KindError:
		if e.Helper == "" {
			d.open = nil
			d.at.Rests()
			return
		}
	case harness.KindUsed, harness.KindTurn, harness.KindUnknown:
		return
	case harness.KindSystemInit, harness.KindAssistantText, harness.KindThinking:
	}
	if len(d.open) > 0 {
		d.at.Does(d.open[len(d.open)-1].action)
		return
	}
	d.at.Does(atwork.Action{Since: since})
}

// end takes the end of a tool. Some programs tell of nothing else.
func (d *doing) end(e harness.Event, since time.Time) {
	if e.Tool == nil {
		return
	}
	for i, tool := range slices.Backward(d.open) {
		if tool.id == e.Tool.ID {
			d.open = slices.Delete(d.open, i, i+1)
			return
		}
	}
	if e.Tool.Name != "" && !e.Tool.StartsAgent() {
		d.at.Does(actionOf(*e.Tool, d.copies, since))
	}
}

// How much of a name and of what a tool is used on an action has, in letters. A card has room for
// far less, and its tooltip for a little more.
const (
	longestTool = 60
	longestOn   = 200
)

// actionOf returns the use of a tool as others may see it. Of what the tool was given it has the one
// thing that it is used on, and nothing that looks like a key.
func actionOf(t harness.ToolCall, copies []workingCopy, since time.Time) atwork.Action {
	kind, on := t.UsedOn()
	switch kind {
	case harness.OnFile:
		on = placeIn(on, copies)
		if letters := []rune(on); len(letters) > longestOn { // its end says which one it is
			on = "…" + string(letters[len(letters)-longestOn:])
		}
	case harness.OnCommand:
		on = commandIn(on, copies)
	case harness.OnAddress:
		on = withoutQuery(on)
	case harness.OnWords:
		on = audit.Redact(on)
	case harness.OnPrompt, harness.OnNothing:
		on = "" // what an agent tells another one is a text of the agent
	}
	return atwork.Action{Tool: sanitize.Truncate(t.Name, longestTool), On: sanitize.Truncate(oneLine(on), longestOn+1), Since: since}
}

// oneLine puts a text on one line.
func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// workingCopy is a folder that an agent works in.
type workingCopy struct {
	path   string
	name   string         // stands before the paths in it when there are several folders, and is empty for one alone
	itself *regexp.Regexp // finds the folder in a command, where it is not the beginning of another name
}

// copiesIn returns the working copies at these paths. A program may name one by the path that a link
// on the way to it leads to, and on Windows with either slash.
func copiesIn(paths []string) []workingCopy {
	var copies []workingCopy
	add := func(path, name string) {
		for _, spelled := range slices.Compact([]string{path, filepath.ToSlash(path)}) {
			copies = append(copies, workingCopy{spelled, name, regexp.MustCompile(regexp.QuoteMeta(spelled) + `([\s"';&|)]|$)`)})
		}
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		name := ""
		if len(paths) > 1 {
			name = filepath.Base(path)
		}
		add(path, name)
		if leads, err := filepath.EvalSymlinks(path); err == nil && leads != path {
			add(leads, name)
		}
	}
	// The longest first, so that one is not taken for the end of another, as in /private/tmp and /tmp.
	slices.SortStableFunc(copies, func(a, b workingCopy) int { return len(b.path) - len(a.path) })
	return copies
}

// placeIn returns a path from the working copy on. Of a file elsewhere it is only the name.
func placeIn(path string, copies []workingCopy) string {
	if filepath.IsLocal(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}
	for _, c := range copies {
		if rel, err := filepath.Rel(c.path, path); err == nil && filepath.IsLocal(rel) {
			if place := filepath.ToSlash(filepath.Join(c.name, rel)); place != "." {
				return place
			}
			return filepath.Base(c.path)
		}
	}
	return filepath.Base(path)
}

// Forms in which a command is given a key and that [audit.Redact] leaves as they are: an option with
// the key after it, the head of a request, and a name with a password.
var (
	keyOption = regexp.MustCompile(`(?i)(\s--?[\w-]*(?:key|secret|token|password|passwd)\s+)("[^"]*"|'[^']*'|[^\s"'-]\S*)`)
	keyHeader = regexp.MustCompile(`(?i)\b([\w-]*(?:key|secret|token|authorization|cookie)\s*:\s*)[^"'\s][^"']*`)
	userParam = regexp.MustCompile(`(\s(?:-u|--user)[\s=]+["']?[^\s:"']+:)[^\s"']+`)
)

// commandIn returns the first line of a command, without the keys in it and with the paths from the
// working copy on. The lines after it are mostly a script or the text of a file.
func commandIn(command string, copies []workingCopy) string {
	for _, c := range copies {
		inside, itself := "", "."
		if c.name != "" {
			inside, itself = c.name+"/", c.name
		}
		for _, slash := range slices.Compact([]string{"/", string(filepath.Separator)}) {
			command = strings.ReplaceAll(command, c.path+slash, inside)
		}
		command = c.itself.ReplaceAllString(command, strings.ReplaceAll(itself, "$", "$$")+"${1}")
	}
	command = keyHeader.ReplaceAllString(command, "${1}***")
	command = keyOption.ReplaceAllString(command, "${1}***")
	command = userParam.ReplaceAllString(command, "${1}***")
	return strings.TrimPrefix(firstCommand(audit.Redact(command)), "cd . && ")
}

// firstCommand returns the first line that is no comment, with those that it goes on in.
func firstCommand(script string) string {
	for line := range strings.Lines(strings.ReplaceAll(script, "\\\n", " ")) {
		if line = oneLine(line); line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

// withoutQuery returns an address without what follows its path, where a key can be.
func withoutQuery(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

// copiesOf returns the folders that an agent works in: the working copies of its task, or the one
// folder that it was given.
func copiesOf(worktrees map[string]string, dir string) []string {
	if len(worktrees) == 0 {
		return []string{dir}
	}
	return slices.Sorted(maps.Values(worktrees))
}
