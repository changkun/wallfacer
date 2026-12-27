// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// A task of a version in which time, cost and tokens were limits keeps those that a person
// had chosen. An hour was the time of every task, so nobody is known to have chosen it.
func TestNewStore_LimitsBecomeABudget(t *testing.T) {
	for name, tc := range map[string]struct {
		stored string
		want   store.Budget
	}{
		"nothing chosen":  {`"timeout":60`, store.Budget{}},
		"no time at all":  {`"max_cost_usd":2`, store.Budget{CostUSD: 2}},
		"another time":    {`"timeout":90`, store.Budget{Minutes: 90}},
		"cost and tokens": {`"timeout":60,"max_cost_usd":1.5,"max_input_tokens":50000`, store.Budget{CostUSD: 1.5, Tokens: 50000}},
		"everything":      {`"timeout":5,"max_cost_usd":1.5,"max_input_tokens":9`, store.Budget{Minutes: 5, CostUSD: 1.5, Tokens: 9}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, id := t.TempDir(), uuid.New()
			file := filepath.Join(dir, id.String(), "task.json")
			must(t, os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(
				`{"schema_version":5,"id":"`+id.String()+`","prompt":"p","status":"waiting","failure_category":"budget_exceeded","session_id":"s1",`+
					`"usage":{"input_tokens":60000,"cost_usd":3},`+tc.stored+`}`), 0o600))
			s, err := storetest.NewFileStore(t, dir)
			must(t, err)
			b := &mailbox{Store: s, t: t, dir: dir, id: id}
			if got := b.task().Budget; got != tc.want {
				t.Errorf("budget = %+v, want %+v", got, tc.want)
			}
			stored, err := os.ReadFile(file)
			must(t, err)
			for _, old := range []string{"timeout", "max_cost_usd", "max_input_tokens"} {
				if strings.Contains(string(stored), old) {
					t.Errorf("%s is still stored", old)
				}
			}
			b.restart()
			if got := b.task().Budget; got != tc.want {
				t.Errorf("budget after another start = %+v, want %+v", got, tc.want)
			}
			if !b.post(fromPerson("go on")).Starts {
				t.Error("the task that waited because of its limit does not go on")
			}
		})
	}
}
