// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runnertest

import (
	"reflect"
	"testing"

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
			arg := reflect.Zero(in)
			if in.Kind() == reflect.Pointer {
				arg = reflect.New(in.Elem()) // nobody calls the runner without a task
			}
			args = append(args, arg)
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
