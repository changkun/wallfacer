// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"fmt"
	"strings"
	"testing"
)

// What is said about tasks is shown as far as there is room for it, the latest first,
// and one task with much to read leaves the others their place on the board.
func TestSharedWork_HasTheLatestRemarks(t *testing.T) {
	said := func(n int, text string) (all []SharedRemark) {
		for i := range n {
			all = append(all, SharedRemark{Text: fmt.Sprintf("%d%s", i, text)})
		}
		return all
	}
	long := strings.Repeat("ä", 3000)
	w := SharedWork{Tasks: []SharedTask{
		{ID: "few", Status: "waiting", Remarks: append(said(2, ""), SharedRemark{Text: " \n"})},
		{ID: "many", Status: "waiting", Remarks: said(30, "")},
	}}
	for range 10 {
		w.Tasks = append(w.Tasks, SharedTask{ID: "long", Status: "done", Remarks: said(30, long)})
	}
	w = w.Cleaned()
	if few := w.Tasks[0].Remarks; len(few) != 2 || few[0].Text != "0" || few[1].Text != "1" {
		t.Errorf("of few, there are %+v", few)
	}
	if many := w.Tasks[1].Remarks; len(many) != 20 || many[0].Text != "10" || many[19].Text != "29" {
		t.Errorf("of many, there are %+v", many)
	}
	size := 0
	for _, task := range w.Tasks {
		for _, r := range task.Remarks {
			if n := len([]rune(r.Text)); n > LongestRemark {
				t.Errorf("a remark has %d letters", n)
			}
			size += len(r.Text)
		}
	}
	if size > 200<<10 || size < 150<<10 {
		t.Errorf("all together have %d bytes", size)
	}
	if last := w.Tasks[len(w.Tasks)-1]; len(w.Tasks) != 12 || last.Remarks == nil || len(last.Remarks) != 0 {
		t.Errorf("the last of %d tasks has %+v", len(w.Tasks), last.Remarks)
	}
}

// A list of repositories without some of them would let more people see the workspace.
func TestSharedWork_NamesAllRepositoriesOrNone(t *testing.T) {
	many := make([]string, 200)
	for i := range many {
		many[i] = fmt.Sprintf("github.com/acme/%d", i)
	}
	for name, c := range map[string]struct {
		say  []string
		want int
	}{
		"two":                         {many[:2], 2},
		"one of them is not known":    {[]string{many[0], ""}, 0},
		"more than anybody checks":    {many, 0},
		"a program that says nothing": {nil, 0},
	} {
		if got := (SharedWork{Repositories: c.say}).Cleaned().Repositories; len(got) != c.want {
			t.Errorf("%s: there are %d, want %d", name, len(got), c.want)
		}
	}
}
