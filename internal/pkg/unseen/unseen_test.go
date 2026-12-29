// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package unseen_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/unseen"
)

func TestIn(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"", "make check", "a\tb", "grüße 你好 e\u0301", "⚠️ ✓", "echo 'x' | sh -c \"$1\""} {
		if r, found := unseen.In(line); found {
			t.Errorf("%q has %U", line, r)
		}
	}
	for name, r := range map[string]rune{
		"no width": '\u200b', "a joiner": '\u200d', "from right to left": '\u202e', "a hard space": '\u00a0', "an escape": '\x1b', "a line break": '\n',
		"a filler": '\u3164', "a selector": '\U000E0101', "a tag": '\U000E0041', "an empty pattern": '\u2800', "what is no text": '\uFFFE',
	} {
		if got, found := unseen.In("make" + string(r) + " check"); !found || got != r {
			t.Errorf("%s: found %U, %t", name, got, found)
		}
	}
}
