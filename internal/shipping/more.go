// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"

	"latere.ai/x/wallfacer/internal/release"
)

// MoreChanges is a part of what came with a release, or of what is not released.
//
//ts:export ShippingChanges
type MoreChanges struct {
	Changes []Change `json:"changes"`
	// Next is how many commits come before the next part, or 0 after the last one.
	Next int `json:"next"`
}

const (
	// commitsAtOnce is how many commits a part has, or more where those of a task end later.
	commitsAtOnce = 100
	// commitsInTask is how many commits of one task are looked for past the end of a part.
	commitsInTask = 500
)

// Changes returns the changes of a release of the repository in folder, or without a tag
// those that are not released, that begin after the first so many commits.
func Changes(ctx context.Context, folder, tag string, after int, work []Work) (MoreChanges, error) {
	newest, err := Newest(ctx, folder)
	if err != nil {
		return MoreChanges{}, err
	}
	// All are read from the first one, because a task whose commits lie across the border of
	// two parts is only found by its last commit.
	most := after + commitsAtOnce + commitsInTask
	commits, err := release.Commits(ctx, folder, newest, tag, most)
	if err != nil {
		return MoreChanges{}, err
	}
	more := MoreChanges{Changes: []Change{}}
	passed := 0
	for _, c := range changes(commits, inFolder(work, folder), nil) {
		if passed >= after+commitsAtOnce {
			more.Next = passed
			return more, nil
		}
		if passed >= after {
			more.Changes = append(more.Changes, c)
		}
		passed += c.Commits
	}
	if len(commits) == most {
		more.Next = passed
	}
	return more, nil
}
