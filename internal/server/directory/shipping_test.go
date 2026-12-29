// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory_test

import (
	"errors"
	"testing"

	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

func TestShipping_BelongsToOneOrganization(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		reads := func(person, slug string, want shipchoice.Suggested) {
			t.Helper()
			got, said, err := d.Shipping(t.Context(), person, slug)
			ok(t, err)
			if got != want || said != (want != shipchoice.Suggested{}) {
				t.Errorf("%s ships %+v, %v, want %+v", slug, got, said, want)
			}
		}
		first := shipchoice.Suggested{Shipping: shipchoice.Shipping{Land: shipchoice.LandPush, Release: shipchoice.ReleaseTag, Command: "make release V={version}"}}
		ok(t, d.SetShipping(t.Context(), ada.ID, slug, &first))
		second := shipchoice.Suggested{Shipping: shipchoice.Shipping{Land: shipchoice.LandPullAuto, Release: shipchoice.ReleaseLanding}, Check: "make check"}
		ok(t, d.SetShipping(t.Context(), ada.ID, slug, &second))
		ok(t, d.RenameOrganization(t.Context(), ada.ID, slug, "Another Name"))
		reads(bob.ID, slug, second)
		own := must[[]directory.Place](t)(d.Organizations(t.Context(), bob.ID))
		for _, o := range own {
			if o.Slug != slug {
				reads(bob.ID, o.Slug, shipchoice.Suggested{})
				if _, _, err := d.Shipping(t.Context(), ada.ID, o.Slug); !errors.Is(err, directory.ErrNotFound) {
					t.Errorf("somebody outside reads how it ships: %v", err)
				}
			}
		}
		if err := d.SetShipping(t.Context(), bob.ID, slug, nil); !errors.Is(err, directory.ErrNotOwner) {
			t.Errorf("a member takes it back: %v", err)
		}
		reads(ada.ID, slug, second)
		ok(t, d.SetShipping(t.Context(), ada.ID, slug, nil))
		reads(ada.ID, slug, shipchoice.Suggested{})
	})
}
