// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import "testing"

func TestSplitTaskPrompt(t *testing.T) {
	const marked = "<task-prompt>\nBuild it.\n\nTest it.\n</task-prompt>"
	for name, tc := range map[string]struct{ reply, text, prompt string }{
		"an answer":            {"Which database?", "Which database?", ""},
		"only a prompt":        {marked, "Build it.\n\nTest it.", "Build it.\n\nTest it."},
		"with a remark":        {"Shorter now.\n" + marked + "\nAnything else?", "Shorter now.\n\nBuild it.\n\nTest it.\n\nAnything else?", "Build it.\n\nTest it."},
		"indented marks":       {"  <task-prompt> \nGo.\n </task-prompt>", "Go.", "Go."},
		"the last one counts":  {"<task-prompt>\nold\n</task-prompt>\n<task-prompt>\nnew\n</task-prompt>", "<task-prompt>\nold\n</task-prompt>\n\nnew", "new"},
		"cut off":              {"<task-prompt>\nBuild", "<task-prompt>\nBuild", ""},
		"blank":                {"<task-prompt>\n \n</task-prompt>", "<task-prompt>\n \n</task-prompt>", ""},
		"named in a sentence":  {"I use <task-prompt> and </task-prompt>.", "I use <task-prompt> and </task-prompt>.", ""},
		"closed before opened": {"</task-prompt>\n<task-prompt>", "</task-prompt>\n<task-prompt>", ""},
	} {
		if text, prompt := SplitTaskPrompt(tc.reply); text != tc.text || prompt != tc.prompt {
			t.Errorf("%s: got %q, %q; want %q, %q", name, text, prompt, tc.text, tc.prompt)
		}
	}
}
