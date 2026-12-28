// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// verdictLine matches the verdict that the test prompt asks for: a line whose
// last sentence is the word. "Result: **PASS**" is one; "not PASS", "BYPASS"
// and the "--- PASS: TestX" of a log are none.
var verdictLine = regexp.MustCompile(`(?im)(?:^|[.!?:])[^\w\n]*(PASS|PASSED|FAIL|FAILED)[^\w\n]*$`)

// passes reports whether an agent has said that the work holds. An answer without a verdict
// counts as one against it, so that nothing goes on by mistake. The patterns of the task are
// for its test.
func (x *taskRun) passes(w *worker, answer string) bool {
	var pass, fail []string
	if w.role.Slug == agents.Testing.Slug {
		pass, fail = x.task.CustomPassPatterns, x.task.CustomFailPatterns
	}
	answer, _ = splitAnswer(answer)
	return parseTestVerdict(answer, pass, fail) == "pass"
}

// verdictOf is what the last turn of a tester has come to, as a task stores it.
func verdictOf(w *worker) string {
	if w.ended == store.StepPassed {
		return "pass"
	}
	return "fail"
}

// test has the tester judge the work of an earlier run. It gets a conversation of its own, so
// that it does not go on with the work.
func (x *taskRun) test(ctx context.Context) {
	w := &worker{role: agents.Testing, judges: true}
	out, err := x.untilAnswered(ctx, w, "", x.testPrompt, x.testPrompt)
	switch {
	case x.history != nil:
		x.r.failTask(x.taskRecord, commitHistoryFailure(x.history))
	case x.broken != nil:
		x.breakOff()
	case err != nil:
		x.failTest(err)
	default:
		x.finishTest(verdictOf(w), out.Answer)
	}
}

// keepVerdict stores what a tester in the workflow has found. It is the test of the task as
// long as nobody changes the work.
func (x *taskRun) keepVerdict(ctx context.Context, w *worker) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.judged = new(readTrees(ctx, x.worktrees))
	x.setTestResult(verdictOf(w))
}

// finishTest stores a verdict and hands the task to its user.
func (x *taskRun) finishTest(verdict, answer string) {
	// The summary of the test is there when the task shows its verdict.
	x.r.GenerateTestOversight(x.id, x.task.TestRunStartTurn)
	x.note("The test " + map[string]string{"pass": "passed.", "fail": "failed."}[verdict])
	x.goOnWith(x.store.EndTest(x.ctx, x.id, verdict, buildTestFailureFeedback(answer)))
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
	x.event(store.EventTypeError, failureEvent(err))
	x.dropTest()
}

// dropTest ends a test that gave no answer. Nothing was found out about the
// work, so its verdict is neither of the two, and the automation leaves the
// task to its user: it submits after a pass, sends the work back after a
// failure, and tests what has no verdict yet.
func (x *taskRun) dropTest() {
	x.goOnWith(x.store.EndTest(x.ctx, x.id, "unknown", ""))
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
