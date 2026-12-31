// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// newTwoFolders is a workspace with the folders app, which the requests are about, and lib
// beside it.
func newTwoFolders(t *testing.T) (f *dispatchFixture, lib string) {
	t.Helper()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	app, lib := filepath.Join(root, "app"), filepath.Join(root, "lib")
	for _, folder := range []string{app, lib} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f = &dispatchFixture{store: s, runner: &runnertest.MockRunner{}, ws: app}
	f.h = newHandler(t, s, f.runner, t.TempDir(), []string{app, lib}, nil)
	return f, lib
}

// TestSpecDependency_Found finds what a spec depends on by its path from the folder, beside the
// spec, in another folder of the workspace, in the archive and outside of the workspace: the spec
// is validated, and its task waits for the task of the other.
func TestSpecDependency_Found(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ named, at string }{
		"from the folder":           {"specs/web/pay/form.md", "app/specs/web/pay/form.md"},
		"beside it":                 {"form.md", "app/specs/web/pay/form.md"},
		"with a dot":                {"./form.md", "app/specs/web/pay/form.md"},
		"above it":                  {"../form.md", "app/specs/web/form.md"},
		"in another folder":         {"specs/api/form.md", "lib/specs/api/form.md"},
		"by the way there":          {"../lib/specs/api/form.md", "lib/specs/api/form.md"},
		"by the way there from it":  {"../../../../lib/specs/api/form.md", "lib/specs/api/form.md"},
		"archived":                  {"form.md", "app/specs/.archive/web/pay/form.md"},
		"archived, by its old path": {"specs/web/pay/form.md", "app/specs/.archive/web/pay/form.md"},
		"outside":                   {"../other/form.md", "other/form.md"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, _ := newTwoFolders(t)
			earlier := seedTask(t, f.store, "backlog")
			other, archived := dispatchedAs(earlier), strings.Contains(tc.at, "/.archive/")
			if archived {
				other = strings.Replace(other, "status: validated", "status: archived", 1)
			}
			writeTestSpec(t, filepath.Dir(f.ws), tc.at, other)
			writeFanoutSpec(t, f.ws, "web/pay/send.md", "drafted", "Sends it.", []string{tc.named}, nil)

			const path = "specs/web/pay/send.md"
			wantResponse(t, doSpecTransition(t, f.h, map[string]any{"action": "validate", "workspace": f.ws, "path": path}), http.StatusOK, "")
			rec := doSpecTransition(t, f.h, map[string]any{"action": "dispatch", "workspace": f.ws, "paths": []string{path}})
			wantResponse(t, rec, http.StatusCreated, "")
			made := decodeResponse[core.DispatchResult](t, rec).Dispatched[0].TaskID
			var want []string
			if !strings.HasPrefix(tc.at, "other/") && !archived {
				want = []string{earlier}
			}
			for _, task := range f.tasks(t) {
				if task.ID.String() == made && !slices.Equal(task.DependsOn, want) {
					t.Errorf("the task waits for %q, want %q", task.DependsOn, want)
				}
			}
		})
	}
}

// TestSpecDependency_Missing refuses to validate and to dispatch a spec that depends on something
// that is not there, and names it, on the page and in the chat. Nothing changes.
func TestSpecDependency_Missing(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeFanoutSpec(t, f.ws, "web/form.md", "validated", "A form.", nil, nil)
	writeFanoutSpec(t, f.ws, "web/send.md", "drafted", "Sends it.", []string{"form.md", "pay-form.md"}, nil)
	wantResponse(t, transitionSpec(t, f.h, "validate", "specs/web/send.md"), http.StatusUnprocessableEntity, `"missing":["pay-form.md"]`)
	if got := readStatus(t, f.ws, "specs/web/send.md"); got != spec.StatusDrafted {
		t.Errorf("the refused spec is %s", got)
	}

	// An agent can write the status itself.
	writeFanoutSpec(t, f.ws, "web/send.md", "validated", "Sends it.", []string{"form.md", "pay-form.md"}, nil)
	wantResponse(t, f.post(t, "dispatch", false, "specs/web/send.md"), http.StatusBadRequest, `"code":"spec_dependency_missing"`)
	f.assertNoTasks(t)
	resp := f.dispatch(t, false, "specs/web/send.md", "specs/web/form.md")
	if len(resp.Dispatched) != 1 || len(resp.Errors) != 1 || !slices.Equal(resp.Errors[0].Missing, []string{"pay-form.md"}) {
		t.Errorf("of two specs, dispatched %+v, refused %+v", resp.Dispatched, resp.Errors)
	}
}

func TestSpecDependency_MissingOfAParent(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeFanoutSpec(t, f.ws, "web/pay.md", "validated", "Pay.", []string{"specs/web/shop.md"}, nil)
	writeFanoutSpec(t, f.ws, "web/pay/form.md", "validated", "A form.", nil, nil)
	wantResponse(t, f.post(t, "dispatch", false, "specs/web/pay.md"), http.StatusBadRequest, `"missing":["specs/web/shop.md"]`)
	f.assertNoTasks(t)
}

func TestChatStep_MissingDependency(t *testing.T) {
	t.Parallel()
	const want = "This spec depends on a file that is not found. Correct its path in the header. (light.md)"
	f, ws := chatAboutSpec(t, spec.StatusDrafted)
	writeFanoutSpec(t, ws, "local/dark-mode.md", "drafted", "Offer a dark mode.", []string{"light.md"}, nil)
	wantNote(t, f.command(t, "/status validated"), want)
	writeFanoutSpec(t, ws, "local/dark-mode.md", "validated", "Offer a dark mode.", []string{"light.md"}, nil)
	wantNote(t, f.command(t, "/dispatch"), want)
	wantNote(t, f.command(t, "/validate"), `Error: dependency "light.md" does not exist`)
}

// TestSpecDependency_InTheTree names a dependency in the tree by the path of the spec, however the
// file writes it, so that the page and the graph find it.
func TestSpecDependency_InTheTree(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeFanoutSpec(t, f.ws, "web/form.md", "drafted", "A form.", nil, nil)
	writeFanoutSpec(t, f.ws, "web/send.md", "validated", "Sends it.", []string{"form.md", "gone.md"}, nil)
	rec := callRoute(t, f.h.GetSpecTree, http.MethodGet, "/api/specs/tree", "")
	type node struct {
		Path string `json:"path"`
		Spec struct {
			DependsOn []string `json:"depends_on"`
		} `json:"spec"`
		BlockedBy []string `json:"blocked_by"`
	}
	for _, n := range decodeResponse[struct {
		Nodes []node `json:"nodes"`
	}](t, rec).Nodes {
		if n.Path != "specs/web/send.md" {
			continue
		}
		if !slices.Equal(n.Spec.DependsOn, []string{"specs/web/form.md", "gone.md"}) || !slices.Equal(n.BlockedBy, []string{"specs/web/form.md"}) {
			t.Errorf("it depends on %q and is blocked by %q", n.Spec.DependsOn, n.BlockedBy)
		}
	}
}
