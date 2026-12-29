// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package marked takes what an agent hands in at the end of its answer, because it cannot write
// into the folder of its task. A line such as "--- plan" stands before it.
package marked

import "strings"

// begins is how each of these lines begins.
const begins = "--- "

// Take parts an answer from what follows a mark in it. That ends with the answer or where the next
// mark begins, such as that of a message.
func Take(answer, mark string) (rest, taken string, found bool) {
	var kept, out strings.Builder
	to := &kept
	for line := range strings.Lines(answer) {
		bare := strings.TrimSpace(line)
		if strings.EqualFold(bare, mark) {
			to, found = &out, true
			continue
		}
		if strings.HasPrefix(bare, begins) {
			to = &kept
		}
		to.WriteString(line)
	}
	if !found {
		return answer, "", false
	}
	return strings.TrimSpace(kept.String()), strings.TrimSpace(out.String()), true
}
