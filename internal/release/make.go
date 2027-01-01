// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/shell"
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

// A Refused is the answer of a remote that did not take the tag.
type Refused = gitremote.Refused

// An Order says which release to make.
type Order struct {
	Dir    string // the folder of the repository
	Branch string // the branch that releases are made from
	Commit string // the full hash of a commit on Branch, here or at the remote
	Tag    string
}

// tagForm keeps a tag usable as a word of a command line and of an address.
var tagForm = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._/+-]*$`)

func (o Order) check(ctx context.Context) error {
	if !tagForm.MatchString(o.Tag) || o.git(ctx, "check-ref-format", "refs/tags/"+o.Tag) != nil {
		return ErrTagForm
	}
	if o.git(ctx, "rev-parse", "--verify", "--quiet", "refs/tags/"+o.Tag) == nil {
		return ErrTagExists
	}
	// What was merged on the host is on the branch there before the one of the folder has it.
	hasRemote := gitorigin.IsSet(ctx, o.Dir)
	switch {
	case hasRemote && o.isOn(ctx, "refs/remotes/origin/"+o.Branch):
		return nil
	case !o.isOn(ctx, "refs/heads/"+o.Branch):
		return ErrNotOnBranch
	case hasRemote:
		return ErrNotPushed
	}
	return nil
}

func (o Order) isOn(ctx context.Context, branch string) bool {
	return o.git(ctx, "merge-base", "--is-ancestor", o.Commit, branch) == nil
}

func (o Order) git(ctx context.Context, args ...string) error {
	return cmdexec.Git(o.Dir, args...).WithContext(ctx).Run()
}

// Tag makes an annotated tag with message, and pushes it when the repository has
// a remote. A tag that the remote does not take is gone afterwards: what is not
// on the remote was not released.
func Tag(ctx context.Context, o Order, message string) error {
	if err := o.check(ctx); err != nil {
		return err
	}
	out, err := cmdexec.Git(o.Dir, "tag", "--annotate", "--cleanup=whitespace", "--message="+message, o.Tag, o.Commit).WithContext(ctx).Combined()
	if err != nil {
		return fmt.Errorf("make the tag %s: %w: %s", o.Tag, err, out)
	}
	if !gitorigin.IsSet(ctx, o.Dir) {
		return nil
	}
	ref := "refs/tags/" + o.Tag
	made, err := cmdexec.Git(o.Dir, "rev-parse", ref).WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("read the tag %s: %w", o.Tag, err)
	}
	if err := gitremote.Push(ctx, o.Dir, ref); err != nil {
		// Also when ctx has ended. If the remote took the tag and only the answer
		// was lost, the next fetch brings it back.
		undo := cmdexec.Git(o.Dir, "update-ref", "-d", ref, made).WithContext(context.WithoutCancel(ctx)).Run()
		return errors.Join(err, undo)
	}
	return nil
}

// Command makes the release with a command of the repository, in which {version}
// stands for the tag. It runs in the folder of the person, as in a terminal, and
// may commit and push. So the folder has to be on the commit without uncommitted
// changes, and nothing else may land in the repository meanwhile.
//
// The output is returned in each case.
func Command(ctx context.Context, o Order, command string) (output string, err error) {
	if err := o.check(ctx); err != nil {
		return "", err
	}
	if err := o.ready(ctx); err != nil {
		return "", err
	}
	output, err = shell.Run(ctx, o.Dir, strings.ReplaceAll(command, "{version}", o.Tag))
	if err != nil {
		return output, fmt.Errorf("%w: %w", ErrCommand, err)
	}
	if o.git(ctx, "rev-parse", "--verify", "--quiet", "refs/tags/"+o.Tag) != nil {
		return output, ErrNoTag
	}
	if !gitorigin.IsSet(ctx, o.Dir) {
		return output, nil
	}
	sent, err := gitremote.HasTag(ctx, o.Dir, o.Tag)
	if err == nil && !sent {
		err = ErrTagNotSent
	}
	return output, err
}

// ready reports whether the folder is as a command that makes a release needs it.
func (o Order) ready(ctx context.Context) error {
	branch, err := cmdexec.Git(o.Dir, "symbolic-ref", "--short", "--quiet", "HEAD").WithContext(ctx).Output()
	if err != nil || branch != o.Branch {
		return ErrNotReady
	}
	head, err := cmdexec.Git(o.Dir, "rev-parse", "HEAD").WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("read the commit of %s: %w", o.Dir, err)
	}
	changes, err := cmdexec.Git(o.Dir, "status", "--porcelain", "--untracked-files=no").WithContext(ctx).Output()
	if err != nil {
		return fmt.Errorf("read the changes of %s: %w", o.Dir, err)
	}
	if head != o.Commit || changes != "" {
		return ErrNotReady
	}
	return nil
}
