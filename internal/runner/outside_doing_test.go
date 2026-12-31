// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// uses is a line of claude with the use of a tool, by the agent itself or by a helper that the use
// of another tool has started.
func uses(id, tool string, input map[string]string, helper string) string {
	given, err := json.Marshal(input, jsonopt.Write)
	if err != nil {
		panic(err) // a map of texts can be written
	}
	return fmt.Sprintf(`{"type":"assistant","parent_tool_use_id":%q,"message":{"model":"m","content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}`+"\n", helper, id, tool, given)
}

// answered is a line of claude with the end of the use of a tool.
func answered(id string) string {
	return fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":"ok"}]}}`+"\n", id)
}

// doingNow returns what the one agent at work does, as "tool on", or "" while that is not known.
func (b *bench) doingNow() string {
	for _, a := range b.AtWork().In("w") {
		if a.Action != nil {
			if a.Action.Since.IsZero() || a.Kind != atwork.Task {
				b.t.Errorf("an action of %+v since %v", a.Piece, a.Action.Since)
			}
			return strings.TrimSpace(a.Action.Tool + " " + a.Action.On)
		}
	}
	return ""
}

// longestAction is how many letters of a command and of the name of its tool are kept.
const longestAction = len("Bash ") + 201

// TestEdge_WhatAnAgentDoes checks what is known of the action of an agent while it works on a task:
// a path from the working copy on, a command without its keys, and nothing that the agent has said.
func TestEdge_WhatAnAgentDoes(t *testing.T) {
	t.Parallel()
	type input = map[string]string
	bash := func(command string) string {
		return uses("t1", "Bash", input{"command": command, "description": "Words of the agent"}, "")
	}
	for name, tc := range map[string]struct {
		prints string // DIR is the working copy
		want   string
	}{
		"a file":                   {uses("t1", "Read", input{"file_path": "DIR/internal/week.go"}, ""), "Read internal/week.go"},
		"a file by a short path":   {uses("t1", "Edit", input{"file_path": "./web/app.js", "old_string": "a", "new_string": "b"}, ""), "Edit web/app.js"},
		"a file beside the copy":   {uses("t1", "Read", input{"file_path": "../../somebody/notes.txt"}, ""), "Read notes.txt"},
		"a file elsewhere":         {uses("t1", "Read", input{"file_path": "/home/somebody/.config/notes.txt"}, ""), "Read notes.txt"},
		"a file far down":          {uses("t1", "Read", input{"file_path": "DIR/" + strings.Repeat("folder/", 60) + "week.go"}, ""), "Read …" + strings.Repeat("folder/", 60)[7*60-193:] + "week.go"},
		"a folder":                 {uses("t1", "LS", input{"path": "DIR"}, ""), "LS COPY"},
		"what is searched for":     {uses("t1", "Grep", input{"pattern": "func  Week", "path": "DIR/internal"}, ""), "Grep func Week"},
		"an address":               {uses("t1", "WebFetch", input{"url": "https://me:pw@go.dev/doc?token=abc#x", "prompt": "Read it"}, ""), "WebFetch https://go.dev/doc"},
		"a command":                {bash("cd DIR && go test ./..."), "Bash go test ./..."},
		"a command in the copy":    {bash("ls DIR DIR/web DIR-2"), "Bash ls . web DIR-2"},
		"a script":                 {bash("# Look first\ncat > a.txt \\\n  <<EOF\nsecret words\nEOF"), "Bash cat > a.txt <<EOF"},
		"a key in a variable":      {bash("API_KEY=abc123 make release"), "Bash API_KEY=*** make release"},
		"a key in an option":       {bash("deploy --token abc123 --to eu -u me:pw"), "Bash deploy --token *** --to eu -u me:***"},
		"a key in a head":          {bash(`curl -H "X-Api-Key: abc 123" https://a.example`), `Bash curl -H "X-Api-Key: ***" https://a.example`},
		"a long command":           {bash("echo " + strings.Repeat("a", 500)), "Bash echo " + strings.Repeat("a", 500)},
		"a tool of somebody else":  {uses("t1", "mcp__tracker__create", input{"title": "Words of the agent"}, ""), "mcp__tracker__create"},
		"a search for a key":       {uses("t1", "Grep", input{"pattern": "API_KEY=abc123"}, ""), "Grep API_KEY=***"},
		"what another one is told": {uses("t1", "mcp__chat__ask", input{"prompt": "Words of the agent"}, ""), "mcp__chat__ask"},
		"two at once":              {uses("t1", "Read", input{"file_path": "a.go"}, "") + uses("t2", "Bash", input{"command": "make"}, "") + answered("t1"), "Bash make"},
		"the one that still runs":  {uses("t1", "Bash", input{"command": "make"}, "") + uses("t2", "Read", input{"file_path": "a.go"}, "") + answered("t2"), "Bash make"},
		"a helper":                 {uses("t1", "Task", input{"prompt": "Words of the agent"}, "") + uses("t2", "Read", input{"file_path": "a.go"}, "t1"), "Read a.go"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, nil)
			task, copied := b.addWorktreeTask(store.TaskStatusInProgress)
			inJSON := strings.ReplaceAll(copied, `\`, `\\`)
			b.follow(taskRules(reply{Hold: true, Stdout: started + strings.ReplaceAll(tc.prints, "DIR", inJSON)}))
			want := strings.NewReplacer("DIR", copied, "COPY", filepath.Base(copied)).Replace(tc.want)
			if letters := []rune(want); len(letters) > longestAction { // the temporary directory can have a long path
				want = string(letters[:longestAction]) + "…"
			}
			b.RunBackground(task.ID)
			runner.WaitUntil(t, "the agent does "+want, func() bool { return b.doingNow() == want })
		})
	}
}

// TestEdge_AnAgentThinks checks that an agent that uses no tool thinks, also while a helper does.
func TestEdge_AnAgentThinks(t *testing.T) {
	t.Parallel()
	for name, prints := range map[string]string{
		"at first":     "",
		"after a tool": uses("t1", "Read", map[string]string{"file_path": "a.go"}, "") + answered("t1"),
		"in a helper":  uses("t1", "Task", map[string]string{"prompt": "Words of the agent"}, ""),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{t.TempDir()}, taskRules(reply{Hold: true, Stdout: started + prints}))
			b.RunBackground(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}).ID)
			runner.WaitUntil(t, "the agent thinks", b.thinks)
		})
	}
}

// thinks reports whether the one agent at work does something, and uses no tool for it.
func (b *bench) thinks() bool {
	all := b.AtWork().In("w")
	return len(all) == 1 && all[0].Action != nil && all[0].Action.Tool == ""
}

// TestEdge_AnAgentThatIsDoneDoesNothing checks that the action goes with the end of the work, while
// the program still runs, and the agent with the end of the program.
func TestEdge_AnAgentThatIsDoneDoesNothing(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(reply{Talk: 20, Hold: true, Stdout: says("done").Stdout}))
	b.RunBackground(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}).ID)
	runner.WaitUntil(t, "the agent thinks", b.thinks)
	runner.WaitUntil(t, "the agent has given its result", func() bool {
		all := b.AtWork().In("w")
		return len(all) == 1 && all[0].Action == nil
	})
	b.release()
	b.settle()
	if left := b.AtWork().In("w"); len(left) != 0 {
		t.Errorf("afterwards: %+v", left)
	}
}

// TestEdge_WhatCodexDoes checks that another program goes the same way.
func TestEdge_WhatCodexDoes(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{t.TempDir()}, taskRules(reply{Hold: true, Stdout: `{"type":"thread.started","thread_id":"c1"}` + "\n" +
		`{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"/bin/zsh -lc 'go test ./...'"}}` + "\n"}))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Sandbox: harness.Codex})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent runs the tests", func() bool { return b.doingNow() == "Bash go test ./..." })
}
