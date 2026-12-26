// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package dotenv reads files of variables such as .env.
package dotenv

import (
	"strconv"
	"strings"
)

// Parse returns the variables of a file. The last one of a name counts.
func Parse(raw []byte) map[string]string {
	values := map[string]string{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if name, value, ok := ParseLine(line); ok {
			values[name] = value
		}
	}
	return values
}

// ParseLine reads one line, which can begin with "export ". A value can be in quotes, and
// a comment can follow it. It reports false for a line that sets nothing.
func ParseLine(line string) (name, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	if after, exported := strings.CutPrefix(line, "export "); exported {
		line = strings.TrimSpace(after)
	}
	name, value, ok = strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(name), unquote(withoutComment(value)), true
}

// withoutComment removes a trailing # comment from a value string,
// respecting single and double quotes so that hash characters inside quoted
// regions are preserved literally.
func withoutComment(v string) string {
	inSingleQuote := false
	inDoubleQuote := false
	escapeNext := false

	for i := 0; i < len(v); i++ {
		c := v[i]

		if escapeNext {
			escapeNext = false
			continue
		}
		if c == '\\' && inDoubleQuote {
			escapeNext = true
			continue
		}

		switch c {
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			}
		case '#':
			if !inSingleQuote && !inDoubleQuote {
				return strings.TrimSpace(v[:i])
			}
		}
	}

	return strings.TrimSpace(v)
}

// unquote decodes double-quoted values and strips literal single quotes.
// Invalid escape sequences retain the historical literal parsing behavior.
func unquote(v string) string {
	if len(v) >= 2 {
		if v[0] == '"' && v[len(v)-1] == '"' {
			if decoded, err := strconv.Unquote(v); err == nil {
				return decoded
			}
		}
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}
