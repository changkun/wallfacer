// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package marked_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/marked"
)

func TestTake(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		answer, rest, taken string
		found               bool
	}{
		"none":                 {" It is done.\n", " It is done.\n", "", false},
		"at the end":           {"I split it.\n\n--- plan\n{\"parts\": []}\n", "I split it.", `{"parts": []}`, true},
		"in another case":      {"I split it.\n --- Plan \n{}", "I split it.", "{}", true},
		"before a message":     {"I split it.\n--- plan\n{}\n--- message\nto: a1b2c3d4\n\nHello", "I split it.\n--- message\nto: a1b2c3d4\n\nHello", "{}", true},
		"after the evidence":   {"I split it.\n--- evidence\n{\"question\": \"?\"}\n--- plan\n{}", "I split it.\n--- evidence\n{\"question\": \"?\"}", "{}", true},
		"a mark and no more":   {"I split it.\n--- plan", "I split it.", "", true},
		"the word in the text": {"The --- plan\nis short.", "The --- plan\nis short.", "", false},
	} {
		rest, taken, found := marked.Take(tt.answer, "--- plan")
		if rest != tt.rest || taken != tt.taken || found != tt.found {
			t.Errorf("%s: got %q, %q, %v", name, rest, taken, found)
		}
	}
}
