// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

func TestCreateTask_KeepsTheTitleOfThePerson(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(body string) store.Task {
		t.Helper()
		return decode[store.Task](t, a.do(http.MethodPost, "/tasks", body))
	}
	named := create(`{"prompt":"Write the notes of the release","title":" Release notes "}`)
	other := create(`{"prompt":"Check the links"}`)
	if named.Title != "Release notes" {
		t.Errorf("the task is called %q", named.Title)
	}
	if calls := a.r.GenerateTitleCalls; slices.Contains(calls, named.ID) || !slices.Contains(calls, other.ID) {
		t.Errorf("names are made for %v", calls)
	}
}
