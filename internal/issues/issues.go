// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package issues is what a task needs of a place where people keep what there is to do,
// such as GitHub: the issues that are open there, and the text of one as the prompt of a
// task. Each place has a package of its own that is a [Tracker].
package issues

import (
	"context"
	"errors"
	"strings"
	"time"
)

// A Tracker is a place with issues, as one person sees it. Its errors are one of the kinds
// below where one fits, so that whoever asks need not know the tracker.
type Tracker interface {
	// Open returns the open issues of a source, those that changed last first. There can
	// be more than it returns.
	Open(ctx context.Context, source string) ([]Issue, error)
	// At returns the issue whose page is at an address. ok is false for an address of
	// another place.
	At(address string) (ref Ref, ok bool)
	// Read returns what people have written in an issue, open or not.
	Read(ctx context.Context, ref Ref) (Text, error)
	// HasLabel reports whether issues of one of the sources can have a label with this name.
	// Capital and small letters are the same.
	HasLabel(ctx context.Context, label string, sources ...string) (bool, error)
	// Labelled returns the open issues of a source that have a label, like Open.
	Labelled(ctx context.Context, source, label string) ([]Issue, error)
	// ReadLabelled returns what Read does, with who has set a label on the issue.
	ReadLabelled(ctx context.Context, ref Ref, label string) (Asked, error)
}

// A Closer is a tracker that has to be told that the work on an issue is done. One that
// reads it in the commits, such as GitHub, is none.
type Closer interface {
	// Close sets an issue to done. It leaves one alone that is closed already, so it can be
	// asked again when it is not known whether it was heard.
	Close(ctx context.Context, ref Ref) error
}

// The kinds of errors that every tracker has.
var (
	ErrNotConnected = errors.New("issues: the tracker is not connected")
	ErrEnded        = errors.New("issues: the tracker no longer accepts the connection")
	ErrForbidden    = errors.New("issues: the connection may not do this")
	ErrNotFound     = errors.New("issues: there is no such source or issue")
	ErrLimited      = errors.New("issues: the tracker takes no more requests for now")
	ErrRefused      = errors.New("issues: the tracker has understood this and does not do it")
)

// A Ref names one issue for its tracker.
type Ref struct {
	// Source is where the issue is listed: a repository on GitHub, as "owner/name".
	Source string
	// ID is what people call the issue there, such as "12".
	ID string
}

// String returns what people call the issue where there are others of other sources. A name
// such as ENG-123 has its source in it.
func (r Ref) String() string {
	if strings.HasPrefix(r.ID, r.Source+"-") {
		return r.ID
	}
	return "#" + r.ID + " of " + r.Source
}

// An Issue is one as a list shows it.
type Issue struct {
	Ref
	Title     string
	URL       string // of its page
	Author    string
	Mine      bool  // the person who asks is to do it
	Assigned  bool  // somebody is
	Formerly  []Ref // what it was called before it was moved
	UpdatedAt time.Time
}

// A Text is what people have written in an issue.
type Text struct {
	Ref
	Title string
	URL   string
	// Posts are the text of the issue, and then the newest comments, oldest first.
	Posts []Post
	// Earlier is how many comments there are before those.
	Earlier int
}

// A Post is what one person has written.
type Post struct {
	Author string
	Text   string
	// Known reports that the author belongs to the repository. Everybody can write in the
	// issues of a public one.
	Known bool
	// At is when it was written, or changed last.
	At time.Time
	// Outsider reports that the author has no part in what is decided there.
	Outsider bool
}
