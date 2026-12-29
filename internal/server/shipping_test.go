// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// An owner says how the organization ships. The others and their computers read it, and
// nobody else.
func TestShipping_IsSaidByAnOwner(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	laptop := w.join(t, bob, org)
	at := "/api/o/" + org + "/shipping"
	reads := func(want *shipchoice.Suggested) {
		t.Helper()
		for who, got := range map[string]*shipchoice.Suggested{
			"a member":       read[shipchoice.OfOrganization](bob.ask("GET", at, nil)).Shipping,
			"their computer": read[shipchoice.OfOrganization](laptop.ask("GET", "/api/edge/shipping", nil)).Shipping,
		} {
			if (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%s reads %+v, want %+v", who, got, want)
			}
		}
	}
	says := func(s *shipchoice.Suggested) shipchoice.OfOrganization { return shipchoice.OfOrganization{Shipping: s} }

	reads(nil)
	way := shipchoice.Suggested{Shipping: shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseTag, Command: "make release V={version}"}, Check: "make check"}
	bob.ask("PUT", at, says(&way)).refused(http.StatusForbidden, "owner_required")
	reads(nil)
	untidy := way
	untidy.Check = " make check "
	ada.ask("PUT", at, says(&untidy)).ok()
	reads(&way)

	for code, wrong := range map[string]shipchoice.Suggested{
		"shipping_choice_invalid":          {Shipping: shipchoice.Shipping{Land: "ftp", Release: shipchoice.ReleaseNone}},
		"shipping_command_without_version": {Shipping: shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag, Command: "make release"}},
		// Read aloud it is "make check", and the rest of it stands before that.
		"shipping_command_hidden": {Shipping: shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseNone}, Check: "\u202ekcehc ekam"},
	} {
		ada.ask("PUT", at, says(&wrong)).refused(http.StatusUnprocessableEntity, code)
	}
	reads(&way)

	ada.ask("PUT", at, says(nil)).ok()
	reads(nil)
	ada.ask("DELETE", "/api/o/"+org+"/members/"+bob.me().ID, nil).ok()
	laptop.ask("GET", "/api/edge/shipping", nil).refused(http.StatusUnauthorized, "edge_token_invalid")
}
