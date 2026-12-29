// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"bytes"
	"cmp"
	"embed"
	"slices"
	"strings"
	"text/template"
	"unicode"

	"latere.ai/x/wallfacer/internal/spec"
)

// slugMaxLen caps the length of slugs produced by [Slugify] so the
// resulting path stays comfortable on Windows (MAX_PATH) and in small
// file trees. When trimmed, the cut prefers a word boundary (`-`) over
// a hard truncation so the slug still reads cleanly.
const slugMaxLen = 48

// Slugify turns a free-form title into a URL-safe spec filename stem:
// lowercase, runs of non-alphanumerics collapse to a single `-`, and
// the result is trimmed to [slugMaxLen] chars at the nearest trailing
// word boundary. Returns the empty string when the input has no
// alphanumeric characters — callers should treat that as an error.
func Slugify(title string) string {
	var b strings.Builder
	lastWasDash := true // treats leading separators as dashes so we skip them
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastWasDash = false
			continue
		}
		if lastWasDash {
			continue
		}
		b.WriteByte('-')
		lastWasDash = true
	}
	out := strings.TrimRight(b.String(), "-")
	if out == "" {
		return ""
	}
	if len(out) <= slugMaxLen {
		return out
	}
	// Hunt for the last `-` before slugMaxLen so the cut lands at a
	// word boundary; fall back to a hard cut if the first word is
	// longer than the cap.
	cut := strings.LastIndexByte(out[:slugMaxLen], '-')
	if cut <= 0 {
		return out[:slugMaxLen]
	}
	return out[:cut]
}

//go:embed commands_templates/*.tmpl
var commandTemplatesFS embed.FS

// Command describes a slash command available in the agent session.
//
//ts:export ChatCommand
type Command struct {
	Name        string `json:"name"`
	Label       string `json:"label"` // what a button for it says, and a message that is nothing else
	Description string `json:"description"`
	Usage       string `json:"usage"`
	OnSpec      bool   `json:"on_spec"`    // it works on the spec that the chat is about
	NeedsText   bool   `json:"needs_text"` // it asks for nothing without words after it
}

// rulesTemplate says what every answer about a project has to be. Other templates include it
// as "rules".
const rulesTemplate = "rules.tmpl"

// commandDef is the internal definition used to register a command.
type commandDef struct {
	Command
	templateFile string // what the agent is asked, in commands_templates/; none when no agent is
}

// CommandRegistry holds the built-in slash commands and their templates.
type CommandRegistry struct {
	commands map[string]commandDef
}

// NewCommandRegistry creates a registry with all built-in slash commands.
func NewCommandRegistry() *CommandRegistry {
	r := &CommandRegistry{
		commands: make(map[string]commandDef),
	}

	for _, d := range []commandDef{
		{Command{"explain", "Explain this project", "Explain how the project works", "/explain [part]", false, false}, "explain.tmpl"},
		{Command{"find-bug", "Find a bug", "Find a bug and prove that it is one", "/find-bug [part]", false, false}, "find-bug.tmpl"},
		{Command{"next", "What should I do next?", "Find what is worth doing next", "/next [subject]", false, false}, "next.tmpl"},
		{Command{"review", "Review my changes", "Check the changes that are not committed", "/review [what to look for]", false, false}, "review.tmpl"},
		{Command{"begin", "Start a new project", "Start a new project in an empty folder", "/begin [idea]", false, false}, "begin.tmpl"},
		{Command{"condense", "Condense the archived specs", "Keep the ideas of archived specs in one file and delete the rest", "/condense [which specs]", false, false}, "condense.tmpl"},

		{Command{"create", "Draft a spec", "Write a new spec", "/create <title>", false, true}, "create.tmpl"},
		{Command{"summarize", "Summarize it", "Summarize the spec", "/summarize [words]", true, false}, "summarize.tmpl"},
		{Command{"refine", "Bring it in step with the code", "Bring the spec in step with the code", "/refine [feedback]", true, false}, "refine.tmpl"},
		{Command{"validate", "Check its form", "Check the form of the spec", "/validate", true, false}, ""},
		{Command{"impact", "What would it touch?", "Find the code and the specs that a change would touch", "/impact", true, false}, "impact.tmpl"},
		{Command{"status", "Change its status", "Change the status of the spec", "/status <state>", true, true}, ""},
		{Command{"break-down", "Break it down", "Divide the spec into smaller specs or tasks", "/break-down [design|tasks]", true, false}, "breakdown.tmpl"},
		{Command{"review-breakdown", "Check how it was divided", "Check how the spec was divided", "/review-breakdown", true, false}, "review-breakdown.tmpl"},
		{Command{"dispatch", "Make a task of it", "Make a task of the spec and put it on the board", "/dispatch", true, false}, ""},
		{Command{"review-impl", "Check the finished work", "Check the finished work against the criteria of the spec", "/review-impl [commit-range]", true, false}, "review-impl.tmpl"},
		{Command{"diff", "Compare the work with its text", "Compare the finished work with the text of the spec", "/diff [commit-range]", true, false}, "diff.tmpl"},
		{Command{"wrapup", "Finish it", "Finish the spec: write what came of it and set its status", "/wrapup", true, false}, "wrapup.tmpl"},
	} {
		r.commands[d.Name] = d
	}
	return r
}

// In returns the command that a message begins with, and what follows it.
func (r *CommandRegistry) In(message string) (c Command, words string, ok bool) {
	named, isCommand := strings.CutPrefix(strings.TrimSpace(message), "/")
	if !isCommand {
		return Command{}, "", false
	}
	if at := strings.IndexFunc(named, unicode.IsSpace); at >= 0 {
		named, words = named[:at], strings.TrimSpace(named[at:])
	}
	def, ok := r.commands[named]
	return def.Command, words, ok
}

// ByServer reports whether a message is a command that Wallfacer carries out itself, for
// which no agent is asked.
func (r *CommandRegistry) ByServer(message string) bool {
	c, _, ok := r.In(message)
	return ok && r.commands[c.Name].templateFile == ""
}

// Said returns what a message says to a person: a command without any words is its label.
func (r *CommandRegistry) Said(message string) string {
	if c, words, ok := r.In(message); ok && words == "" {
		return c.Label
	}
	return message
}

// Commands returns all registered commands sorted by name.
func (r *CommandRegistry) Commands() []Command {
	cmds := make([]Command, 0, len(r.commands))
	for _, def := range r.commands {
		cmds = append(cmds, def.Command)
	}
	slices.SortFunc(cmds, func(a, b Command) int { return cmp.Compare(a.Name, b.Name) })
	return cmds
}

// expandData holds the template variables for slash command expansion.
type expandData struct {
	FocusedSpec string
	folders     []string
	Args        string
	WordLimit   string
}

// Track is where a new spec of the workspace goes.
func (d expandData) Track() string { return spec.HomeOf(d.folders, "").Track }

// Expand turns a command that an agent answers into what the agent is asked about a spec,
// or about the folders of the workspace. Any other input is returned as it is, with false.
func (r *CommandRegistry) Expand(input, focusedSpec string, folders []string) (string, bool) {
	input = strings.TrimSpace(input)
	command, args, _ := r.In(input)
	name, def := command.Name, r.commands[command.Name]
	if def.templateFile == "" {
		return input, false
	}

	data := expandData{
		FocusedSpec: focusedSpec,
		folders:     folders,
		Args:        args,
		WordLimit:   "200", // default
	}

	// Override defaults from args for specific commands.
	if name == "summarize" && args != "" {
		data.WordLimit = args
	}

	t, err := template.New(def.templateFile).Funcs(template.FuncMap{
		"slugify": Slugify,
	}).ParseFS(commandTemplatesFS, "commands_templates/"+def.templateFile, "commands_templates/"+rulesTemplate)
	if err != nil {
		return input, false
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return input, false
	}

	return buf.String(), true
}
