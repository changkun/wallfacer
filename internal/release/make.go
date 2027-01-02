// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"latere.ai/x/wallfacer/internal/place"
)

// The reasons why a release is not made. Nothing was changed when one of them is
// returned, except by a command that ended without the tag.
var (
	ErrTagForm     = errors.New("this cannot be the name of a tag")
	ErrTagExists   = errors.New("the tag exists already")
	ErrNotOnBranch = errors.New("the commit is not on the branch that releases are made from")
	ErrNotPushed   = errors.New("the commit is not on the remote yet")
	ErrNotReady    = errors.New("the folder is on another commit or has uncommitted changes")
	ErrCommand     = errors.New("the release command failed")
	ErrNoTag       = errors.New("the command ended without making the tag")
	ErrTagNotSent  = errors.New("the command made the tag and did not push it")
)

// An Order says which release to make.
type Order struct {
	Dir    string // the folder of the repository
	Branch string // the branch that releases are made from
	Commit string // the full hash of a commit on Branch, here or at the remote
	Tag    string
}

// tagForm keeps a tag usable as a word of a command line and of an address.
var tagForm = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._/+-]*$`)

func (o Order) check(ctx context.Context, repo place.Repository) error {
	if !tagForm.MatchString(o.Tag) {
		return ErrTagForm
	}
	tagged, err := repo.IsTagged(ctx, o.Tag)
	switch {
	case errors.Is(err, place.ErrTagName):
		return ErrTagForm
	case err != nil:
		return err
	case tagged:
		return ErrTagExists
	}
	// What was merged on the host is on the branch there before the one of the folder has it.
	hasRemote := repo.HasRemote(ctx)
	switch {
	case hasRemote && repo.IsSent(ctx, o.Commit, o.Branch):
		return nil
	case !repo.IsOn(ctx, o.Commit, o.Branch):
		return ErrNotOnBranch
	case hasRemote:
		return ErrNotPushed
	}
	return nil
}

// Tag makes an annotated tag with message, and pushes it when the repository has
// a remote. A tag that the remote does not take is gone afterwards: what is not
// on the remote was not released. The error is a [*place.Refused] then.
func Tag(ctx context.Context, code place.Place, o Order, message string) error {
	repo := code.Repository(o.Dir)
	if err := o.check(ctx, repo); err != nil {
		return err
	}
	return repo.MakeTag(ctx, o.Tag, o.Commit, message)
}

// Command makes the release with a command of the repository, in which {version}
// stands for the tag. It runs in the folder of the person, as in a terminal, and
// may commit and push. So the folder has to be on the commit without uncommitted
// changes, and nothing else may land in the repository meanwhile.
//
// The output is returned in each case.
func Command(ctx context.Context, code place.Place, o Order, command string) (output string, err error) {
	repo := code.Repository(o.Dir)
	if err := o.check(ctx, repo); err != nil {
		return "", err
	}
	if ready, err := repo.IsAt(ctx, o.Branch, o.Commit); err != nil {
		return "", err
	} else if !ready {
		return "", ErrNotReady
	}
	output, err = repo.Release(ctx, strings.ReplaceAll(command, "{version}", o.Tag))
	if err != nil {
		return output, fmt.Errorf("%w: %w", ErrCommand, err)
	}
	if tagged, err := repo.IsTagged(ctx, o.Tag); err != nil || !tagged {
		return output, ErrNoTag
	}
	if !repo.HasRemote(ctx) {
		return output, nil
	}
	sent, err := repo.HasTag(ctx, o.Tag)
	if err == nil && !sent {
		err = ErrTagNotSent
	}
	return output, err
}
