// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// verdictLine matches the verdict that the test prompt asks for: a line whose
// last sentence is the word. "Result: **PASS**" is one; "not PASS", "BYPASS"
// and the "--- PASS: TestX" of a log are none.
var verdictLine = regexp.MustCompile(`(?im)(?:^|[.!?:])[^\w\n]*(PASS|PASSED|FAIL|FAILED)[^\w\n]*$`)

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
	x.note("The test " + map[string]string{"pass": "passed.", "fail": "failed."}[verdict])
	if x.move(store.TaskStatusWaiting, store.TriggerSystem) == nil {
		x.beginWaiting()
	}
}

// failTest ends a test whose agent failed. The failure is on the task's
// timeline and says nothing about the work, which goes on waiting for review.
// Without any work, as in a check of a harness, the task itself fails.
func (x *taskRun) failTest(err error) {
	if x.task.Result == nil {
		x.r.failTask(x.taskRecord, failure{err: err, turns: x.turns})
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

// dropTest ends a test that gave no answer. Nothing was found out about the
// work, so its verdict is neither of the two, and the automation leaves the
// task to its user: it submits after a pass, sends the work back after a
// failure, and tests what has no verdict yet.
func (x *taskRun) dropTest() {
	x.check("the verdict", x.store.UpdateTaskTestRun(x.ctx, x.id, false, "unknown"))
	if x.move(store.TaskStatusWaiting, store.TriggerSystem) == nil {
		x.beginWaiting()
	}
}

// parseTestVerdict returns "pass" or "fail", or "" when the answer has no
// verdict. The patterns that the user set for the task come first, those for a
// failure before those for a pass. Without a match the last verdict line
// counts, because an answer may quote others before it.
func parseTestVerdict(answer string, customPass, customFail []string) string {
	matches := func(patterns []string) bool {
		return slices.ContainsFunc(patterns, func(p string) bool {
			re, err := regexp.Compile(p) // checked when the user saved it
			return err == nil && re.MatchString(answer)
		})
	}
	if matches(customFail) {
		return "fail"
	}
	if matches(customPass) {
		return "pass"
	}
	lines := verdictLine.FindAllStringSubmatch(answer, -1)
	if len(lines) == 0 {
		return ""
	}
	if strings.EqualFold(lines[len(lines)-1][1][:4], "pass") {
		return "pass"
	}
	return "fail"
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
