// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package dotenv_test

import (
	"maps"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/dotenv"
)

func TestParse(t *testing.T) {
	for name, c := range map[string]struct {
		file string
		want map[string]string
	}{
		"plain":                      {"A=1\nB = two words \n", map[string]string{"A": "1", "B": "two words"}},
		"empty lines and comments":   {"\n# A=1\n  # B=2\nnothing\n", map[string]string{}},
		"exported":                   {"export A=1", map[string]string{"A": "1"}},
		"lines of Windows":           {"A=1\r\nB=2\r\n", map[string]string{"A": "1", "B": "2"}},
		"a comment behind":           {"A=value # why", map[string]string{"A": "value"}},
		"a hash in double quotes":    {`A="Improve # it" # why`, map[string]string{"A": "Improve # it"}},
		"a hash in single quotes":    {`A='a#b # c' # why`, map[string]string{"A": "a#b # c"}},
		"a hash behind an escape":    {`A="hash # and \\# chars"`, map[string]string{"A": `hash # and \# chars`}},
		"a line break in quotes":     {`A="one\ntwo"`, map[string]string{"A": "one\ntwo"}},
		"an equals sign in a value":  {"URL=postgres://a?b=c", map[string]string{"URL": "postgres://a?b=c"}},
		"the last one of a name":     {"A=1\nA=2", map[string]string{"A": "2"}},
		"a variable without a value": {"A=", map[string]string{"A": ""}},
	} {
		if got := dotenv.Parse([]byte(c.file)); !maps.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
