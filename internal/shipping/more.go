// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"cmp"
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
)

// MoreChanges is a part of what came with a release, or of what is not released.
//
//ts:export ShippingChanges
type MoreChanges struct {
	Changes []Change `json:"changes"`
	// Next is the commit that the next part begins with, or empty after the last one.
	Next string `json:"next"`
}

// A Question asks for a part of the changes of a repository.
type Question struct {
	Release string // the tag of one, or empty for what is not released
	From    string // the commit that the part begins with, or empty for the newest one
	Only    record.Only
}

// Changes returns a part of the changes of the repository in folder. A repository whose branch
// has no commit has none.
func Changes(ctx context.Context, code place.Place, folder string, q Question, work []Work) (MoreChanges, error) {
	newest, err := Newest(ctx, code, folder)
	if errors.Is(err, ErrNoBranch) {
		return MoreChanges{Changes: []Change{}}, nil
	} else if err != nil {
		return MoreChanges{}, err
	}
	came, err := release.Range(ctx, code, folder, newest, q.Release)
	if err != nil {
		return MoreChanges{}, err
	}
	mine := inFolder(work, folder)
	page, err := record.Read(ctx, code, folder, record.Question{From: cmp.Or(q.From, came.To), Without: came.Without, Only: q.Only, Landings: landings(mine)})
	if err != nil {
		return MoreChanges{}, err
	}
	return MoreChanges{Changes: named(page.Changes, mine, nil), Next: page.Next}, nil
}

// MoreReleases are releases that the page does not have, the newest first.
//
//ts:export ShippingReleases
type MoreReleases struct {
	Releases []Released `json:"releases"`
}

// OlderReleases returns the releases of the repository in folder that came before the one of a
// tag, as many as the page has.
func OlderReleases(ctx context.Context, code place.Place, folder, tag string, work []Work) (MoreReleases, error) {
	more := MoreReleases{Releases: []Released{}}
	branch, err := Newest(ctx, code, folder)
	if err != nil {
		return more, err
	}
	list, err := release.Older(ctx, code, folder, branch, tag, shownReleases)
	if err != nil {
		return more, err
	}
	mine := inFolder(work, folder)
	for _, r := range list {
		more.Releases = append(more.Releases, released(r, mine, nil))
	}
	return more, nil
}
