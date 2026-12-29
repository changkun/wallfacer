// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
)

func TestHooksAt_AFolderFollowsTheWorkspaceUnlessItHasAListOfItsOwn(t *testing.T) {
	m, _, _ := newCountingManager(t)
	api, web := t.TempDir(), t.TempDir()
	ws, err := m.Create("two", []string{api, web}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check, lint := hooks.Hook{Run: "make check"}, hooks.Hook{Run: "npm run lint", Within: "app"}
	set := func(all []hooks.Hook, of map[string]hooks.Hooks) error {
		_, err := m.Update(ws.ID, func(ws *Workspace) error {
			ws.Hooks, ws.HooksOf = hooks.Hooks{hooks.Landing: all}, of
			return nil
		})
		return err
	}
	same := func(a, b hooks.Hook) bool { return a.Of() == b.Of() }
	want := func(when string, wantAPI, wantWeb []hooks.Hook) {
		t.Helper()
		now := stored(t, m, ws.ID)
		if got := now.HooksAt(api, hooks.Landing); !slices.EqualFunc(got, wantAPI, same) {
			t.Errorf("%s: api: got %+v, want %+v", when, got, wantAPI)
		}
		if got := now.HooksAt(web, hooks.Landing); !slices.EqualFunc(got, wantWeb, same) {
			t.Errorf("%s: web: got %+v, want %+v", when, got, wantWeb)
		}
	}
	want("before a choice", nil, nil)

	all := []hooks.Hook{check, lint}
	for _, c := range []struct {
		when string
		of   map[string]hooks.Hooks
		web  []hooks.Hook
	}{
		{"for all", nil, all},
		{"with a list of its own", map[string]hooks.Hooks{web: {hooks.Landing: {lint}}}, []hooks.Hook{lint}},
		{"with an empty list", map[string]hooks.Hooks{web: {hooks.Landing: {}}}, nil},
		{"with nothing chosen", map[string]hooks.Hooks{web: {}}, all},
	} {
		if err := set(all, c.of); err != nil {
			t.Fatal(err)
		}
		want(c.when, all, c.web)
	}

	if err := set(all, map[string]hooks.Hooks{web: {hooks.Landing: {}}}); err != nil {
		t.Fatal(err)
	}
	for _, folders := range [][]string{{api}, {api, web}} {
		if _, err := m.Update(ws.ID, move(folders...)); err != nil {
			t.Fatal(err)
		}
	}
	want("after web left and came back", all, all)

	for folder, wrong := range map[string]struct {
		own  hooks.Hook
		want error
	}{"/elsewhere": {check, ErrFolderNotOf}, web: {hooks.Hook{}, hooks.ErrRun}} {
		err := set(all, map[string]hooks.Hooks{folder: {hooks.Landing: {wrong.own}}})
		if at, ok := errors.AsType[*FolderError](err); !ok || at.Path != folder || !errors.Is(err, wrong.want) {
			t.Errorf("a wrong list for %s: %v, want %v", folder, err, wrong.want)
		}
	}
	if err := set([]hooks.Hook{{Run: " "}}, nil); !errors.Is(err, hooks.ErrRun) {
		t.Errorf("a hook without a command: %v", err)
	}
	want("after what was refused", all, all)
}
