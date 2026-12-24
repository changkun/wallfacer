// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// Compiled regex patterns for test verdict extraction. These are evaluated in
// priority order by parseTestVerdict: markdown bold markers first, then
// explicit labeled patterns, then content-level heuristics, then LLM-style
// inference. Adding a new pattern here requires updating the corresponding
// section in inferPassFromContent or parseTestVerdictFromLine.
var (
	// verdictLabelPattern detects explicit labeled verdict lines such as:
	// "Result: PASS", "Verdict: FAILED", "Status - Pass", etc.
	verdictLabelPattern = regexp.MustCompile(`(?i)\b(?:RESULT|VERDICT|STATUS|OUTCOME|CONCLUSION|SUMMARY)\s*[:\-]?\s*(PASS|PASSED|PASSING|FAIL|FAILED|FAILURE|FAILS)\b`)
	// negatedPassPattern catches explicit negative-pass language near a verdict token.
	// This is treated as a failure to avoid false positives like "NO PASS".
	negatedPassPattern = regexp.MustCompile(`(?i)\b(?:NO|NOT)\s+PASS(?:ED|ING)?\b`)

	// Content-level pass inference patterns for common test runner output formats
	// that don't use the explicit PASS/FAIL vocabulary.

	// xPassingPattern matches Mocha/Jest style: "5 passing", "5 passing (23ms)".
	xPassingPattern = regexp.MustCompile(`(?i)\b\d+\s+passing\b`)
	// allPassedPattern matches "all tests passed", "all 5 checks passed", etc.
	allPassedPattern = regexp.MustCompile(`(?i)\ball\s+(?:\d+\s+)?(?:tests?|checks?|specs?|examples?)\s+pass(?:ed)?\b`)
	// goTestOKPattern matches Go's "ok  github.com/foo/bar  0.003s" at line start.
	goTestOKPattern = regexp.MustCompile(`(?im)^ok\s+\S`)
	// buildSuccessPattern matches Maven/Gradle "BUILD SUCCESS".
	buildSuccessPattern = regexp.MustCompile(`(?i)\bBUILD\s+SUCCESS\b`)
	// nPassedPattern matches "5 passed", "5 tests passed", "5 examples passed" (pytest, rspec, etc.).
	nPassedPattern = regexp.MustCompile(`(?i)\b\d+\s+(?:tests?\s+|specs?\s+|examples?\s+)?passed\b`)
	// allGreenPattern matches "all green", "all 4 cases ... green", "(all green)", etc.
	allGreenPattern = regexp.MustCompile(`(?i)\ball\s+green\b`)
	// succeedPattern matches "passes succeed", "tests succeed", "both succeed", etc.
	succeedPattern = regexp.MustCompile(`(?i)\b(?:pass(?:es)?|tests?|both|all)\s+succeed(?:ed|s)?\b`)
	// failureInContentPattern detects non-zero failure counts used to guard
	// against false-positive pass inference in mixed output like "5 passed, 1 failed".
	failureInContentPattern = regexp.MustCompile(`(?i)\b[1-9]\d*\s+(?:tests?\s+)?(?:failed|failures?|failing)\b`)

	// LLM-style verdict inference patterns for test agents that conclude
	// everything passes but forget to emit the explicit **PASS** marker.

	// satisfiesRequirementsPattern matches "satisfies every requirement", "satisfies all requirements", etc.
	satisfiesRequirementsPattern = regexp.MustCompile(`(?i)\bsatisfies\s+(?:every|all)\s+requirement`)
	// allRequirementsMetPattern matches "all requirements are met", "all requirements met", "meets all requirements", etc.
	allRequirementsMetPattern = regexp.MustCompile(`(?i)\b(?:all\s+requirements?\s+(?:are\s+)?met|meets?\s+(?:all|every)\s+requirements?)\b`)
	// noChangesNeededPattern matches "no changes are needed", "no changes needed", "no changes required", etc.
	noChangesNeededPattern = regexp.MustCompile(`(?i)\bno\s+changes\s+(?:are\s+)?(?:needed|required|necessary)\b`)
	// correctAsWrittenPattern matches "correct as written", "correct as-is", etc.
	correctAsWrittenPattern = regexp.MustCompile(`(?i)\bcorrect\s+as[\s\-](?:written|is)\b`)
	// llmFailureGuardPattern detects explicit failure language from an LLM test
	// agent to prevent false-positive pass inference from the patterns above.
	llmFailureGuardPattern = regexp.MustCompile(`(?i)\b(?:requirement.*(?:not|un)\s*met|does\s+not\s+(?:meet|satisfy)|fail(?:s|ed)?\s+to\s+(?:meet|satisfy)|missing\s+requirement|unmet\s+requirement)\b`)
)

// finishTest stores the verdict in the test agent's answer and hands the task
// to its user. An answer without a verdict counts as a failure, so that nothing
// is merged on the strength of it.
func (x *taskRun) finishTest(answer string) {
	verdict := parseTestVerdict(answer, x.task.CustomPassPatterns, x.task.CustomFailPatterns)
	if verdict == "" {
		verdict = "fail"
	}
	x.check("the verdict", x.store.UpdateTaskTestRun(x.ctx, x.id, false, verdict))
	if verdict == "fail" {
		x.check("the count of failed tests", x.store.IncrementTestFailCount(x.ctx, x.id))
		x.check("the feedback of the test", x.store.UpdateTaskPendingTestFeedback(x.ctx, x.id, buildTestFailureFeedback(answer)))
	} else {
		x.check("the count of failed tests", x.store.ResetTestFailCount(x.ctx, x.id))
	}
	// The summary of the test is there when the task shows its verdict.
	x.r.GenerateTestOversight(x.id, x.task.TestRunStartTurn)
	x.note("Test verification complete: " + strings.ToUpper(verdict))
	if x.move(store.TaskStatusWaiting, store.TriggerSystem) == nil {
		x.beginWaiting()
	}
}

// failTest ends a test whose agent failed. The failure is on the task's
// timeline and says nothing about the work, which goes on waiting for review.
// Without any work, as in a check of a harness, the task itself fails.
func (x *taskRun) failTest(err error) {
	if x.task.Result == nil {
		x.r.failTask(x.taskRecord, failure{err: err, turns: x.turns, noRetry: true})
		return
	}
	logger.Runner.Error("test failed to run", "task", x.id, "error", err)
	if _, ok := x.r.underWay(x.taskRecord); !ok {
		return
	}
	x.setTurns(x.turns)
	x.event(store.EventTypeError, map[string]string{"error": failureText(err)})
	x.dropTest()
}

// dropTest ends a test without a verdict. It counts as failed: nothing is
// merged on the strength of it, and no other test starts by itself. The agent
// of the work is not sent back, because there is nothing to tell it.
func (x *taskRun) dropTest() {
	x.check("the verdict", x.store.UpdateTaskTestRun(x.ctx, x.id, false, "fail"))
	if x.move(store.TaskStatusWaiting, store.TriggerSystem) == nil {
		x.beginWaiting()
	}
}

// parseTestVerdict extracts "pass" or "fail" from a test agent's result text.
// Returns "" if no clear verdict is found.
//
// Detection strategy (in priority order):
//  1. User-defined customFail patterns (immediate fail on match).
//  2. User-defined customPass patterns (immediate pass on match).
//  3. Explicit markdown bold markers (**PASS** or **FAIL**) anywhere in the text.
//  4. The last non-empty line ends with the verdict word, after stripping common
//     trailing punctuation (handles "PASS.", "Result: PASS", etc.).
func parseTestVerdict(result string, customPass, customFail []string) string {
	upper := strings.ToUpper(result)

	// Highest confidence: explicit markdown bold markers.
	if strings.Contains(upper, "**PASS**") {
		return "pass"
	}
	if strings.Contains(upper, "**FAIL**") {
		return "fail"
	}

	// Scan lines from the end, stripping trailing punctuation, and check
	// whether the line contains an explicit labeled verdict or ends with a
	// verdict word. Check a small tail window so trailing status text does not
	// hide a valid verdict.
	lines := strings.Split(upper, "\n")
	maxTailLines := constants.MaxTailLines
	seen := 0
	for _, line := range slices.Backward(lines) {
		line := strings.TrimRight(strings.TrimSpace(line), ".*!?:;,-")
		if line == "" {
			continue
		}

		seen++
		if seen > maxTailLines {
			break
		}

		if verdict := parseTestVerdictFromLine(line); verdict != "" {
			return verdict
		}

		// Legacy compatibility with the older "ends-with PASS/FAIL" logic.
		if strings.HasSuffix(line, "PASS") {
			return "pass"
		}
		if strings.HasSuffix(line, "FAIL") {
			return "fail"
		}
	}

	// Broader content scan for common test runner passing summaries when
	// neither explicit markers nor tail-line heuristics found a verdict.
	if v := inferPassFromContent(result, customPass, customFail); v != "" {
		return v
	}

	return ""
}

// buildTestFailureFeedback wraps the test agent's result text into a
// structured feedback message for the implementation agent to address.
func buildTestFailureFeedback(result string) string {
	result = strings.TrimSpace(result)
	if result == "" {
		result = "The test agent did not provide detailed failure output."
	}
	return "Automated test verification failed. Address the following issues before continuing:\n\n" + result
}

// inferPassFromContent scans the full test output for common test runner
// success patterns that don't use the explicit PASS/FAIL vocabulary.
// customFail patterns are checked first (immediate fail); customPass patterns
// are checked next (immediate pass); then built-in heuristics follow.
// Returns "pass" if a passing pattern is found and no non-zero failure count
// is detected, otherwise "".
func inferPassFromContent(result string, customPass, customFail []string) string {
	// User-defined patterns take priority.
	for _, p := range customFail {
		if re, err := regexp.Compile(p); err == nil && re.MatchString(result) {
			return "fail"
		}
	}
	for _, p := range customPass {
		if re, err := regexp.Compile(p); err == nil && re.MatchString(result) {
			return "pass"
		}
	}

	// If a non-zero number of failures is mentioned, don't infer pass.
	if failureInContentPattern.MatchString(result) {
		return ""
	}
	// "N passing" — Mocha/Jest style.
	if xPassingPattern.MatchString(result) {
		return "pass"
	}
	// "all tests passed", "all 5 checks passed", etc.
	if allPassedPattern.MatchString(result) {
		return "pass"
	}
	// Go test: "ok  github.com/..." at start of line.
	if goTestOKPattern.MatchString(result) {
		return "pass"
	}
	// Maven/Gradle: "BUILD SUCCESS".
	if buildSuccessPattern.MatchString(result) {
		return "pass"
	}
	// Pytest/RSpec: "N passed", "N tests passed", "N examples passed".
	if nPassedPattern.MatchString(result) {
		return "pass"
	}
	// Informal pass indicators: "all green", "passes succeed", etc.
	if allGreenPattern.MatchString(result) {
		return "pass"
	}
	if succeedPattern.MatchString(result) {
		return "pass"
	}

	// LLM-style verdict inference: the test agent concluded everything is
	// fine but forgot to emit the **PASS** marker.
	if !llmFailureGuardPattern.MatchString(result) {
		if satisfiesRequirementsPattern.MatchString(result) ||
			allRequirementsMetPattern.MatchString(result) ||
			noChangesNeededPattern.MatchString(result) ||
			correctAsWrittenPattern.MatchString(result) {
			return "pass"
		}
	}

	return ""
}

// parseTestVerdictFromLine checks a single uppercase line for a labeled verdict
// pattern (e.g. "Result: PASS") or a trailing verdict word (e.g. "...PASS").
// Returns "pass", "fail", or "" if no verdict is detected.
func parseTestVerdictFromLine(line string) string {
	if m := verdictLabelPattern.FindStringSubmatch(line); m != nil {
		return verdictTokenToValue(m[1])
	}

	words := strings.FieldsFunc(line, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	})
	if len(words) == 0 {
		return ""
	}

	// Check negation before default token matching.
	if negatedPassPattern.MatchString(line) {
		return "fail"
	}

	last := words[len(words)-1]
	return verdictTokenToValue(last)
}

// verdictTokenToValue maps uppercase verdict tokens (PASS, PASSED, FAIL, etc.)
// to their normalized values ("pass" or "fail"). Returns "" for unrecognized tokens.
func verdictTokenToValue(token string) string {
	switch strings.ToUpper(token) {
	case "PASS", "PASSED", "PASSING":
		return "pass"
	case "FAIL", "FAILS", "FAILED", "FAILING", "FAILURE", "FAILURES":
		return "fail"
	default:
		return ""
	}
}
