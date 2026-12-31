// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package prompts

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"text/template"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

//go:embed *.tmpl
var fs embed.FS // embedded template filesystem, compiled into the binary

// embeddedTmpl holds the parsed set of all *.tmpl files embedded in the binary.
// It is populated once during init and shared (read-only) by all Manager instances.
var embeddedTmpl *template.Template

// Default renders the built-in templates alone. Whatever a person can replace is
// rendered by the Manager of the runner.
var Default *Manager

func init() {
	var err error
	embeddedTmpl, err = template.New("").
		Funcs(templateFuncMap()).
		ParseFS(fs, "*.tmpl")
	if err != nil {
		panic(fmt.Sprintf("prompts: parse templates: %v", err))
	}
	Default = &Manager{embedded: embeddedTmpl}
}

// templateFuncMap returns the shared FuncMap used by all prompt templates.
func templateFuncMap() template.FuncMap {
	return template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"mul": func(a, b float64) float64 { return a * b },
		"sub": func(a, b float64) float64 { return a - b },
	}
}

// embeddedToAPI maps embedded template file names to user-facing API names.
var embeddedToAPI = map[string]string{
	"oversight.tmpl":            "oversight",
	"title.tmpl":                "title",
	"commit.tmpl":               "commit_message",
	"conflict.tmpl":             "conflict_resolution",
	"review.tmpl":               "review",
	"spec_system_empty.tmpl":    "spec_system_empty",
	"spec_system_nonempty.tmpl": "spec_system_nonempty",
	"task_prompt_refine.tmpl":   "task_prompt_refine",
}

// apiToEmbedded maps user-facing API names to embedded template file names.
var apiToEmbedded = map[string]string{
	"oversight":            "oversight.tmpl",
	"title":                "title.tmpl",
	"commit_message":       "commit.tmpl",
	"conflict_resolution":  "conflict.tmpl",
	"review":               "review.tmpl",
	"spec_system_empty":    "spec_system_empty.tmpl",
	"spec_system_nonempty": "spec_system_nonempty.tmpl",
	"task_prompt_refine":   "task_prompt_refine.tmpl",
}

// knownNames is the ordered list of all user-facing template API names.
var knownNames = []string{
	"task_prompt_refine",
	"oversight",
	"title",
	"commit_message",
	"conflict_resolution",
	"review",
	"spec_system_empty",
	"spec_system_nonempty",
}

// Manager manages the built-in prompt templates (see knownNames for the
// authoritative list) with optional per-user overrides stored in userDir.
//
// On each render call the Manager checks userDir/<apiName>.tmpl; if the file
// is readable and parses without error it is used in place of the embedded
// default. Errors (missing file, parse failure, execute failure) silently fall
// back to the embedded template so that a bad override never breaks production.
type Manager struct {
	embedded *template.Template
	userDir  string // ~/.latere/prompts; empty = no overrides
}

// NewManager creates a Manager with the given user override directory.
// If userDir is empty, overrides are disabled and embedded templates are
// always used. The directory need not exist at construction time.
func NewManager(userDir string) *Manager {
	return &Manager{
		embedded: embeddedTmpl,
		userDir:  userDir,
	}
}

// KnownNames returns all known template API names in a fixed order.
func (m *Manager) KnownNames() []string {
	return slices.Clone(knownNames)
}

// PromptsDir returns the user override directory for this Manager, or an
// empty string if no directory was configured.
func (m *Manager) PromptsDir() string {
	return m.userDir
}

// render executes the named embedded template (e.g. "commit.tmpl"),
// checking the user override directory first.
func (m *Manager) render(embeddedName string, data any) string {
	if m.userDir != "" {
		if apiName, ok := embeddedToAPI[embeddedName]; ok {
			overridePath := filepath.Join(m.userDir, apiName+".tmpl")
			if content, err := wholefile.Read(overridePath); err == nil {
				out, execErr := executeOverride(embeddedName, content, data)
				if execErr != nil {
					logger.Prompts.Warn("prompt override execution failed, using default",
						"name", apiName,
						"error", execErr,
					)
				} else {
					return out
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := m.embedded.ExecuteTemplate(&buf, embeddedName, data); err != nil {
		panic(fmt.Sprintf("prompts: render %s: %v", embeddedName, err))
	}
	return buf.String()
}

// executeOverride parses and executes override content, returning the result
// or an error if parsing or execution fails.
func executeOverride(name string, content []byte, data any) (string, error) {
	t, err := template.New(name).Funcs(templateFuncMap()).Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("parse override %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute override %s: %w", name, err)
	}
	return buf.String(), nil
}

// ErrUnknownTemplate is returned for a name that no built-in template has.
var ErrUnknownTemplate = errors.New("unknown template name")

// Content returns the effective template content for the given API name:
// the user override file content if it exists and is readable, otherwise the
// embedded default. hasOverride is true when a user override file was found
// (regardless of whether it could be read).
func (m *Manager) Content(apiName string) (content string, hasOverride bool, err error) {
	embeddedName, ok := apiToEmbedded[apiName]
	if !ok {
		return "", false, fmt.Errorf("%w %q", ErrUnknownTemplate, apiName)
	}
	if m.userDir != "" {
		overridePath := filepath.Join(m.userDir, apiName+".tmpl")
		raw, readErr := wholefile.Read(overridePath)
		if readErr == nil {
			return string(raw), true, nil
		}
		if !os.IsNotExist(readErr) {
			return "", true, readErr // exists but unreadable
		}
	}
	// Fall back to embedded.
	raw, err := fs.ReadFile(embeddedName)
	if err != nil {
		return "", false, fmt.Errorf("read embedded template %q: %w", embeddedName, err)
	}
	return string(raw), false, nil
}

// WriteOverride validates and writes a user override template for the given
// API name. Returns an error if the template does not parse correctly.
func (m *Manager) WriteOverride(apiName, content string) error {
	if _, ok := apiToEmbedded[apiName]; !ok {
		return fmt.Errorf("%w %q", ErrUnknownTemplate, apiName)
	}
	if err := ValidateTemplate(content); err != nil {
		return err
	}
	if m.userDir == "" {
		return fmt.Errorf("no user prompts directory configured")
	}
	if err := os.MkdirAll(m.userDir, 0755); err != nil {
		return fmt.Errorf("create prompts dir: %w", err)
	}
	return wholefile.Write(filepath.Join(m.userDir, apiName+".tmpl"), []byte(content), 0644)
}

// DeleteOverride removes the user override for the given API name.
// Returns an os.ErrNotExist-wrapped error if no override file was present.
func (m *Manager) DeleteOverride(apiName string) error {
	if _, ok := apiToEmbedded[apiName]; !ok {
		return fmt.Errorf("%w %q", ErrUnknownTemplate, apiName)
	}
	if m.userDir == "" {
		return fmt.Errorf("no user prompts directory configured")
	}
	return os.Remove(filepath.Join(m.userDir, apiName+".tmpl"))
}

// ValidateTemplate parses content as a Go template (with the shared FuncMap)
// and returns an error if it is syntactically invalid.
func ValidateTemplate(content string) error {
	_, err := template.New("validate").Funcs(templateFuncMap()).Parse(content)
	return err
}

// mockContextFor returns a fully initialized zero-valued context struct for
// the given template API name. It is used by Validate to perform a dry-run
// execution and catch field-access errors at write time.
func mockContextFor(apiName string) (any, bool) {
	switch apiName {
	case "task_prompt_refine":
		return RefinementData{
			CreatedAt: "2024-01-01 00:00:00",
			Today:     "2024-01-01",
			Status:    "backlog",
			Prompt:    "example prompt",
		}, true
	case "commit_message":
		return CommitData{
			Prompt:   "example prompt",
			DiffStat: "1 file changed",
		}, true
	case "conflict_resolution":
		return ConflictData{
			ContainerPath: "/workspace/example",
			DefaultBranch: "main",
			Commit:        "3f2a1bc",
			Files:         []string{"hello.go"},
			CameIn:        []string{"3f2a1bc Say hello"},
		}, true
	case "review":
		return ReviewData{Task: "example prompt", Requirements: []string{"example requirement"}}, true
	case "oversight":
		return newOversightData("example record"), true
	case "title":
		return struct{ Prompt string }{Prompt: "example task"}, true
	case "spec_system_empty", "spec_system_nonempty":
		return nil, true
	default:
		return nil, false
	}
}

// Validate parses content as a Go template and performs a dry-run execution
// against a representative mock context for the given API name. This catches
// both syntax errors and field-access errors (e.g. referencing a field that
// does not exist on the context struct) at write time.
func (m *Manager) Validate(apiName, content string) error {
	if _, ok := apiToEmbedded[apiName]; !ok {
		return fmt.Errorf("%w %q", ErrUnknownTemplate, apiName)
	}
	tmpl, err := template.New(apiName).Funcs(templateFuncMap()).Parse(content)
	if err != nil {
		return fmt.Errorf("template parse error: %w", err)
	}
	ctx, ok := mockContextFor(apiName)
	if !ok {
		return fmt.Errorf("%w %q", ErrUnknownTemplate, apiName)
	}
	if err := tmpl.Execute(io.Discard, ctx); err != nil {
		return fmt.Errorf("template execution error: %w", err)
	}
	return nil
}

// --- Data structs ---
// These types define the template context for each prompt. Field names must
// match the {{.FieldName}} references in the corresponding *.tmpl files.

// RefinementData holds template variables for the refinement prompt. The one of this program uses
// none, because the agent is told of the task beside it: what changes from message to message
// would have the whole prompt told again. Templates that people have written use them.
type RefinementData struct {
	CreatedAt        string
	Today            string
	AgeDays          int
	Status           string
	Prompt           string
	UserInstructions string // always empty; what the person wants is the message
}

// OversightData holds template variables for the prompt of a summary.
type OversightData struct {
	Record string // of the turns, or where the files with it are
	// ActivityLog is Record by the name that it had before. Templates that people have written
	// use it.
	ActivityLog string
}

func newOversightData(record string) OversightData {
	return OversightData{Record: record, ActivityLog: record}
}

// CommitData holds template variables for the commit message prompt.
type CommitData struct {
	Prompt    string
	Report    string // of the agent that did the work, optional
	DiffStat  string
	RecentLog string // optional; rendered only when non-empty
}

// ConflictData holds template variables for the conflict resolution prompt.
type ConflictData struct {
	ContainerPath string // the worktree
	DefaultBranch string // the branch that the work goes back onto
	Commit        string // what to rebase onto, which can be ahead of the branch here
	From          string // where the work begins, when the branch does not have that commit any more
	Merge         bool   // it is to be merged instead, because others have the branch of the task
	Files         []string
	CameIn        []string // the commits that are new on the branch, "3f2a1bc Say hello"
}

// DriftData holds template variables for the drift-assessment prompt: the
// spec body and the task's actual changes. Affects and ChangedFiles are
// newline-joined for rendering.
type DriftData struct {
	SpecBody     string
	Affects      string
	ChangedFiles string
	Diff         string
}

// NoteData holds template variables for the write-up of a note.
type NoteData struct {
	// Mark is on the lines around the text of others. Nobody can know it before, so
	// that no text can end the data.
	Mark        string
	Part, Parts int
	Together    bool     // Said is the answers for the parts
	Event       string   // optional
	Known       []string // the tasks and specs that there are, each with a label
	Said        string
	Most        int    // how many entries fit into a list
	Wrong       string // optional; what was wrong with the last answer
}

// PullData holds template variables for the review of a pull request.
type PullData struct {
	Mark                string // as in NoteData
	Title, Author, Text string
	Rules               string     // optional; those of the repository for changes
	Files               []PullPart // the change to each file
	Left                []string   // the files whose change is only named
	Parts               []PullPart // what the agent has asked for
	Findings            []PullPart // for the check; the name is the place and the title
	More                int        // how often it can still ask for something
	Wrong               string     // as in NoteData

	MostWishes, MostLines, MostFindings int
}

// PullPart is a text of the repository with what it is.
type PullPart struct {
	Name, Text string
	New        bool // the agent has just asked for it
}

// TriageData holds template variables for the task that an agent writes for an issue or an error.
type TriageData struct {
	Mark     string   // as in NoteData
	Kind     string   // "issue" or "error in production"
	Event    string   // all that is known of it
	Projects []string // "Reports: the hours of a week by project"
	Tasks    []string // those that are open or were done lately; the agent names one by its number
	// Folders are the names of the repositories, if there are several.
	Folders []string
	Rules   string     // optional; those of the repositories for changes
	Parts   []PullPart // what is there from the start, and what the agent has asked for
	More    int        // how often it can still ask for something
	Wrong   string     // as in NoteData

	MostWishes, MostLines, MostDone int
}

// BriefData holds template variables for the brief about an event.
type BriefData struct {
	Mark   string // as in NoteData
	Event  string
	Typed  string   // optional; what the person has typed into the note of the event
	Notes  []string // the earlier ones that can matter, the latest of the series first
	Landed []string // since the first of them
	Open   []string // the tasks at work, and those that wait for the person
}

// AgentData holds template variables for the draft of an agent.
type AgentData struct {
	Purpose string
	Taken   []string // the names of the agents that there are
	Wrong   string   // as in NoteData
}

// EvidenceData holds template variables for what an agent that changes files is told about the
// evidence that it hands in.
type EvidenceData struct {
	File        string // that it writes, as a whole path
	Mark        string // the line before the evidence at the end of an answer
	InCopy      string // the folder for pictures of an agent that writes only where it works
	Most        int    // how many requirements it lists
	MostPicture int    // in MB
	Programs    []string
	Given       string // the requirements that it gets, or where they are; optional
}

// PartsData holds template variables for what the agent of a task is told that can split its work.
type PartsData struct {
	File    string // that it writes, as a whole path
	Mark    string // the line before the plan at the end of an answer
	Folder  string // of the parts
	State   string // the file with how far the parts are
	Places  int    // how many agents work at the same time in the workspace, or 0 for no limit
	Most    int    // parts in one file
	Reviews string // how the changes of a part can be reviewed
	Agents  []string
}

// PartData holds template variables for what the agent of a part is told.
type PartData struct {
	Name   string
	Do     string
	Task   string // the file with the task that the part is of
	State  string // as in PartsData
	Outbox string // the folder for its messages
	Lead   string // to whom they go
	Mark   string // the line before a message at the end of an answer
	Reads  bool   // it changes no files
}

// HookData holds template variables for the prompt that has an agent follow the instruction of a
// hook.
type HookData struct {
	Ask      string
	Changes  bool   // the agent may change files
	Judge    string // how it says what it has come to
	Task     string
	Criteria string // optional
	Report   string // of the agent that did the work, optional
	Evidence string // the file with what this agent shows, optional
	Diff     string // how the agent sees the changes
}

// ReviewData holds the template variables for an agent that reviews the work on a task.
type ReviewData struct {
	Task         string
	Criteria     string   // optional
	Requirements []string // each thing that has to be true, optional
	Report       string   // of the agent that did the work, optional
	Evidence     string   // the file with what this agent shows, optional
	Diff         string   // how the reviewer sees the changes
	Most         int      // faults
}

// --- Manager methods ---

// TaskPromptRefine renders the task-mode spec-mode agent system prompt.
// Uses the same RefinementData fields as the task's pinned metadata.
func (m *Manager) TaskPromptRefine(d RefinementData) string {
	return m.render("task_prompt_refine.tmpl", d)
}

// Oversight renders the prompt of a summary for the record of the turns, or for what says
// where that is.
func (m *Manager) Oversight(record string) string {
	return m.render("oversight.tmpl", newOversightData(record))
}

// Title renders the title-generation prompt for the given task prompt.
func (m *Manager) Title(taskPrompt string) string {
	return m.render("title.tmpl", struct{ Prompt string }{taskPrompt})
}

// CommitMessage renders the commit message generation prompt.
func (m *Manager) CommitMessage(d CommitData) string { return m.render("commit.tmpl", d) }

// DriftAssessment renders the task-done drift-assessment prompt.
func (m *Manager) DriftAssessment(d DriftData) string { return m.render("drift.tmpl", d) }

// Note renders the prompt that has a note written up.
func (m *Manager) Note(d NoteData) string { return m.render("note.tmpl", d) }

// PullReview renders the prompt that has a pull request reviewed.
func (m *Manager) PullReview(d PullData) string { return m.render("pull_review.tmpl", d) }

// PullCheck renders the prompt that has the findings of a review checked.
func (m *Manager) PullCheck(d PullData) string { return m.render("pull_check.tmpl", d) }

// Triage renders the prompt that has a task written for an issue or an error.
func (m *Manager) Triage(d TriageData) string { return m.render("triage.tmpl", d) }

// Brief renders the prompt that has a brief about an event written.
func (m *Manager) Brief(d BriefData) string { return m.render("brief.tmpl", d) }

// Evidence renders what an agent that changes files is told about the evidence that it hands in.
// What differs from task to task stands at its end.
func (m *Manager) Evidence(d EvidenceData) string { return m.render("evidence.tmpl", d) }

// Parts renders what the agent of a task is told that can split its work.
func (m *Manager) Parts(d PartsData) string { return m.render("parts.tmpl", d) }

// Part renders what the agent of a part is told. What differs from part to part stands at its end.
func (m *Manager) Part(d PartData) string { return m.render("part.tmpl", d) }

// Hook renders the prompt that has an agent follow the instruction of a hook.
func (m *Manager) Hook(d HookData) string { return m.render("hook.tmpl", d) }

// Review renders the prompt of an agent that reviews the work on a task.
func (m *Manager) Review(d ReviewData) string { return m.render("review.tmpl", d) }

// Agent renders the prompt that has a new agent described.
func (m *Manager) Agent(d AgentData) string { return m.render("agent.tmpl", d) }

// ConflictResolution renders the rebase conflict resolution prompt.
func (m *Manager) ConflictResolution(d ConflictData) string { return m.render("conflict.tmpl", d) }

// SpecSystemEmpty renders the spec-mode prompt prefix used
// when the workspace spec tree is empty (no non-archived parseable
// specs). Encourages the agent to emit a `/spec-new` directive for
// substantive spec work.
func (m *Manager) SpecSystemEmpty() string {
	return m.render("spec_system_empty.tmpl", nil)
}

// SpecSystemNonempty renders the spec-mode prompt prefix used
// when at least one non-archived spec exists. Steers the agent toward
// editing existing specs rather than creating new ones.
func (m *Manager) SpecSystemNonempty() string {
	return m.render("spec_system_nonempty.tmpl", nil)
}
