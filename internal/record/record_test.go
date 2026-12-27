// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package record_test

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/record"
)

var whole = record.Entry{
	Task: "5b1c9a52", Title: "Report of the month", By: "Anna Berg", Tested: "by an agent, `make check`", Reviewed: "by agents, 2 findings",
	LookedAt: "src/week.go, src/month.go", Except: []string{"landed by a push (the site was down)", "no review (a typo)"},
}

const wholeText = "Task: 5b1c9a52 Report of the month\n" +
	"Accepted-by: Anna Berg\n" +
	"Tested: by an agent, `make check`\n" +
	"Reviewed: by agents, 2 findings\n" +
	"Looked-at: src/week.go, src/month.go\n" +
	"Exception: landed by a push (the site was down)\n" +
	"Exception: no review (a typo)"

func TestEntry_IsReadAsItWasWritten(t *testing.T) {
	t.Parallel()
	if got := whole.String(); got != wholeText {
		t.Errorf("the lines are\n%s\nwant\n%s", got, wholeText)
	}
	if got := record.In("report: count months\n\nWhy.\n\n" + wholeText + "\n"); !reflect.DeepEqual(got, []record.Entry{whole}) {
		t.Errorf("read are %+v", got)
	}
	named := record.For(uuid.MustParse("5b1c9a52-0000-4000-8000-000000000000"), "Two\nlines ")
	if got, want := named.String(), "Task: 5b1c9a52 Two lines"; got != want {
		t.Errorf("a title with a break is written as %q, want %q", got, want)
	}
	if got, want := whole.OfTask().String(), "Task: 5b1c9a52 Report of the month"; got != want {
		t.Errorf("an earlier commit says %q, want %q", got, want)
	}
}

func TestIn(t *testing.T) {
	t.Parallel()
	one := record.Entry{Task: "11111111", Title: "One", By: "Anna Berg", Except: []string{}}
	two := record.Entry{Task: "22222222", Title: "Two", By: record.Automation, Except: []string{}}
	for name, c := range map[string]struct {
		message string
		want    []record.Entry
	}{
		"none":                         {"fix: count\n\nTested: on a Mac\nReviewed: by Kim", nil},
		"a task that is not one":       {"fix\n\nTask: count the signs\nAccepted-by: Anna Berg", nil},
		"two that a host has joined":   {"All (#3)\n\n* one\n\nTask: 11111111 One\nAccepted-by: Anna Berg\n\n* two\n\nTask: 22222222 Two\nAccepted-by: automation", []record.Entry{one, two}},
		"one right after the other":    {"x\n\nTask: 11111111 One\nAccepted-by: Anna Berg\nTask: 22222222 Two\nAccepted-by: automation", []record.Entry{one, two}},
		"with the line of another one": {"x\n\nTask: 11111111 One\nAccepted-by: Anna Berg\nCo-Authored-By: Kim <k@example.com>", []record.Entry{one}},
		"written on Windows":           {"x\r\n\r\nTask: 11111111 One\r\nAccepted-by: Anna Berg\r\n", []record.Entry{one}},
		"broken by a host": {
			"x\n\nTask: 11111111 One\nAccepted-by: Anna Berg\nException: landed by a push\n(the site was down)",
			[]record.Entry{{Task: "11111111", Title: "One", By: "Anna Berg", Except: []string{"landed by a push (the site was down)"}}},
		},
		"without a title": {"x\n\nTask: 11111111\nAccepted-by: Anna Berg", []record.Entry{{Task: "11111111", By: "Anna Berg", Except: []string{}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := record.In(c.message); !reflect.DeepEqual(got, c.want) {
				t.Errorf("read are %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestWithout(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ message, want string }{
		"nothing to take out":  {"fix: count\n\nTested: on a Mac\n", "fix: count\n\nTested: on a Mac\n"},
		"at the end":           {"fix: count\n\nWhy.\n\n" + wholeText + "\n", "fix: count\n\nWhy."},
		"between two parts":    {"fix: count\n\n" + wholeText + "\n\nCo-Authored-By: Kim", "fix: count\n\nCo-Authored-By: Kim"},
		"two":                  {"fix\n\n" + wholeText + "\n\nand\n\n" + wholeText, "fix\n\nand"},
		"nothing but a record": {wholeText, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := record.Without(c.message); got != c.want {
				t.Errorf("left is %q, want %q", got, c.want)
			}
		})
	}
}
