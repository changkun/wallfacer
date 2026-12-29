// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// rowsOf returns the switches that the workspace has, as the console is told.
func rowsOf(t *testing.T, state []byte) []string {
	t.Helper()
	var said struct {
		Rows []string `json:"automation_rows"`
	}
	must(t, json.Unmarshal(state, &said, jsonopt.Read))
	return said.Rows
}

func (a *api) rows(t *testing.T) []string {
	t.Helper()
	return rowsOf(t, a.do(http.MethodGet, "", "").Body.Bytes())
}

// wantRow waits until the stream says that a switch is there, or that it is not.
func (c *boardClient) wantRow(t *testing.T, name string, there bool) {
	t.Helper()
	late := time.After(waitLimit)
	for {
		select {
		case state := <-c.workspace:
			if slices.Contains(rowsOf(t, []byte(state)), name) == there {
				return
			}
		case <-late:
			t.Fatalf("the stream never said that %s is there: %v", name, there)
		}
	}
}

// A switch that can do nothing in a workspace is not offered, and an open page learns when
// that changes.
func TestAutomation_OffersWhatIsPossible(t *testing.T) {
	t.Parallel()
	if rows := newAPI(t, newRepo(t)).rows(t); slices.Contains(rows, "repair") || !slices.Contains(rows, "autoimplement") {
		t.Errorf("a repository on this computer has %v", rows)
	}
	f := newShippingFixture(t, byItself)
	c := f.api.connect(t, "", "")
	c.wantRow(t, "repair", true)
	wantReply(t, f.do(http.MethodDelete, "/api/github", ""), http.StatusNoContent, "")
	c.wantRow(t, "repair", false)
}
