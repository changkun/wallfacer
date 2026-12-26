// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_AnAgentIsToldOfItsFiles checks that the agent of a task finds what a person
// gave it at the paths that it is told, with the task and with a message, and that
// none of it is in the folder that it works in.
func TestEdge_AnAgentIsToldOfItsFiles(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, _, _ := newManagedBench(t, repo, taskRules(says("one"), says("two"), says("three")))
	waiting := attachment.WaitingIn(b.store.DataDir())
	give := func(name, content string) attachment.Source {
		file, err := waiting.Keep(name, strings.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		source, err := waiting.Find(file.ID)
		if err != nil {
			t.Fatal(err)
		}
		return source
	}
	listed := regexp.MustCompile(`(?m)^- (\S+)`)
	turn := func(task *store.Task, want ...string) {
		t.Helper()
		b.RunBackground(task.ID)
		b.settle()
		told := b.told(len(b.taskLaunches()) - 1)
		paths := listed.FindAllStringSubmatch(told, -1)
		if len(paths) != len(want) {
			t.Fatalf("the agent is told %q, want %d files", told, len(want))
		}
		for i, path := range paths {
			content, err := os.ReadFile(path[1])
			if err != nil || string(content) != want[i] {
				t.Errorf("the agent finds %q at %s, %v, want %q", content, path[1], err, want[i])
			}
			for _, tree := range b.task(task).WorktreePaths {
				if strings.HasPrefix(path[1], tree+string(filepath.Separator)) {
					t.Errorf("%s is in the folder of the work", path[1])
				}
			}
		}
	}

	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{
		Prompt: "Make it as in the picture.", Files: []attachment.Source{give("image.png", "first"), give("log.txt", "log")},
	})
	turn(task, "first", "log")
	if _, err := b.store.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}}, give("image.png", "second")); err != nil {
		t.Fatal(err)
	}
	// The agent knows the first ones from the turn before.
	turn(task, "second")
}
