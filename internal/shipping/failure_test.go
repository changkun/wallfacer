// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

// branch reads commits from a line such as "d:running c:failed b a:passed", the
// newest first. One without a word has no checks.
func branch(line string) []github.Commit {
	var commits []github.Commit
	for word := range strings.FieldsSeq(line) {
		hash, state, _ := strings.Cut(word, ":")
		commits = append(commits, github.Commit{Hash: hash, Checks: github.Checks{State: github.CheckState(state)}})
	}
	return commits
}

func TestWhereABranchBeganToFail(t *testing.T) {
	for _, c := range []struct {
		name, branch string
		want         *shipping.Failure
	}{
		{"nothing known", "b a", nil},
		{"passes", "b:passed a:failed", nil},
		{"passes, and the newest one runs", "c:running b:passed a:failed", nil},
		{"one commit", "c:failed b:passed a:passed", &shipping.Failure{First: "c", Passed: "b", Suspects: []string{"c"}, Newest: "c"}},
		{"the repair is not decided", "d:running c:failed b:passed", &shipping.Failure{First: "c", Passed: "b", Suspects: []string{"c"}, Newest: "c"}},
		{"failed for some time", "d:failed c:no_result b:failed a:passed", &shipping.Failure{First: "b", Passed: "a", Suspects: []string{"b"}, Newest: "d"}},
		{"a newer push ended the checks between", "e:failed d:no_result c b:no_result a:passed", &shipping.Failure{First: "e", Passed: "a", Suspects: []string{"e", "d", "c", "b"}, Newest: "e"}},
		{"it is not known when it passed", "c:failed b:failed a:no_result", &shipping.Failure{First: "b", Suspects: []string{"b"}, Newest: "c"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, fails := shipping.Failing(branch(c.branch))
			if fails != (c.want != nil) || c.want != nil && !reflect.DeepEqual(got, *c.want) {
				t.Errorf("%s: fails %v, %+v; want %+v", c.branch, fails, got, c.want)
			}
		})
	}
}

func TestTheNewestCommitThatPassedCanBeReleased(t *testing.T) {
	for line, want := range map[string]string{"d:running c:failed b:passed a:passed": "b", "b:failed a": ""} {
		if got := shipping.Releasable(branch(line)); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}
