// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// choices is what a workspace says about how its work ships.
type choices struct {
	Shipping   shipchoice.Shipping            `json:"shipping"`
	ShippingOf map[string]shipchoice.Shipping `json:"shipping_of"`
}

func TestShippingChoices_OfAWorkspaceAndOfOneRepository(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newManagedAPI(t, folder)
	folder = a.folders(t)[0]
	put := func(body string) choices {
		t.Helper()
		rec := a.do(http.MethodPut, "/api/workspaces/"+a.ws, body)
		wantReply(t, rec, http.StatusOK, "")
		return decode[choices](t, rec)
	}
	byPush := shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone}
	byTag := shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseTag, Command: "make release V={version}"}

	if got := put(`{}`); got.Shipping != (shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone}) || got.ShippingOf == nil || len(got.ShippingOf) != 0 {
		t.Errorf("before a choice: %+v", got)
	}
	if got := put(`{"shipping":` + toJSON(t, byPush) + `}`); got.Shipping != byPush {
		t.Errorf("after a choice: %+v", got)
	}
	// Each of the two can be sent alone and leaves the other.
	if got := put(`{"shipping_of":` + toJSON(t, map[string]shipchoice.Shipping{folder: byTag}) + `}`); got.Shipping != byPush || got.ShippingOf[folder] != byTag {
		t.Errorf("with an exception: %+v", got)
	}
	if got := put(`{"shipping_of":{}}`); got.Shipping != byPush || len(got.ShippingOf) != 0 {
		t.Errorf("without the exception: %+v", got)
	}

	for body, code := range map[string]string{
		`{"shipping":{"land":"ftp","release":"none"}}`:                              "shipping_choice_invalid",
		`{"shipping":{"land":"here","release":"tag","command":"make release"}}`:     "shipping_command_without_version",
		`{"shipping_of":{"/elsewhere":{"land":"here","release":"none"}}}`:           "shipping_folder_not_in_workspace",
		`{"shipping_of":{` + toJSON(t, folder) + `:{"land":"","release":"none"}}}`:  "shipping_choice_invalid",
		`{"shipping_of":{` + toJSON(t, folder) + `:{"land":"here","release":"x"}}}`: "shipping_choice_invalid",
	} {
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, body), http.StatusUnprocessableEntity, code)
	}
	// The command that had to pass before work landed was in here until version 0.8. Whoever
	// still sends it hears of it, since nothing would run it.
	wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"shipping":{"land":"here","check":"make check","release":"none","command":""}}`), http.StatusBadRequest, `check`)
	if got := put(`{}`); got.Shipping != byPush || len(got.ShippingOf) != 0 {
		t.Errorf("a refused request changed the choices: %+v", got)
	}
}

// folders returns the folders of the workspace as the server names them.
func (a *api) folders(t *testing.T) []string {
	t.Helper()
	ws, _, err := a.m.WorkspaceByID(a.ws)
	must(t, err)
	return ws.Folders
}
