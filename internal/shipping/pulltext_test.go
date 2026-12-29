// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

func reviewed(how hooks.Outcome) []store.HookRun {
	return []store.HookRun{{Kind: hooks.Review, Started: time.Now(), Outcome: how}}
}

func TestPullText(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		task          store.Task
		commands      []string
		closing, kept string
		title, text   string
	}{
		"the commit message": {
			task:  store.Task{Title: "Signs", CommitMessage: "parser: count signs\n\nThe report needs them.\n\n- also minus\n"},
			title: "parser: count signs", text: "The report needs them.\n\n- also minus",
		},
		"what was reviewed": {
			task: store.Task{CommitMessage: "parser: count signs", Hooks: reviewed(hooks.Passed)}, commands: []string{"make lint", "make check"},
			title: "parser: count signs", text: "`make lint` passes. `make check` passes. Agents have reviewed the change.",
		},
		"an issue that it closes": {
			task: store.Task{CommitMessage: "parser: count signs"}, commands: []string{"make check"}, closing: "Closes octo/tally#12",
			title: "parser: count signs", text: "`make check` passes.\n\nCloses octo/tally#12",
		},
		"a record, and one that an agent wrote": {
			task: store.Task{CommitMessage: "parser: count signs\n\nTask: 11111111 Signs\nAccepted-by: Anna Berg"}, kept: "Task: 5b1c9a52 Signs\nAccepted-by: automation",
			title: "parser: count signs", text: "Task: 5b1c9a52 Signs\nAccepted-by: automation",
		},
		"faults":               {task: store.Task{CommitMessage: "count", Hooks: reviewed(hooks.Failed)}, title: "count"},
		"no commit message":    {task: store.Task{Title: "Signs", Prompt: "count signs"}, title: "Signs"},
		"nothing but a prompt": {task: store.Task{Prompt: "  count signs\nand more"}, title: "count signs"},
		"a long prompt":        {task: store.Task{Prompt: "a" + strings.Repeat("世", 100)}, title: "a" + strings.Repeat("世", 70) + "…"},
		"a long title":         {task: store.Task{Title: "a" + strings.Repeat("世", 100)}, title: "a" + strings.Repeat("世", 71)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if title, text := shipping.PullText(&c.task, c.commands, c.closing, c.kept); title != c.title || text != c.text {
				t.Errorf("the pull request has %q\n%q\nwant %q\n%q", title, text, c.title, c.text)
			}
		})
	}
}
