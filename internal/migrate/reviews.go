// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"cmp"
	_ "embed"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// reviewsForm is the form since which a review is a hook before the merge, and no agent of
// Wallfacer tests the work of another one.
const reviewsForm = 5

// What comes of the agent that tested the work of others, and of the workflow that had it.
const (
	tester       = "test"
	alone        = "agent/" + tester
	usual, twice = "implement", "implement-and-check"
)

// Settings of the only method of review that there was, which was a debate.
const (
	oldCritics = "WALLFACER_REVIEW_FORKS"
	oldRounds  = "WALLFACER_REVIEW_ROUNDS"
	oldTokens  = "WALLFACER_REVIEW_COST_CAP"
)

// convertReviews has the workspaces review work before it is merged that had it tested or
// reviewed when its agent was done.
func (m *migration) convertReviews() error {
	set, err := m.debateSettings()
	if err != nil {
		return err
	}
	tests := false
	err = m.changeWorkspaces(func(w *record, was earlierWorkspace) {
		tests = tests || was.Workflow == alone
		how := ""
		switch {
		case was.Review && adversarial.Supported:
			how = "debate"
		case was.Review || was.Autotest || was.Workflow == twice:
			how = "one"
		}
		if how != "" {
			hookReview(w, was, how, set)
		}
		if was.Workflow == twice {
			w.set("workflow", usual)
		}
		if limit, set := w.fields["max_test_parallel"]; set {
			w.set("max_checks", limit)
		}
		w.drop("autotest", "review", "max_test_parallel")
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	own, _, err := flow.LoadUserFlows(flow.Dir(m.Config)) // one that is broken runs no agent
	if err != nil {
		return err
	}
	for _, f := range own {
		tests = tests || slices.ContainsFunc(f.Steps, func(s flow.Step) bool { return s.AgentSlug == tester })
	}
	if tests {
		return m.keepTester()
	}
	return nil
}

// hookReview puts a review behind what runs before the merge. A folder with a list of its own
// gets it too, because all work was reviewed.
func hookReview(w *record, was earlierWorkspace, how string, set debate) {
	hook := map[string]any{"review": how}
	if how == "debate" {
		set.apply(hook)
	}
	with := func(hooks map[string][]jsontext.Value) map[string]any {
		all := map[string]any{}
		landing := []any{}
		for moment, list := range hooks {
			all[moment] = list
			if moment == "landing" {
				for _, each := range list {
					landing = append(landing, each)
				}
			}
		}
		all["landing"] = append(landing, hook)
		return all
	}
	w.set("hooks", with(was.Hooks))
	of, own := map[string]any{}, false
	for folder, hooks := range was.HooksOf {
		of[folder] = hooks
		if _, has := hooks["landing"]; has {
			of[folder], own = with(hooks), true
		}
	}
	if own {
		w.set("hooks_of", of)
	}
}

// debate has what somebody has set for reviews that is not what is usual.
type debate struct{ critics, rounds, tokens int }

func (m *migration) debateSettings() (debate, error) {
	raw, err := wholefile.Read(m.EnvFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return debate{}, fmt.Errorf("read the settings: %w", err)
	}
	was := dotenv.Parse(raw)
	number := func(name string, usual int) int {
		n, err := strconv.Atoi(strings.TrimSpace(was[name]))
		if err != nil || n <= 0 || n == usual {
			return 0
		}
		return n
	}
	return debate{number(oldCritics, 1), number(oldRounds, 3), number(oldTokens, 50000)}, nil
}

// apply sets what a debate has. What counted as a round was one side, and it is both now.
func (d debate) apply(hook map[string]any) {
	const mostCritics, mostRounds = 7, 20 // of a hook
	if d.critics > 0 {
		hook["reviewers"] = make([]string, min(d.critics, mostCritics))
	}
	if rounds := d.rounds / 2; rounds > 1 {
		hook["rounds"] = min(rounds, mostRounds)
	}
	if d.tokens > 0 {
		hook["tokens"] = d.tokens
	}
}

//go:embed tester.md
var testerText string

// keepTester gives the person the agent that tested work, for the workflows that they have
// made with it. It has the words that they had for it, if they had any.
func (m *migration) keepTester() error {
	dir := agents.Dir(m.Config)
	own, _, err := agents.LoadUserAgents(dir)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(own, func(a agents.Role) bool { return a.Slug == tester }) {
		return nil
	}
	err = agents.WriteUserAgent(dir, agents.Role{
		Slug: tester, Title: "Testing", Description: "Tests the result of a task: passed or failed.", Icon: "test",
		PromptTmpl: strings.TrimSpace(cmp.Or(m.ownTesterText(), testerText)), Capabilities: []string{agents.CapWorkspaceRead, agents.CapBoardContext},
	})
	if errors.Is(err, yamldir.ErrFileTaken) {
		logger.Main.Warn("a workflow has no agent for its step test, because its file is another one", "error", err)
		return nil
	}
	return err
}

// ownTesterText returns what a person had the agent told, and nothing if that was not changed or
// is no template. The agent gets the task by itself now, behind this text.
func (m *migration) ownTesterText() string {
	raw, err := wholefile.Read(filepath.Join(m.Config, "prompts", "test_verification.tmpl"))
	if err != nil {
		return ""
	}
	text, err := template.New("").Option("missingkey=zero").Parse(string(raw))
	if err != nil {
		return ""
	}
	var said strings.Builder
	if text.Execute(&said, map[string]string{
		"OriginalPrompt": "The task is given below.", "Changes": "`git status` and `git log` show them.",
	}) != nil {
		return ""
	}
	return said.String()
}

// testedTask has the fields of a task that are about tests and reviews.
type testedTask struct {
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
	Turns     int       `json:"turns"`
	Flow      string    `json:"flow_id"`
	Spawns    string    `json:"routine_spawn_flow"`

	Testing    bool   `json:"is_test_run"`
	Test       string `json:"last_test_result"`
	Review     string `json:"review_outcome"`
	Why        string `json:"review_reason"`
	Unresolved int    `json:"review_unresolved"`
	Headline   string `json:"review_headline"`

	Programs map[string]string           `json:"sandbox_by_activity"`
	Steps    []map[string]jsontext.Value `json:"steps"`
	Inbox    []map[string]jsontext.Value `json:"inbox"`
	Hooks    []jsontext.Value            `json:"hooks"`
}

// convertReviews makes checks of what the last test and the last review of a task came to.
func (c *conversion) convertReviews(dir string) error {
	file := filepath.Join(dir, taskFile)
	raw, err := wholefile.Read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var was testedTask
	t, err := parse(raw, &was)
	if err == nil {
		if was.Flow == alone || was.Spawns == alone {
			c.tests.Store(true)
		}
		was.dropTests(t)
		if err := was.list(t, dir); err != nil {
			return err
		}
	}
	return c.aside.replaceRecord(file, func([]byte) (*record, error) { return t, err })
}

// dropTests takes from a task what was for its test. One that was being tested waits, as it did
// before: nobody has changed its work.
func (was *testedTask) dropTests(t *record) {
	for name, flow := range map[string]string{"flow_id": was.Flow, "routine_spawn_flow": was.Spawns} {
		if flow == twice {
			t.set(name, usual)
		}
	}
	if _, has := was.Programs["testing"]; has {
		delete(was.Programs, "testing")
		t.set("sandbox_by_activity", was.Programs)
	}
	for _, message := range was.Inbox {
		if string(message["about"]) == `"test"` {
			message["about"] = jsontext.Value(`"check"`)
			t.set("inbox", was.Inbox)
		}
	}
	if was.Testing && was.Status == "in_progress" {
		was.Status, was.Test = "waiting", "unknown"
		t.set("status", was.Status)
		for _, step := range was.Steps {
			if len(step["outcome"]) == 0 {
				step["outcome"] = jsontext.Value(`"stopped"`)
				t.set("steps", was.Steps)
			}
		}
	}
	t.drop("is_test_run", "last_test_result", "test_run_start_turn", "tested", "test_fail_count",
		"custom_pass_patterns", "custom_fail_patterns", "review_outcome", "review_reason",
		"review_unresolved", "review_headline", "review_session_dir")
}

// list lists the test and the review of a task among its checks. Both were forgotten when its
// agent went on, so they are about the work as it is.
func (was *testedTask) list(t *record, dir string) error {
	if was.Status == "in_progress" {
		return nil // its agent is changing the work
	}
	outcomes := map[string]string{"pass": "passed", "fail": "failed", "unknown": "stopped", "clean": "passed", "attacks": "failed", "unfinished": "impossible"}
	var all []any
	for _, run := range was.Hooks {
		all = append(all, run)
	}
	for _, run := range []struct {
		name, outcome, says string
		fields              map[string]any
	}{
		{"Test", outcomes[was.Test], "The report of the agent is in the history of the task.", map[string]any{"kind": "instruction", "moment": "done", "of": "test"}},
		{"Review", outcomes[was.Review], was.sayReview(), map[string]any{"kind": "review", "moment": "landing", "of": "review", "method": "debate", "problems": was.Unresolved}},
	} {
		if run.outcome == "" {
			continue
		}
		// The same ID each time, so that a start that was cut short leaves nothing behind.
		id := uuid.NewSHA1(uuid.MustParse(filepath.Base(dir)), []byte(run.name)).String()
		if err := os.MkdirAll(filepath.Join(dir, "hooks"), 0o755); err != nil {
			return err
		}
		if err := wholefile.Write(filepath.Join(dir, "hooks", id+".log"), []byte(run.says+"\n"), 0o644); err != nil {
			return err
		}
		maps.Copy(run.fields, map[string]any{
			"id": id, "name": run.name, "folder": "", "trees": map[string]string{},
			"started": was.UpdatedAt, "ended": was.UpdatedAt, "outcome": run.outcome,
			"answers": []any{map[string]any{"turn": was.Turns, "outcome": run.outcome}},
		})
		all = append(all, run.fields)
		t.set("hooks", all)
	}
	return nil
}

func (was *testedTask) sayReview() string {
	switch {
	case was.Review == "unfinished":
		return cmp.Or(was.Why, "The review did not come to an end.")
	case was.Unresolved == 0:
		return "No problem is open."
	}
	open := "1 problem is open."
	if was.Unresolved > 1 {
		open = fmt.Sprintf("%d problems are open.", was.Unresolved)
	}
	return strings.TrimSpace(open + " " + was.Headline)
}
