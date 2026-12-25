// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"slices"
	"strings"
)

// Reason is why an agent CLI gave up, where that decides what to do next.
type Reason int

// The reasons that are told apart.
const (
	ReasonOther       Reason = iota
	ReasonLimit              // the account, or the length of the conversation, is used up
	ReasonSessionLost        // the CLI does not know the session it was asked to go on with
)

// limitWords are groups of words that all occur in what a CLI prints at a limit.
var limitWords = [][]string{
	{"hit", "limit"}, {"rate", "limit"}, {"token", "limit"}, {"too many", "token"},
	{"quota"},
	{"insufficient", "credit"}, {"credit", "too low"},
	{"context", "length"}, {"prompt", "too long"},
}

// ReasonOf reads the reason from what a CLI printed when it failed. The CLIs
// give no code for it, so this is the one place that goes by their words.
func ReasonOf(output string) Reason {
	if strings.Contains(output, "No conversation found") {
		return ReasonSessionLost
	}
	lower := strings.ToLower(output)
	if slices.ContainsFunc(limitWords, func(group []string) bool {
		return !slices.ContainsFunc(group, func(word string) bool { return !strings.Contains(lower, word) })
	}) {
		return ReasonLimit
	}
	return ReasonOther
}
