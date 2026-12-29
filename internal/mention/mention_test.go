// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mention_test

import (
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/mention"
)

func TestIn(t *testing.T) {
	const id = "1a2b3c4d-1111-4111-8111-111111111111"
	text := "Go on with [Export](task:1a2b3c4d) and [the same](task:1a2b3c4d), then [all of it](task:" + id + "). " +
		`Read [Export \[old\]](spec:specs/export.md), [this](<spec:my docs/a (1).md>) and [that](spec:my%20docs/b.md).`
	want := []mention.Named{
		{Kind: mention.Task, Of: "1a2b3c4d"}, {Kind: mention.Task, Of: id},
		{Kind: mention.Spec, Of: "specs/export.md"}, {Kind: mention.Spec, Of: "my docs/a (1).md"}, {Kind: mention.Spec, Of: "my docs/b.md"},
	}
	if got := mention.In(text); !slices.Equal(got, want) {
		t.Errorf("In() = %q, want %q", got, want)
	}
}

// Agents, repositories and other people write such links as well.
func TestInLeavesOutWhatIsNotExact(t *testing.T) {
	for _, address := range []string{
		"task:1a2b3c4", "task:1a2b3c4d5", "task:1A2B3C4D", "task:1a2b3c4d/x", "task:../1a2b3c4d", "TASK:1a2b3c4d", "https://example.com/task:1a2b3c4d",
		"spec:/etc/a.md", "spec:../a.md", "spec:a/../../b.md", "spec:a/%2e%2e/%2e%2e/b.md", "spec:a//b.md", "spec:./a.md", "spec:a.html", "spec:https://example.com/a.md", "spec:a.md#x",
	} {
		if got := mention.In("See [it](" + address + ")."); len(got) > 0 {
			t.Errorf("In(%q) = %q, want nothing", address, got)
		}
	}
}
