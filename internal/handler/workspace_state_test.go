// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestGetWorkspace_FoldersWithoutARemote has the console name the button of a task by what
// happens: nothing goes to others where there are none.
func TestGetWorkspace_FoldersWithoutARemote(t *testing.T) {
	t.Parallel()
	published, own, plain := testrepo.New(t, "a.txt", "one\n"), testrepo.New(t, "a.txt", "one\n"), t.TempDir()
	testrepo.Publish(t, published)
	b := newStaticWorkspaceHandler(t, []string{published, own, plain})

	state := decodeResponse[core.WorkspaceState](t, callRoute(t, b.GetWorkspace, http.MethodGet, "/", ""))
	if want := []string{own, plain}; !slices.Equal(state.Local, want) {
		t.Errorf("folders without a remote are %v, want %v", state.Local, want)
	}
}
