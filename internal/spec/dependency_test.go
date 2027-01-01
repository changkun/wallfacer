// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// TestPlanDispatch_ByAddressOrFile holds that a dependency is found by the address of the spec and
// by the path of its file, wherever the specs are and whichever repository has them.
func TestPlanDispatch_ByAddressOrFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	api, web := filepath.Join(home, "api"), filepath.Join(home, "web")
	inDocs, inApp := spectest.At(api, "docs/specs"), spec.Place{Code: computer.New(), Folder: web, Dir: filepath.Join(home, "app", "specs")}
	needing := func(on ...string) string {
		return strings.Replace(spectest.Validated, "depends_on: []", "depends_on:\n  - "+strings.Join(on, "\n  - "), 1)
	}
	spectest.Write(t, api, "docs/specs/local/keys.md", spectest.Validated)
	spectest.Write(t, api, "docs/specs/local/login.md", needing("docs/specs/local/keys.md"))
	spectest.Write(t, filepath.Dir(inApp.Dir), "specs/local/form.md", needing(
		"../api/specs/local/login.md", "../api/docs/specs/local/keys.md", filepath.Join(inApp.Dir, "local", "page.md")))
	spectest.Write(t, filepath.Dir(inApp.Dir), "specs/local/page.md", spectest.Validated)

	places := []spec.Place{inDocs, inApp}
	plan := spec.PlanDispatch(places, places, []string{"specs/local/keys.md", "specs/local/login.md", "specs/local/page.md", "specs/local/form.md"})
	if len(plan.Refused) != 0 || len(plan.Specs) != 4 {
		t.Fatalf("planned %+v, refused %+v", plan.Specs, plan.Refused)
	}
	keys, login, page, form := plan.Specs[0], plan.Specs[1], plan.Specs[2], plan.Specs[3]
	if want := []string{keys.TaskID.String()}; !slices.Equal(login.WaitsFor, want) {
		t.Errorf("a spec in docs/specs waits for %v, want %v", login.WaitsFor, want)
	}
	if want := []string{login.TaskID.String(), keys.TaskID.String(), page.TaskID.String()}; !slices.Equal(form.WaitsFor, want) {
		t.Errorf("a spec in the app waits for %v, want %v", form.WaitsFor, want)
	}
}
