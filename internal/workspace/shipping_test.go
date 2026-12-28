// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"testing"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

var (
	unchosen = shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone}
	byPush   = shipchoice.Shipping{Land: shipchoice.LandPush, Check: "make check", Release: shipchoice.ReleaseTag, Command: "make release V={version}"}
	byQueue  = shipchoice.Shipping{Land: shipchoice.LandPullAuto, Release: shipchoice.ReleaseLanding}
)

func choose(all shipchoice.Shipping, of map[string]shipchoice.Shipping) func(*Workspace) error {
	return func(ws *Workspace) error { ws.Shipping, ws.ShippingOf = all, of; return nil }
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
	want := func(when string, wantAPI, wantWeb shipchoice.Shipping) {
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

	set := func(all shipchoice.Shipping, of map[string]shipchoice.Shipping) {
		t.Helper()
		if _, err := m.Update(ws.ID, choose(all, of)); err != nil {
			t.Fatal(err)
		}
	}
	set(byPush, nil)
	want("with one choice", byPush, byPush)

	// An exception replaces all of it: web has no check although the workspace
	// has one.
	set(byPush, map[string]shipchoice.Shipping{web: byQueue})
	want("with an exception", byPush, byQueue)

	set(byPush, nil)
	want("without the exception", byPush, byPush)

	set(byPush, map[string]shipchoice.Shipping{web: byQueue})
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
	if _, err := m.Update(ws.ID, choose(shipchoice.Shipping{Land: shipchoice.LandHere, Check: " make check\n", Release: shipchoice.ReleaseNone, Command: "make release"}, nil)); err != nil {
		t.Fatal(err)
	}
	if got, want := stored(t, m, ws.ID).Shipping, (shipchoice.Shipping{Land: shipchoice.LandHere, Check: "make check", Release: shipchoice.ReleaseNone}); got != want {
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
	if _, err := m.Update(ws.ID, choose(byPush, map[string]shipchoice.Shipping{folder: byQueue})); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		all    shipchoice.Shipping
		of     map[string]shipchoice.Shipping
		want   error
		folder string
	}{
		"no way to land":       {all: shipchoice.Shipping{Land: "ftp", Release: shipchoice.ReleaseNone}, want: shipchoice.ErrLand},
		"half a choice":        {all: shipchoice.Shipping{Release: shipchoice.ReleaseNone}, want: shipchoice.ErrLand},
		"an empty exception":   {all: byPush, of: map[string]shipchoice.Shipping{folder: {}}, want: shipchoice.ErrLand, folder: folder},
		"no way to release":    {all: shipchoice.Shipping{Land: shipchoice.LandHere, Release: "monthly"}, want: shipchoice.ErrRelease},
		"no place for version": {all: shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseTag, Command: "make release"}, want: shipchoice.ErrReleaseCommand},
		"wrong exception":      {all: byPush, of: map[string]shipchoice.Shipping{folder: {Land: "ftp"}}, want: shipchoice.ErrLand, folder: folder},
		"another folder":       {all: byPush, of: map[string]shipchoice.Shipping{"/elsewhere": byQueue}, want: ErrFolderNotOf, folder: "/elsewhere"},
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
	if got := stored(t, m, chosen.ID).ShippingFor("").Land; got != shipchoice.LandHere {
		t.Errorf("the choice of a person became %q", got)
	}
	if got := stored(t, m, fresh.ID).ShippingFor("").Land; got != shipchoice.LandPush {
		t.Errorf("a workspace without a choice has %q", got)
	}
}
