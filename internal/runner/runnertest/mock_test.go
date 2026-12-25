// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runnertest

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/runner"
)

// TestMockRunner_NothingSetFailsNothing calls every method of an empty mock: a
// test that sets one answer must not trip over the others.
func TestMockRunner_NothingSetFailsNothing(t *testing.T) {
	var m runner.Interface = &MockRunner{}
	v := reflect.ValueOf(m)
	for method := range reflect.TypeFor[runner.Interface]().Methods() {
		call := v.MethodByName(method.Name)
		args := make([]reflect.Value, 0, call.Type().NumIn())
		for in := range call.Type().Ins() {
			args = append(args, reflect.Zero(in))
		}
		invoke := call.Call
		if call.Type().IsVariadic() {
			invoke = call.CallSlice
		}
		for _, out := range invoke(args) {
			if err, ok := reflect.TypeAssert[error](out); ok {
				t.Errorf("%s fails: %v", method.Name, err)
			}
		}
	}
}

func TestMockRunner_RecordsWhatItIsAskedToDo(t *testing.T) {
	m, id := &MockRunner{}, uuid.New()
	m.RunBackground(id)
	m.StopAgents(id)
	m.Land(id)
	if err := m.TakeOut(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string][]uuid.UUID{
		"started": m.RunCalls(), "stopped": m.KillCalls(), "landing": m.Landing(), "taken out": m.TakeOutCalls,
	} {
		if len(got) != 1 || got[0] != id {
			t.Errorf("%s = %v, want %v", name, got, id)
		}
	}
}
