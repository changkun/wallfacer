// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"cmp"
	"encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// atLatere has the agent at latere.ai be as is says, and the one of Wallfacer be a fake one too.
func atLatere(is harness.Hosted) func(*runner.RunnerConfig) {
	return func(c *runner.RunnerConfig) {
		c.Hosted = func() harness.Hosted { return is }
		c.SessionsDir = filepath.Join(filepath.Dir(c.EnvFile), "sessions")
		c.Binaries[harness.Topos] = c.Binaries[harness.Claude]
	}
}

// toposSays is a run of the agent of Wallfacer, or of the one at latere.ai, that ends with text.
func toposSays(text string) reply {
	return reply{Stdout: `{"kind":"result","text":"` + text + `","session_id":"ses_1","stop_reason":"end_turn"}` + "\n"}
}

// asked returns what the agent of Wallfacer was asked for in a launch.
func (l launch) asked(t *testing.T) harness.Request {
	t.Helper()
	var req harness.Request
	if err := json.Unmarshal([]byte(l.Input), &req, jsonopt.Read); err != nil {
		t.Fatalf("%s was asked %q: %v", l.Harness, l.Input, err)
	}
	return req
}

// The agent at latere.ai works in the folder of the task, which has its worktrees and what the task
// exchanges with this server. A summary of the work is not for it: whoever has the text written has
// no say in what this agent reads for it.
func TestHosted_WorksOnATask(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, []rule{
		{Match: oversightPrompt, Replies: []reply{codexSays(`{"phases":[{"title":"Did the work","summary":"All of it"}]}`)}},
		{Match: "", Replies: []reply{toposSays("Done.")}},
	}, atLatere(harness.Hosted{Ready: true}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{ModelOverride: string(account.Latere)}))
	if task.Status != store.TaskStatusWaiting || task.Result == nil || *task.Result != "Done." {
		t.Fatalf("the task is %s with %q", task.Status, *cmp.Or(task.Result, new("")))
	}
	for _, l := range b.launches() {
		if hosted := l.Harness == string(harness.Topos); hosted == strings.Contains(strings.Join(l.Args, " ")+l.Input, oversightPrompt) {
			t.Errorf("%s got %q %q", l.Harness, l.Args, l.Input)
		}
	}
	got := b.taskLaunches()[0].asked(t)
	room := filepath.Join(b.cfg.WorktreesDir, task.ID.String())
	if got.Model != "latere/thorough" || got.Room != room || got.Cwd != task.WorktreePaths[repo] || got.Permission != harness.PermissionFull {
		t.Errorf("the agent was asked for %+v, want one in %s", got, room)
	}
}

// Text that anybody can have written never reaches it, also when there is nothing else that could
// make a title of it or answer a question. The agent here is then asked, which has no key.
func TestHosted_GetsNoTextOfOthers(t *testing.T) {
	t.Parallel()
	for _, call := range oneShots {
		if call.name == "account check" {
			continue
		}
		t.Run(call.name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, nil, always(toposSays("No key.")), atLatere(harness.Hosted{Ready: true}), func(c *runner.RunnerConfig) {
				c.Binaries[harness.Claude], c.Binaries[harness.Codex] = "/no/such/agent", "/no/such/agent"
				writeFile(t, c.EnvFile, strings.Replace(readFile(c.EnvFile), "OPENAI_API_KEY=key\n", "", 1))
			})
			_, _ = call.call(b)
			for _, l := range b.launches() {
				if model := l.asked(t).Model; model != "latere/" {
					t.Errorf("%s was started with the model %q", l.Harness, model)
				}
			}
		})
	}
}

// What an organization owns is not read by the agent that the person is signed in for, also when a
// task has chosen it before, and when nobody can tell who the owner is.
func TestHosted_NotForAnOrganization(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		owner string
		lost  bool // the list of workspaces cannot be read
		works bool
	}{
		"the person's":             {owner: workspace.Personal, works: true},
		"of nobody yet":            {works: true},
		"of an organization there": {owner: workspace.AtLatere + "org-1"},
		"of one at a server":       {owner: "https://team.example|acme"},
		"of whom nobody can tell":  {owner: workspace.Personal, lost: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			config := t.TempDir()
			mgr, repo := workspacetest.Manager(t, config), runner.NewRepo(t)
			b := newBench(t, []string{repo}, always(toposSays("Done.")), atLatere(harness.Hosted{Ready: true}), func(c *runner.RunnerConfig) { c.WorkspaceManager = mgr })
			b.store, _ = openFolder(t, mgr, repo)
			all, err := workspace.LoadGroups(config)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := mgr.Update(all[0].ID, func(w *workspace.Workspace) error { w.Organization = tc.owner; return nil }); err != nil {
				t.Fatal(err)
			}
			task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{ModelOverride: "latere/quick"})
			if tc.lost {
				writeFile(t, filepath.Join(config, "workspaces.json"), "{")
			}
			task = b.run(task)
			hosted := slices.ContainsFunc(b.launches(), func(l launch) bool {
				return l.Harness == string(harness.Topos) && l.asked(t).Model == "latere/quick"
			})
			if hosted != tc.works || (task.Status == store.TaskStatusWaiting) != tc.works {
				t.Errorf("the task is %s with %q, and the agent worked: %v", task.Status, text(task.Result), hosted)
			}
			if !tc.works && !strings.Contains(text(task.Result), "The agent of latere.ai works in personal workspaces only.") {
				t.Errorf("the task says %q", text(task.Result))
			}
		})
	}
}

// The check of the account asks where tasks work, and may change nothing there.
func TestHosted_AccountCheck(t *testing.T) {
	t.Parallel()
	b := newBench(t, nil, always(toposSays("PASS")), atLatere(harness.Hosted{Ready: true}))
	got, err := b.CheckAccount(t.Context(), account.Latere, b.saved(), "Reply with PASS.")
	if err != nil || got != (runner.AccountCheck{Answer: "PASS", Verdict: hooks.Passed}) {
		t.Fatalf("got %+v, %v, want a pass", got, err)
	}
	if asked := b.launches()[0].asked(t); asked.Cwd != b.cfg.WorktreesDir || asked.Room != "" || asked.Permission != harness.PermissionReadOnly || asked.Model != "latere/thorough" {
		t.Errorf("asked for %+v", asked)
	}
}
