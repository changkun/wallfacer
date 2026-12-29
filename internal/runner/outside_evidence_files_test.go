// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_EvidenceOutlivesTheFolder has a task go on whose folder went when its work landed. The
// agent finds what was shown before, with the picture, and nothing of it is lost for the person.
func TestEdge_EvidenceOutlivesTheFolder(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("dark", `{"requirements": [{"says": "It is dark", "by": "picture", "file": "dark.gif"}, {"says": "It is fast", "by": "output", "run": "time it", "after": "1 s"}]}`,
			map[string]string{"theme.css": "dark", "$WALLFACER_TASK_DIR/evidence/dark.gif": aPicture}),
		says("Because it is easier to read."),
	}}))
	task := b.land(b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})))
	wantDone(t, task)
	if exists(b.taskDir(task)) {
		t.Fatal("the folder of the task is still there")
	}
	task = b.tell(task, "why dark?")
	if got, want := b.evidenceOf(task), "picture: It is dark\noutput: It is fast\n"; got != want {
		t.Errorf("stored is %q, want %q", got, want)
	}
	folder := filepath.Join(b.taskDir(task), "evidence")
	if file := readFile(filepath.Join(folder, "evidence.json")); !strings.Contains(file, "It is dark") || !strings.Contains(file, "It is fast") {
		t.Errorf("the agent finds %q, want what was shown before", file)
	}
	if pictures, _ := filepath.Glob(filepath.Join(folder, "*.gif")); len(pictures) != 1 || readFile(pictures[0]) != aPicture {
		t.Errorf("the agent finds the pictures %v", pictures)
	}
}

// TestEdge_PicturesStayOutOfTheWork has an agent commit everything in a repository in which the
// person ignores a file of their own. Neither the file nor the pictures are part of the work.
func TestEdge_PicturesStayOutOfTheWork(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "mine.txt") // whose last line has no end
	work := says("dark\n--- evidence\n" + `{"requirements": [{"says": "It is dark", "by": "picture", "file": "dark.gif"}]}`)
	work.Mute, work.Git = true, [][]string{{"add", "-A"}, {"commit", "-qm", "theme"}}
	work.Files = map[string]string{"theme.css": "dark", "mine.txt": "mine", ".wallfacer-evidence/dark.gif": aPicture, ".wallfacer-evidence/tries/light.gif": aPicture}
	b := newBench(t, []string{repo}, among(rule{Match: "", Replies: []reply{work}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if got := b.evidenceOf(task); got != "picture: It is dark\n" {
		t.Errorf("stored is %q", got)
	}
	wt := task.WorktreePaths[repo]
	if got := git(t, wt, "show", "--name-only", "--format=", "HEAD"); got != "theme.css" {
		t.Errorf("the commit has %q, want the work alone", got)
	}
	if exists(filepath.Join(wt, ".wallfacer-evidence")) || git(t, wt, "status", "--porcelain") != "" {
		t.Errorf("the working copy has %v", dirNames(t, wt))
	}
}

// TestEdge_EvidenceThatCannotBeStored has an agent make a folder where the file of its evidence
// belongs. It hears of that, and the person still reads what it has shown.
func TestEdge_EvidenceThatCannotBeStored(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{
		showing("It is dark.\n--- evidence\n"+someEvidence, "", map[string]string{"theme.css": "dark", handedIn + "/notes.txt": "a try"}),
		says("I do not know."),
	}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{}))
	if got := text(task.Result); !strings.Contains(got, "It is dark.") || !strings.Contains(got, "It works") {
		t.Errorf("the result is %q, want it with the evidence", got)
	}
	if asked := b.told(1); !strings.Contains(asked, asksForEvidence) || !strings.Contains(asked, "The file cannot be read") {
		t.Errorf("the agent is told %q, want why nothing could be read", asked)
	}
	if !task.Evidence.Nothing {
		t.Errorf("counted %+v, want that nothing is shown", task.Evidence)
	}
}
