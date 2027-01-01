// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

const (
	handedIn = "$WALLFACER_TASK_DIR/evidence/evidence.json"
	aPicture = "GIF89a of the dark theme" // the script of an agent has only text
	// asksForEvidence is what an agent is told that has not handed in all of it.
	asksForEvidence = "Files have changed, and this is missing"
)

// showing is a run that ends with text, writes files, and hands in evidence, or nothing for "".
func showing(text, evidence string, files map[string]string) reply {
	rep := says(text)
	rep.Mute, rep.Files = true, map[string]string{}
	maps.Copy(rep.Files, files)
	if evidence != "" {
		rep.Files[handedIn] = evidence
	}
	return rep
}

// late has the agent change a file after it has shown what it has checked.
func late(rep reply, file, content string) reply {
	rep.Late = map[string]string{file: content}
	return rep
}

// showChecked has the agent of a task show that it has checked its work.
func (b *bench) showChecked(task *store.Task) {
	b.t.Helper()
	if err := b.store.KeepEvidence(b.t.Context(), task.ID, []evidence.Entry{{Says: "It works", By: evidence.Output, Run: "true", After: "exit code 0"}}, nil); err != nil {
		b.t.Fatal(err)
	}
}

// evidenceOf returns what is stored for a task, a line each, without the names of pictures.
func (b *bench) evidenceOf(task *store.Task) string {
	b.t.Helper()
	entries, err := b.store.Evidence(task.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	var said strings.Builder
	for _, e := range entries {
		said.WriteString(string(e.By) + ": " + e.Says)
		if e.Old {
			said.WriteString(" (old)")
		}
		if e.File != "" && readFile(filepath.Join(string(b.store.EvidencePictures(task.ID)), e.File)) != aPicture {
			said.WriteString(" (no picture)")
		}
		said.WriteString("\n")
	}
	return said.String()
}

// TestEdge_Evidence has an agent show a part of what it was given, and asks it once for the rest.
func TestEdge_Evidence(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("It is dark.", `{"requirements": [{"given": 1, "by": "picture", "file": "dark.gif"}, {"says": "It is fast", "by": "output", "run": "time it", "after": "1 s"}]}`,
			map[string]string{"theme.css": "dark", "$WALLFACER_TASK_DIR/evidence/dark.gif": aPicture}),
		says("I have nothing more to show."),
		says("Because it is easier to read."),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "add a dark theme", Criteria: "It is dark\nIt stays after a reload"}))

	first := b.told(0)
	for _, want := range []string{filepath.Join(b.taskDir(task), "evidence", "evidence.json"), "1. It is dark\n2. It stays after a reload"} {
		if !strings.Contains(first, want) {
			t.Errorf("the agent is told %q, want %q in it", first, want)
		}
	}
	if asked := b.told(1); !strings.Contains(asked, asksForEvidence) || !strings.Contains(asked, "- 2. It stays after a reload: It has no entry.") || strings.Contains(asked, "It is dark") {
		t.Errorf("the agent is asked %q, want what is missing alone", asked)
	}
	if got, want := b.evidenceOf(task), "picture: It is dark\nnone: It stays after a reload\noutput: It is fast\n"; got != want {
		t.Errorf("stored is %q, want %q", got, want)
	}
	if want := (evidence.Count{Shown: 2, NotChecked: 1}); task.Evidence != want {
		t.Errorf("counted %+v, want %+v", task.Evidence, want)
	}
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "It is dark." || strings.Contains(b.events(task, store.EventTypeOutput), "nothing more") {
		t.Errorf("status %s with the result %q, want that of the work", task.Status, text(task.Result))
	}

	if b.tell(task, "Why dark?"); len(b.taskLaunches()) != 3 {
		t.Errorf("%d turns, want that an agent which has changed nothing is not asked", len(b.taskLaunches()))
	}
	if again := b.told(2); !strings.Contains(again, "Why dark?\n\nWhen you change files, test your work again, and then bring") || strings.Contains(again, "These requirements are given") {
		t.Errorf("the agent is told %q, want a reminder alone", again)
	}
}

// TestEdge_EvidenceInAnAnswer has an agent hand in evidence that can write only where it works,
// and that makes a commit of everything there.
func TestEdge_EvidenceInAnAnswer(t *testing.T) {
	t.Parallel()
	const shown = "\n--- evidence\n```json\n" + `{"requirements": [{"says": "It is dark", "by": "picture", "file": "dark.gif"}]}` + "\n```\n"
	files := map[string]string{"theme.css": "dark", ".wallfacer-evidence/dark.gif": aPicture}

	t.Run("in a repository", func(t *testing.T) {
		t.Parallel()
		repo := runner.NewRepo(t)
		b := newBench(t, []string{repo}, nil)
		other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call it"})
		rep := says("It is dark." + shown + "--- message\nto: " + shortID(other) + "\n\nThe theme is there.")
		rep.Files, rep.Mute, rep.Git = files, true, [][]string{{"add", "-A"}, {"commit", "-m", "theme"}}
		b.follow(among(rule{Match: "", Replies: []reply{rep}}))
		task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
		if got := b.evidenceOf(task); got != "picture: It is dark\n" {
			t.Errorf("stored is %q", got)
		}
		if got := text(task.Result); strings.Contains(got, "evidence") || !strings.HasPrefix(got, "It is dark.") {
			t.Errorf("the result is %q, want it without the evidence", got)
		}
		if inbox := b.task(other).Inbox; len(inbox) != 1 || inbox[0].Text != "The theme is there." {
			t.Errorf("the other task has %+v, want the message", inbox)
		}
		wantDone(t, b.land(task))
		if got := git(t, repo, "show", "--name-only", "--format=", "HEAD"); got != "theme.css" {
			t.Errorf("the commit has %q, want the work alone", got)
		}
	})
	t.Run("in a folder without git", func(t *testing.T) {
		t.Parallel()
		folder := t.TempDir()
		writeFile(t, filepath.Join(folder, "a.txt"), "start")
		rep := says("It is dark." + shown)
		rep.Files, rep.Mute = files, true
		b := newBench(t, []string{folder}, among(rule{Match: "", Replies: []reply{rep}}))
		task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
		wantDone(t, b.land(task))
		if got := b.evidenceOf(task); got != "picture: It is dark\n" || exists(filepath.Join(folder, ".wallfacer-evidence")) || !exists(filepath.Join(folder, "theme.css")) {
			t.Errorf("stored is %q, and the folder has the pictures: %v", got, exists(filepath.Join(folder, ".wallfacer-evidence")))
		}
	})
}

// TestEdge_EvidenceGetsOld has an agent change files after it has shown something. It is asked to
// check again what it has left as it was, does so the first time, and the command prints the same.
func TestEdge_EvidenceGetsOld(t *testing.T) {
	t.Parallel()
	const both = `{"requirements": [{"says": "It is dark", "by": "test", "run": "check", "after": "ok"}, {"says": "It is fast", "by": "output", "run": "time it", "after": "1 s"}]}`
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", both, map[string]string{"theme.css": "dark"}),
		says("I only looked."),
		late(showing("darker", strings.Replace(both, "1 s", "2 s", 1), nil), "theme.css", "darker"),
		showing("It is still dark.", strings.Replace(both, "1 s", "2 s", 1), nil),
		late(showing("black", strings.Replace(both, "1 s", "3 s", 1), nil), "theme.css", "black"),
		says("I do not know."),
		held(showing("", "", map[string]string{"theme.css": "darkest"})),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	task = b.tell(task, "is it dark?")
	if got, want := b.evidenceOf(task), "test: It is dark\noutput: It is fast\n"; got != want {
		t.Errorf("after a turn that changed nothing, %q is stored, want %q", got, want)
	}
	task = b.tell(task, "darker")
	if asked := b.told(3); !strings.Contains(asked, asksForEvidence) || !strings.Contains(asked, "- It is dark: The files have changed since it was checked.") || strings.Contains(asked, "It is fast") {
		t.Errorf("the agent is asked %q, want for what is old alone", asked)
	}
	if got, want := b.evidenceOf(task), "test: It is dark\noutput: It is fast\n"; got != want || task.Evidence != (evidence.Count{Shown: 2}) {
		t.Errorf("after it was checked again %q is stored and counted %+v, want %q", got, task.Evidence, want)
	}
	task = b.tell(task, "black")
	if got, want := b.evidenceOf(task), "test: It is dark (old)\noutput: It is fast\n"; got != want || task.Evidence != (evidence.Count{Shown: 1, NotChecked: 1}) {
		t.Errorf("after a change %q is stored and counted %+v, want %q", got, task.Evidence, want)
	}
	if file := readFile(filepath.Join(b.taskDir(task), "evidence", "evidence.json")); strings.Count(file, `"old": true`) != 1 {
		t.Errorf("the agent finds %q, want a mark at what is old", file)
	}

	b.say(task, "darkest")
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 7 })
	writeFile(t, filepath.Join(task.WorktreePaths[b.cfg.Workspaces[0]], "theme.css"), "half")
	b.StopAgents(task.ID)
	b.settle()
	if got, want := b.evidenceOf(task), "test: It is dark (old)\noutput: It is fast (old)\n"; got != want {
		t.Errorf("after a turn that was stopped %q is stored, want %q", got, want)
	}
}

// TestEdge_EvidenceWrittenLast has an agent show what it has checked after its last change. What it
// left as it was still stands, and it is not asked for each of them once more.
func TestEdge_EvidenceWrittenLast(t *testing.T) {
	t.Parallel()
	const dark = `{"requirements": [{"says": "It is dark", "by": "test", "run": "check", "after": "ok"}`
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", dark+"]}", map[string]string{"theme.css": "dark", "old.css": ""}),
		showing("darker", dark+`, {"says": "It is fast", "by": "output", "run": "time it", "after": "1 s"}]}`, map[string]string{"theme.css": "darker"}),
	}}))
	task := b.tell(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})), "darker")
	if n := len(b.taskLaunches()); n != 2 || task.Evidence != (evidence.Count{Shown: 2}) {
		t.Errorf("counted %+v after %d turns, want both to stand after 2", task.Evidence, n)
	}
}

// TestEdge_EvidenceOfWorkThatWasRebased has an agent bring in what others have merged. That is no
// change of its work unless there is a conflict.
func TestEdge_EvidenceOfWorkThatWasRebased(t *testing.T) {
	t.Parallel()
	for name, conflicts := range map[string]bool{"in another file": false, "in the same file too": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, nil)
			rebases := says("It is on main now.")
			rebases.Mute, rebases.Git = true, [][]string{{"add", "-A"}, {"commit", "-qm", "dark"}, {"rebase", "-q", "-X", "theirs", "main"}}
			b.follow(among(rule{Match: "", Replies: []reply{showing("dark", someEvidence, map[string]string{"theme.css": "dark"}), rebases, says("I do not know.")}}))
			task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
			writeFile(t, filepath.Join(repo, "other.css"), "light")
			if conflicts {
				writeFile(t, filepath.Join(repo, "theme.css"), "light")
			}
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-qm", "light")

			want, turns := evidence.Count{Shown: 1}, 2
			if conflicts {
				want, turns = evidence.Count{NotChecked: 1}, 3
			}
			task = b.tell(task, "rebase it")
			if git(t, task.WorktreePaths[repo], "log", "-1", "--format=%s", "HEAD~1") != "light" {
				t.Fatal("the work is not on what others have merged")
			}
			if n := len(b.taskLaunches()); task.Evidence != want || n != turns {
				t.Errorf("counted %+v after %d turns, want %+v after %d", task.Evidence, n, want, turns)
			}
		})
	}
}

// TestEdge_EvidenceAfterACrash starts the server again after it has ended while an agent worked.
func TestEdge_EvidenceAfterACrash(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{showing("dark", someEvidence, map[string]string{"theme.css": "dark"})}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	picture := filepath.Join(task.WorktreePaths[b.cfg.Workspaces[0]], ".wallfacer-evidence", "dark.gif")
	writeFile(t, picture, aPicture)
	if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.RecoverOrphanedTasks(t.Context(), b.store)
	if got := b.evidenceOf(task); got != "output: It works (old)\n" || exists(filepath.Dir(picture)) {
		t.Errorf("stored is %q, and the picture is in the work: %v", got, exists(picture))
	}
	b.follow(among(rule{Match: "", Replies: []reply{says("What was I doing?")}}))
	b.tell(task, "go on")
	if file := readFile(filepath.Join(b.taskDir(task), "evidence", "evidence.json")); !strings.Contains(file, `"old": true`) {
		t.Errorf("the agent finds %q, want a mark at what is old", file)
	}
}

// TestEdge_AQuestionInPlaceOfEvidence has an agent change files and then ask its person.
func TestEdge_AQuestionInPlaceOfEvidence(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", `{"requirements": [{"given": 1, "by": "test", "run": "check", "after": "ok"}]}`, map[string]string{"theme.css": "dark"}),
		showing("How dark?", `{"question": "How dark?"}`, map[string]string{"theme.css": "darker"}),
		says("Then it stays."),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Criteria: "It is dark"}))
	task = b.tell(task, "darker")
	if got, n := b.evidenceOf(task), len(b.taskLaunches()); got != "test: It is dark (old)\n" || n != 2 {
		t.Errorf("stored is %q after %d turns, want what was shown before and that nothing is asked for", got, n)
	}
	if task.Question != "How dark?" {
		t.Errorf("the task asks %q", task.Question)
	}
	if task = b.tell(task, "leave it"); task.Question != "" {
		t.Errorf("after its answer the task asks %q", task.Question)
	}
	if file := readFile(filepath.Join(b.taskDir(task), "evidence", "evidence.json")); !strings.Contains(file, "It is dark") || strings.Contains(file, "question") {
		t.Errorf("the agent finds %q, want what was shown before", file)
	}
}

// TestEdge_NothingToShow has agents that have nothing to show: one that changes no files, and one
// that asks another task.
func TestEdge_NothingToShow(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call it"})
	asks := writes("I wait.", "to: "+shortID(other)+"\nasks: yes\n\nDo you call it?")
	asks.Mute, asks.Files["theme.css"] = true, "dark"
	b.follow(among(rule{Match: "", Replies: []reply{says("It is a theme."), asks}}))
	for _, count := range []evidence.Count{{}, {NotChecked: 1}} {
		task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "what is it?", Criteria: "It is dark"}))
		if task.Status != store.TaskStatusWaiting || len(b.launchedWith(asksForEvidence)) != 0 || task.Evidence != count {
			t.Errorf("status %s, asked %q, counted %+v, want %+v", task.Status, b.launchedWith(asksForEvidence), task.Evidence, count)
		}
	}
}

// TestEdge_NothingIsShown has an agent change files and show nothing, also when it is asked. It
// stays so until the files are as they were.
func TestEdge_NothingIsShown(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	undoes := says("It is as it was.")
	undoes.Mute, undoes.Git = true, [][]string{{"clean", "-fdq"}}
	b.follow(among(rule{Match: "", Replies: []reply{
		says("It is a theme."), showing("dark", "", map[string]string{"theme.css": "dark"}), says("I have nothing."), says("Because."), undoes, says("Nothing is left."),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	for _, step := range []struct {
		say   string // is empty for what the task was created with
		count evidence.Count
		turns int
	}{{"", evidence.Count{}, 1}, {"make it dark", evidence.Count{Nothing: true}, 3}, {"why?", evidence.Count{Nothing: true}, 4}, {"undo it", evidence.Count{}, 6}} {
		if step.say != "" {
			task = b.tell(task, step.say)
		}
		if n := len(b.taskLaunches()); task.Evidence != step.count || n != step.turns {
			t.Errorf("%q: counted %+v after %d turns, want %+v after %d", step.say, task.Evidence, n, step.count, step.turns)
		}
	}
}

// TestLanding_AsksAgainWhatWasChecked has the agent change work that was accepted, because it
// conflicts or because a hook fails. What automation has accepted lands only when all of it was
// checked again. What a person has accepted lands as it is.
func TestLanding_AsksAgainWhatWasChecked(t *testing.T) {
	t.Parallel()
	resolves := reply{Git: [][]string{{"rebase", "-X", "theirs", "main"}}, Stdout: says("resolved").Stdout}
	repairs := reply{Files: map[string]string{"fixed.txt": "yes"}, Git: [][]string{{"add", "fixed.txt"}, {"commit", "-m", "fix it"}}, Stdout: says("fixed").Stdout}
	for name, tt := range map[string]struct {
		by      store.Trigger
		does    reply
		again   bool // it checks its work again
		stopped bool
	}{
		"a conflict, checked again":            {store.TriggerAutoSubmit, resolves, true, false},
		"a conflict, not checked again":        {store.TriggerAutoSubmit, resolves, false, true},
		"a failed hook, checked again":         {store.TriggerAutoSubmit, repairs, true, false},
		"a failed hook, not checked again":     {store.TriggerAutoSubmit, repairs, false, true},
		"not checked again, and no automation": {store.TriggerUser, repairs, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			replies := []reply{tt.does}
			if !tt.again {
				replies[0].Mute = true
				replies = append(replies, says("I do not know."))
			}
			b := ships(t, here, taskRules(replies...), repo)
			if tt.does.Files != nil {
				b.checked(testrepo.Command(t, repo, "test -e fixed.txt"))
			}
			task := b.addWork("README.md", "task side")
			commit(t, repo, "other.txt", "came in")
			if tt.does.Files == nil {
				commit(t, repo, "README.md", "main side")
			}
			before := git(t, repo, "rev-parse", "main")
			got := b.acceptAs(task, store.Acceptance{By: tt.by})
			if n := len(b.taskLaunches()); n != len(replies) {
				t.Errorf("%d turns, want %d", n, len(replies))
			}
			if !tt.stopped {
				wantDone(t, got)
				return
			}
			wantStop(t, got, store.ProblemChanged, "has not checked all of it again. Have it check the rest, or select Retry merge.")
			if on := git(t, repo, "rev-parse", "main"); on != before {
				t.Errorf("main is at %s, want nothing of the work there", on)
			}
			wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser}))
		})
	}
}

// TestEdge_AFaultThatEvidenceFinds has an agent find a fault while it checks what was missing.
func TestEdge_AFaultThatEvidenceFinds(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", "", map[string]string{"theme.css": "dark"}),
		showing("It was not dark. Now it is.", someEvidence, map[string]string{"theme.css": "darker"}),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if text(task.Result) != "It was not dark. Now it is." || b.evidenceOf(task) != "output: It works\n" || !strings.Contains(b.told(1), "The file is missing.") {
		t.Errorf("the result is %q with %q after %q", text(task.Result), b.evidenceOf(task), b.told(1))
	}
}

// TestEdge_TheAskCannotFail has the agent fail when it is asked for what is missing: the work is
// done all the same.
func TestEdge_TheAskCannotFail(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", "", map[string]string{"theme.css": "dark"}), {Exit: 1, Stderr: "broken"},
	}}))
	if task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})); task.Status != store.TaskStatusWaiting || text(task.Result) != "dark" {
		t.Errorf("status %s with the result %q, want the work", task.Status, text(task.Result))
	}
}

// TestEdge_WhatIsToldOfEvidence checks what an agent is told anew that goes on: the whole of it
// when its requirements have changed or an earlier version has told it nothing, and where long
// ones are.
func TestEdge_WhatIsToldOfEvidence(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: slices.Repeat([]reply{says("ok")}, 3)}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Criteria: "It is dark"}))
	long := strings.Repeat("It is dark, and darker. ", 200)
	if err := errors.Join(b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusBacklog),
		b.store.EditTask(t.Context(), task.ID, store.TaskEdit{Criteria: &long}),
		b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting)); err != nil {
		t.Fatal(err)
	}
	b.tell(task, "go on")
	file := filepath.Join(b.taskDir(task), "evidence", "requirements.md")
	if told := b.told(1); !strings.Contains(told, "These requirements are given") || !strings.Contains(told, file) || strings.Contains(told, "and darker") || !strings.Contains(readFile(file), "1. It is dark, and darker.") {
		t.Errorf("the agent is told %q, want all of it with the file of the requirements", told)
	}
	for agent, talk := range b.task(task).Conversations {
		talk.Told = ""
		if err := b.store.KeepConversation(t.Context(), task.ID, agent, talk); err != nil {
			t.Fatal(err)
		}
	}
	b.tell(task, "go on again")
	if told := b.told(2); !strings.Contains(told, "These requirements are given") {
		t.Errorf("the agent of an earlier version is told %q, want all of it", told)
	}
}

// TestEdge_ThePrograms tells an agent how it starts the app of its workspace in its own copy.
func TestEdge_ThePrograms(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, mgr, _ := newManagedBench(t, repo, among(rule{Match: "", Replies: []reply{says("ok")}}))
	for _, ws := range mgr.Opened() {
		if _, err := mgr.Update(ws.WorkspaceID, func(w *workspace.Workspace) error {
			w.Programs = []preview.Program{{Name: "web", Folder: repo, Within: "site", Start: "npm run dev -- --port {port}"}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	want := "- web, in " + filepath.Join(task.WorktreePaths[repo], "site") + ": `npm run dev -- --port {port}`"
	if told := b.told(0); !strings.Contains(told, want) {
		t.Errorf("the agent is told %q, want %q in it", told, want)
	}
}
