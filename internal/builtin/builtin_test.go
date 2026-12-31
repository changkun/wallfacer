// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/builtin/modeltest"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) {
	retries.Base, retries.Max = time.Millisecond, time.Millisecond
	if os.Getenv("BUILTIN_CHILD") != "" {
		os.Exit(m.Run()) // the test that has started it says what is in its environment
	}
	os.Exit(testenv.RunIsolated(m))
}

func last(p *modeltest.Provider) modeltest.Request { return p.Asked()[len(p.Asked())-1] }

func must[T any](b T, err error) T {
	if err != nil {
		panic(err)
	}
	return b
}

// place is a computer with a folder for the work and one for the conversations.
type place struct {
	t       *testing.T
	request harness.Request
	environ []string
}

func at(t *testing.T, p *modeltest.Provider) *place {
	t.Helper()
	home := t.TempDir()
	return &place{t: t, request: harness.Request{
		Prompt: "Do the work.", Cwd: t.TempDir(), Sessions: t.TempDir(), Model: "anthropic/claude-opus-5-6", Permission: harness.PermissionFull,
	}, environ: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "USERPROFILE=" + home, "ANTHROPIC_API_KEY=secret", "ANTHROPIC_BASE_URL=" + p.URL}}
}

// run starts the agent as Wallfacer does and returns what it understands of the output.
func (a *place) run() (out harness.Output, told []string, code int) {
	a.t.Helper()
	h, _ := harness.Lookup(harness.BuiltIn())
	command, err := h.Launch(a.request)
	if err != nil {
		a.t.Fatal(err)
	}
	var printed, errs, events bytes.Buffer
	code = Main(a.t.Context(), command.Input, &printed, &errs, a.environ)
	if errs.Len() > 0 {
		a.t.Errorf("printed beside its events: %s", errs.String())
	}
	l := harness.Listen(harness.BuiltIn(), &events)
	_, _ = l.Write(printed.Bytes())
	l.End()
	for e := range harness.ReadEvents(events.Bytes()) {
		line := string(e.Kind)
		if e.Tool != nil {
			line += " " + e.Tool.Name + string(e.Tool.Input) + strings.TrimSpace(e.Tool.Output+e.Tool.Error)
		}
		if e.Kind != harness.KindUsed {
			told = append(told, strings.TrimSpace(line+" "+e.Text))
		}
	}
	return l.Output, told, code
}

func (a *place) file(name string) string {
	raw, err := os.ReadFile(filepath.Join(a.request.Cwd, name))
	if err != nil {
		a.t.Fatal(err)
	}
	return string(raw)
}

// Long work is done to its end, and the next prompt goes on in the same conversation.
func TestLongWork(t *testing.T) {
	t.Parallel()
	const steps = 40
	var answers []string
	for n := range steps {
		answers = append(answers, fmt.Sprintf(modeltest.Runs+"echo step %d >> steps.txt", n))
	}
	p := modeltest.Serve(t, append(answers, "All steps are done.")...)
	a := at(t, p)
	if err := os.WriteFile(filepath.Join(a.request.Cwd, "AGENTS.md"), []byte("Write short lines.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, told, code := a.run()
	if code != 0 || !out.Ended || out.Failed || out.Answer != "All steps are done." || out.StopReason != "end_turn" {
		t.Errorf("ended with %d: %+v", code, out)
	}
	if got := strings.Count(a.file("steps.txt"), "step"); got != steps {
		t.Errorf("%d of %d steps were done", got, steps)
	}
	if want := (harness.Usage{InputTokens: 410, OutputTokens: 205, CacheReadTokens: 4100}); out.Usage != want || out.SoFar != want {
		t.Errorf("used %+v, and on the way %+v, want %+v", out.Usage, out.SoFar, want)
	}
	if out.Model != "claude-opus-5-6" || out.SessionID == "" {
		t.Errorf("model %q, session %q", out.Model, out.SessionID)
	}
	if told[0] != "system_init" || !strings.HasPrefix(told[1], `tool_start Bash{"command":"echo step 0`) || told[2] != "tool_end (no output)" {
		t.Errorf("told %q", told[:3])
	}
	first := p.Asked()[0].Text()
	if !strings.Contains(first, "Write short lines.") {
		t.Error("the instructions of the repository are not in the request")
	}

	a.request.SessionID, a.request.Prompt = out.SessionID, "And now?"
	again, told, _ := a.run()
	if again.SessionID != out.SessionID || again.Answer != "Done." || len(told) != 3 {
		t.Errorf("the next prompt gives %+v, told %q", again, told)
	}
	if messages := last(p).Body["messages"].([]any); len(messages) < 2*steps+3 {
		t.Errorf("it was asked with %d messages, and so has forgotten the work", len(messages))
	}
}

// Before a conversation is too long for the model, its older part becomes a summary, and the work
// goes on.
func TestShortens(t *testing.T) {
	t.Parallel()
	p := modeltest.Serve(t)
	steps := 0
	p.Answer = func(modeltest.Request) string {
		steps++
		p.Reads = 0
		switch {
		case steps == 12:
			p.Reads = 950_000 // of a million
		case steps == 13:
			return "So far the agent has counted to 12."
		case steps > 20:
			return modeltest.Thinks + "That was the last one.\nAll is counted."
		}
		return fmt.Sprintf(modeltest.Runs+"echo step %d", steps)
	}
	out, told, code := at(t, p).run()
	if code != 0 || out.Failed || out.Answer != "All is counted." {
		t.Fatalf("ended with %d: %+v", code, out)
	}
	if !out.Shortened {
		t.Error("nobody is told that it was shortened")
	}
	if got := told[len(told)-3:]; !slices.Equal(got, []string{"thinking That was the last one.", "assistant All is counted.", "result All is counted."}) {
		t.Errorf("at the end it tells %q", got)
	}
	if asked := last(p).Text(); !strings.Contains(asked, "So far the agent has counted to 12.") || strings.Contains(asked, "echo step 2\"") {
		t.Error("the last request has the old steps and not their summary")
	}
}

// An agent that was killed goes on with what it knew.
func TestGoesOnAfterAKill(t *testing.T) {
	t.Parallel()
	p := modeltest.Serve(t, modeltest.Runs+"echo one >> steps.txt", modeltest.Runs+"sleep 30", "I was told to go on.")
	a := at(t, p)
	h, _ := harness.Lookup(harness.BuiltIn())
	command, err := h.Launch(a.request)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=TestChild$")
	child.Env = append(slices.Clone(a.environ), "BUILTIN_CHILD=1")
	child.Stdin = command.Input
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	group, err := procgroup.Start(child)
	if err != nil {
		t.Fatal(err)
	}
	l, printed := harness.Listen(harness.BuiltIn(), io.Discard), make([]byte, 4096)
	for all := ""; !strings.Contains(all, "sleep 30"); {
		n, err := out.Read(printed)
		if err != nil {
			t.Fatalf("it ended after %q: %v", all, err)
		}
		all += string(printed[:n])
		_, _ = l.Write(printed[:n])
	}
	if err := group.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	if l.SessionID == "" || l.SoFar.OutputTokens != 10 {
		t.Fatalf("known of the killed run: %+v", l.Output)
	}
	a.request.SessionID, a.request.Prompt = l.SessionID, ""
	got, _, code := a.run()
	if code != 0 || got.Answer != "I was told to go on." {
		t.Errorf("it goes on with %+v", got)
	}
	asked := last(p).Text()
	if !strings.Contains(asked, "echo one") || !strings.Contains(asked, "Continue.") {
		t.Error("it does not know what it had done")
	}
}

// What the agent has started in the background ends with its work.
func TestLeavesNothingRunning(t *testing.T) {
	t.Parallel()
	a := at(t, modeltest.Serve(t, modeltest.Leaves+"while echo . >> beats.txt; do sleep 0.05; done", modeltest.Runs+"until [ -s beats.txt ]; do sleep 0.05; done"))
	if out, _, _ := a.run(); out.Failed {
		t.Fatalf("%+v", out)
	}
	before := a.file("beats.txt")
	time.Sleep(300 * time.Millisecond)
	if after := a.file("beats.txt"); before == "" || after != before {
		t.Errorf("the command still runs: %d beats after the work, and then %d", len(before), len(after))
	}
}

// TestChild is the agent of [TestGoesOnAfterAKill].
func TestChild(t *testing.T) {
	if os.Getenv("BUILTIN_CHILD") == "" {
		t.Skip("another test starts it")
	}
	os.Exit(Main(t.Context(), os.Stdin, os.Stdout, os.Stderr, os.Environ()))
}

// Work that has not come to its end is no result.
func TestNotDone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(*modeltest.Provider, *place)
		reason harness.Reason
		says   string
	}{
		"the money is used up": {func(p *modeltest.Provider, _ *place) {
			p.Refuses, p.Reason = http.StatusTooManyRequests, "budget_exhausted"
		}, harness.ReasonLimit, "used up"},
		"the rate limit": {func(p *modeltest.Provider, _ *place) {
			p.Refuses, p.Reason = http.StatusTooManyRequests, "rate_limit_error"
		}, harness.ReasonLimit, ""},
		"a key that is wrong": {func(p *modeltest.Provider, _ *place) {
			p.Refuses, p.Reason = http.StatusUnauthorized, "authentication_error"
		}, harness.ReasonOther, "key"},
		"no key":                 {func(_ *modeltest.Provider, a *place) { a.environ = a.environ[:2] }, harness.ReasonNoKey, "API key"},
		"a session that is gone": {func(_ *modeltest.Provider, a *place) { a.request.SessionID = "ses_01K0000000000000000000000A" }, harness.ReasonSessionLost, "conversation"},
		"no key for the account": {func(_ *modeltest.Provider, a *place) { a.request.Model = "latere/google/model" }, harness.ReasonNoKey, "API key"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := modeltest.Serve(t, modeltest.Runs+"true")
			a := at(t, p)
			tc.change(p, a)
			out, _, code := a.run()
			if code == 0 || !out.Failed || out.Reason("") != tc.reason || !strings.Contains(out.Answer, tc.says) {
				t.Errorf("ended with %d, for the reason %d: %+v", code, out.Reason(""), out)
			}
		})
	}
	t.Run("an answer that is too long", func(t *testing.T) {
		p := modeltest.Serve(t, "One", "two", "three", "four")
		p.Stops = "max_tokens"
		if out, _, _ := at(t, p).run(); out.Failed || out.StopReason != "max_tokens" {
			t.Errorf("it is to go on, and ended with %+v", out)
		}
	})
}

// What an agent may do is in the tools that it gets.
func TestTools(t *testing.T) {
	t.Parallel()
	for permission, want := range map[harness.Permission]string{
		harness.PermissionNone:     "",
		harness.PermissionLook:     "read grep glob",
		harness.PermissionReadOnly: "read grep glob",
		harness.PermissionEdit:     "read write edit grep glob web_fetch todo",
		harness.PermissionFull:     "read write edit bash grep glob web_fetch todo",
	} {
		p := modeltest.Serve(t)
		a := at(t, p)
		a.request.Permission = permission
		if out, _, _ := a.run(); out.Failed {
			t.Fatalf("%d: %+v", permission, out)
		}
		var body struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := json.Unmarshal([]byte(p.Asked()[0].Text()), &body, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range body.Tools {
			names = append(names, tool.Name)
		}
		wanted := strings.Fields(want)
		slices.Sort(names)
		slices.Sort(wanted)
		if !slices.Equal(names, wanted) {
			t.Errorf("%d: tools %q, want %q", permission, names, wanted)
		}
	}
}

// A file has the same name for each tool, however the agent has come to know it: from the folder
// it was told, from a command or from a search. On Windows these are three spellings.
func TestFiles(t *testing.T) {
	t.Parallel()
	p := modeltest.Serve(t)
	a := at(t, p)
	folder := must(filepath.EvalSymlinks(a.request.Cwd)) // as the agent is told it
	uses := func(tool string, given map[string]string) string {
		return modeltest.Uses + tool + " " + string(must(json.Marshal(given, jsonopt.Write)))
	}
	steps := []func(before string) string{
		func(string) string {
			return uses("write", map[string]string{"path": filepath.Join(folder, "a.txt"), "content": "one\n"})
		},
		func(string) string { return modeltest.Runs + "pwd" },
		func(before string) string {
			return uses("read", map[string]string{"path": strings.TrimSpace(before) + "/a.txt"})
		},
		func(string) string { return uses("grep", map[string]string{"pattern": "one"}) },
		func(before string) string {
			return uses("edit", map[string]string{"path": strings.TrimSpace(before), "old_string": "one", "new_string": "two"})
		},
		func(string) string { return modeltest.Runs + "mkdir sub && cd sub" },
		func(string) string { return modeltest.Runs + "cat ../a.txt > b.txt" },
	}
	n := 0
	p.Answer = func(r modeltest.Request) string {
		if n++; n > len(steps) {
			return "Done."
		}
		return steps[n-1](r.Result())
	}
	if out, told, _ := a.run(); out.Failed {
		t.Fatalf("%+v, told %q", out, told)
	}
	if got := a.file("sub/b.txt"); got != "two\n" {
		t.Errorf("the last file has %q", got)
	}
}

// The key is not for the commands of the agent, and nothing is left in the repository.
func TestLeavesNoTrace(t *testing.T) {
	t.Parallel()
	p := modeltest.Serve(t, modeltest.Runs+"env > ../env.txt; echo hi > new.txt")
	a := at(t, p)
	a.request.Cwd = filepath.Join(a.request.Cwd, "work")
	if err := os.Mkdir(a.request.Cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	a.environ = append(a.environ, "OPENAI_API_KEY=other", "LATERE_API_KEY=third", "WALLFACER_TASK_DIR=/task")
	git := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = a.request.Cwd
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	git("-c", "user.name=a", "-c", "user.email=a@b.c", "commit", "-q", "--allow-empty", "-m", "first")
	before := git("for-each-ref")
	if out, _, _ := a.run(); out.Failed {
		t.Fatalf("%+v", out)
	}
	env := a.file("../env.txt")
	if strings.Contains(env, "secret") || strings.Contains(env, "other") || strings.Contains(env, "third") || !strings.Contains(env, "WALLFACER_TASK_DIR=/task") {
		t.Errorf("the commands have the environment %s", env)
	}
	if after := git("for-each-ref"); after != before {
		t.Errorf("new refs in the repository: %s", after)
	}
	if status := git("status", "--porcelain"); status != "?? new.txt\n" {
		t.Errorf("changed in the repository: %s", status)
	}
}

// The addresses in the settings have a version at their end or not, and one can lead to the
// models of many makers.
func TestAddresses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		model, version string
		lux            bool
		path, asks     string
		window, output int64
	}{
		"of Anthropic":            {model: "anthropic/claude-opus-5-6", path: "/v1/messages", asks: "claude-opus-5-6", window: 1_000_000, output: 128_000},
		"with a version":          {model: "anthropic/claude-opus-5-6", version: "/v1", path: "/v1/messages", asks: "claude-opus-5-6"},
		"of OpenAI":               {model: "openai/gpt-6.2-sol", path: "/v1/responses", asks: "gpt-6.2-sol", window: 1_050_000, output: 128_000},
		"of OpenAI, with version": {model: "openai/gpt-6.2-sol", version: "/v1", path: "/v1/responses", asks: "gpt-6.2-sol"},
		"without a name":          {path: "/v1/messages", asks: "claude-opus-5-6"},
		"a door of Latere":        {model: "latere/anthropic/claude-opus-5.6", lux: true, path: "/anthropic/v1/messages", asks: "anthropic/claude-opus-5.6", window: 500_000, output: 9000},
		"another door of Latere":  {model: "latere/openai/gpt-6-sol", lux: true, path: "/openai/v1/responses", asks: "openai/gpt-6-sol"},
		"the default of Latere":   {model: "latere/", lux: true, path: "/anthropic/v1/messages", asks: "anthropic/claude-opus-5.6"},
		"a kind at Latere":        {model: "latere/anthropic/claude-haiku", lux: true, path: "/anthropic/v1/messages", asks: "anthropic/claude-haiku-5.5"},
		"a model of nobody":       {model: "anthropic/something-new", path: "/v1/messages", asks: "something-new", window: 200_000, output: 32_000},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := modeltest.Serve(t)
			p.Many = tc.lux
			a := at(t, p)
			a.request.Model = tc.model
			a.environ = a.environ[:2]
			for _, variable := range []string{"ANTHROPIC", "OPENAI", "LATERE"} {
				a.environ = append(a.environ, variable+"_API_KEY=k-"+variable, variable+"_BASE_URL="+p.URL+tc.version)
			}
			out, _, _ := a.run()
			if out.Failed || out.Answer != "Done." || out.Model != tc.asks {
				t.Fatalf("%+v", out)
			}
			if got := p.Asked()[0]; got.Path != tc.path || got.Body["model"] != tc.asks || !strings.HasPrefix(got.Key, "k-") {
				t.Errorf("asked %s for %v with the key %s", got.Path, got.Body["model"], got.Key)
			}
			if tc.window == 0 {
				return
			}
			c, err := connect(t.Context(), tc.model, a.environ)
			if err != nil || c.figures.InputWindow != tc.window || c.figures.MaxOutputTokens != tc.output {
				t.Errorf("figures %+v, %v", c.figures, err)
			}
		})
	}
}

// Old conversations are removed, and those in use stay.
func TestTidy(t *testing.T) {
	t.Parallel()
	p := modeltest.Serve(t)
	a := at(t, p)
	old, _, _ := a.run()
	young, _, _ := a.run()
	header := filepath.Join(a.request.Sessions, "sessions", old.SessionID, "session.json")
	raw := must(os.ReadFile(header))
	var s map[string]any
	if err := json.Unmarshal(raw, &s, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	s["updated_at"] = time.Now().Add(-kept - time.Hour).UTC().Format(time.RFC3339)
	if err := os.WriteFile(header, must(json.Marshal(s, jsonopt.Write)), 0o600); err != nil {
		t.Fatal(err)
	}
	a.run()
	left, err := os.ReadDir(filepath.Join(a.request.Sessions, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range left {
		if strings.HasPrefix(e.Name(), "ses_") {
			names = append(names, e.Name())
		}
	}
	if len(names) != 2 || slices.Contains(names, old.SessionID) || !slices.Contains(names, young.SessionID) {
		t.Errorf("%q are left of %s and %s", names, old.SessionID, young.SessionID)
	}
}
