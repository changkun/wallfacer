// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package evidence

import (
	"regexp"
	"strings"
)

// How programs that run tests say that some have failed. "0 failed", "1 xfailed" and "expected
// failures=1" are none of these.
var failing = regexp.MustCompile(strings.Join([]string{
	`^\s*(?:--- )?FAIL(?:ED|URES!)?(?:$|[\s:(])`,        // go, pytest, unittest, jest, phpunit
	`^test result: FAILED`,                              // cargo
	`^\s*not ok\b`,                                      // tap
	`\b[1-9]\d* (?:tests? )?(?:failed|failing)\b`,       // pytest, vitest, jest, mocha, cargo
	`\bexamples?, [1-9]\d* failures?\b`,                 // rspec
	`\b(?:Failures|Errors): [1-9]`,                      // maven, phpunit
	`(?:^[= ]*|, )[1-9]\d* errors? in \d`,               // pytest that could not begin
	`^\s*(?:make: \*\*\*|exit (?:code|status):? [1-9])`, // whatever was run
}, "|"))

// passing is a line about one test that has passed, whose name can have any words.
var passing = regexp.MustCompile(`^\s*(?:[✓✔√]|ok\b|(?:--- )?PASS)|(?:\bPASSED|\.\.\. ok)\b`)

// failsWith returns the last line of what a test has printed that says that it fails, or nothing.
// An agent that calls it a proof has not read it, or takes a test for one because it exists.
func failsWith(printed string) (line string) {
	for l := range strings.Lines(printed) {
		if failing.MatchString(l) && !passing.MatchString(l) {
			line = strings.Trim(l, "= \t\r\n") // pytest draws a rule around its last line
		}
	}
	return line
}
