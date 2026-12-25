// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"testing"
)

var (
	unchosen = Shipping{Land: LandHere, Release: ReleaseNone}
	byPush   = Shipping{Land: LandPush, Check: "make check", Release: ReleaseTag, Command: "make release V={version}"}
	byQueue  = Shipping{Land: LandPullAuto, Release: ReleaseLanding}
)

func choose(all Shipping, of map[string]Shipping) func(*Workspace) {
	return func(ws *Workspace) { ws.Shipping, ws.ShippingOf = all, of }
}

// stored returns the workspace as the next start of the server reads it.
func stored(t *testing.T, m *Manager, id string) Workspace {
	t.Helper()
	ws, found, err := m.WorkspaceByID(id)
	if err != nil || !found {
		t.Fatalf("workspace %s: found=%v err=%v", id, found, err)
	}
	return ws
}

func TestShipping_AFolderFollowsTheWorkspaceUnlessItHasItsOwn(t *testing.T) {
	m, _, _ := newCountingManager(t)
	api, web := t.TempDir(), t.TempDir()
	ws, err := m.Create("two", []string{api, web}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := func(when string, wantAPI, wantWeb Shipping) {
		t.Helper()
		now := stored(t, m, ws.ID)
		if got := now.ShippingFor(api); got != wantAPI {
			t.Errorf("%s: api: got %+v, want %+v", when, got, wantAPI)
		}
		if got := now.ShippingFor(web); got != wantWeb {
			t.Errorf("%s: web: got %+v, want %+v", when, got, wantWeb)
		}
	}
	want("before a choice", unchosen, unchosen)

	set := func(all Shipping, of map[string]Shipping) {
		t.Helper()
		if _, err := m.Update(ws.ID, choose(all, of)); err != nil {
			t.Fatal(err)
		}
	}
	set(byPush, nil)
	want("with one choice", byPush, byPush)

	// An exception replaces all of it: web has no check although the workspace
	// has one.
	set(byPush, map[string]Shipping{web: byQueue})
	want("with an exception", byPush, byQueue)

	set(byPush, nil)
	want("without the exception", byPush, byPush)

	set(byPush, map[string]Shipping{web: byQueue})
	for _, folders := range [][]string{{api}, {api, web}} {
		if _, err := m.Update(ws.ID, move(folders...)); err != nil {
			t.Fatal(err)
		}
	}
	want("after web left and came back", byPush, byPush)
}

func TestShipping_ACommandThatIsNeverUsedIsNotKept(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws, err := m.Create("", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ws.ID, choose(Shipping{Land: LandHere, Check: " make check\n", Release: ReleaseNone, Command: "make release"}, nil)); err != nil {
		t.Fatal(err)
	}
	if got, want := stored(t, m, ws.ID).Shipping, (Shipping{Land: LandHere, Check: "make check", Release: ReleaseNone}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestShipping_AWrongChoiceChangesNothing(t *testing.T) {
	m, _, _ := newCountingManager(t)
	folder := t.TempDir()
	ws, err := m.Create("", []string{folder}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ws.ID, choose(byPush, map[string]Shipping{folder: byQueue})); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		all    Shipping
		of     map[string]Shipping
		want   error
		folder string
	}{
		"no way to land":       {all: Shipping{Land: "ftp", Release: ReleaseNone}, want: ErrLand},
		"half a choice":        {all: Shipping{Release: ReleaseNone}, want: ErrLand},
		"an empty exception":   {all: byPush, of: map[string]Shipping{folder: {}}, want: ErrLand, folder: folder},
		"no way to release":    {all: Shipping{Land: LandHere, Release: "monthly"}, want: ErrRelease},
		"no place for version": {all: Shipping{Land: LandHere, Release: ReleaseTag, Command: "make release"}, want: ErrReleaseCommand},
		"wrong exception":      {all: byPush, of: map[string]Shipping{folder: {Land: "ftp"}}, want: ErrLand, folder: folder},
		"another folder":       {all: byPush, of: map[string]Shipping{"/elsewhere": byQueue}, want: ErrFolderNotOf, folder: "/elsewhere"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := m.Update(ws.ID, choose(tc.all, tc.of))
			if !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
			if at, ok := errors.AsType[*FolderError](err); ok != (tc.folder != "") || ok && at.Path != tc.folder {
				t.Errorf("the error names the folder %+v, want %q", at, tc.folder)
			}
			now := stored(t, m, ws.ID)
			if now.Shipping != byPush || now.ShippingOf[folder] != byQueue || len(now.ShippingOf) != 1 {
				t.Errorf("the choices changed: %+v %+v", now.Shipping, now.ShippingOf)
			}
		})
	}
	if _, err := m.Update("nobody", choose(byPush, nil)); !errors.Is(err, ErrNotFound) {
		t.Errorf("a workspace that does not exist: %v", err)
	}
}

func TestPushByDefault_LeavesAChoiceAsItIs(t *testing.T) {
	m, _, _ := newCountingManager(t)
	chosen, err := m.Create("chosen", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := m.Create("fresh", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(chosen.ID, choose(unchosen, nil)); err != nil {
		t.Fatal(err)
	}
	if err := m.PushByDefault(); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, m, chosen.ID).ShippingFor("").Land; got != LandHere {
		t.Errorf("the choice of a person became %q", got)
	}
	if got := stored(t, m, fresh.ID).ShippingFor("").Land; got != LandPush {
		t.Errorf("a workspace without a choice has %q", got)
	}
}
