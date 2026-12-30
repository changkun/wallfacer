// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"io"
	"strings"
	"testing"
)

// TestGrok_Launch checks the whole command for each kind of work.
func TestGrok_Launch(t *testing.T) {
	const always = "--output-format streaming-messages-json --no-auto-update --no-plan "
	for name, tc := range map[string]struct {
		req  Request
		want string
	}{
		"work": {
			Request{Prompt: "- a list", Cwd: "/work", Model: "grok-4.7", Permission: PermissionFull},
			always + "--cwd /work --model grok-4.7 --always-approve --prompt-file PROMPT",
		},
		"more of it, without helpers": {
			Request{Prompt: "- a list", SessionID: "s", Permission: PermissionFull, NoHelpers: true},
			always + "--resume s --no-subagents --always-approve --prompt-file PROMPT",
		},
		"a look": {
			Request{Prompt: "- a list", Permission: PermissionReadOnly},
			always + "--always-approve --deny Edit --deny Write --prompt-file PROMPT",
		},
		"a look in a copy": {
			Request{Prompt: "- a list", SessionID: "s", Fork: true, Permission: PermissionReadOnly},
			always + "--resume s --fork-session --always-approve --deny Edit --deny Write --deny Bash --prompt-file PROMPT",
		},
	} {
		t.Run(name, func(t *testing.T) {
			argv, input := launch(t, grokHarness{}, tc.req)
			if got := strings.Join(argv, " "); got != tc.want {
				t.Errorf("grok gets\n%s, want\n%s", got, tc.want)
			}
			if prompt, err := io.ReadAll(input); err != nil || string(prompt) != tc.req.Prompt {
				t.Errorf("the file has %q, %v, want %q", prompt, err, tc.req.Prompt)
			}
		})
	}
	if _, input := launch(t, grokHarness{}, Request{SessionID: "s"}); input == nil {
		t.Error("a session that goes on without a prompt has none, which grok refuses")
	}
}

// TestGrok_WasCursor checks that what was stored under the earlier name is still known.
func TestGrok_WasCursor(t *testing.T) {
	for _, stored := range []string{"cursor", " Cursor "} {
		var id ID
		if err := id.UnmarshalText([]byte(stored)); err != nil || id != Grok {
			t.Errorf("%q is read as %q, %v", stored, id, err)
		}
		if id, ok := ParseID(stored); !ok || id != Grok {
			t.Errorf("%q is parsed as %q, %t", stored, id, ok)
		}
	}
	if a, model, ok := AccountOf("cursor/composer"); a != "grok" || model != "composer" || !ok {
		t.Errorf("a choice is read as %q with %q, %t", a, model, ok)
	}
}
