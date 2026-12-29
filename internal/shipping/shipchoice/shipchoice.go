// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package shipchoice is what a person or an organization chooses about how work gets
// to its users.
package shipchoice

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"latere.ai/x/wallfacer/internal/failure"
)

// Land is the way in which accepted work gets onto its branch.
//
//ts:export ShippingLand
type Land string

// The ways to land.
const (
	LandHere Land = "here" // the branch on this computer
	LandPush Land = "push" // a push to the branch on the remote
	LandPull Land = "pull" // a pull request that somebody merges
	// LandPullAuto is a pull request that is merged as soon as the rules of its
	// repository are met, through the merge queue where there is one.
	LandPullAuto Land = "pull_auto"
)

// ByPull reports whether the host merges the work, and not Wallfacer.
func (l Land) ByPull() bool { return l == LandPull || l == LandPullAuto }

// Release is what makes a release of the work that is on the branch.
//
//ts:export ShippingWhen
type Release string

// What makes a release.
const (
	ReleaseNone    Release = "none"
	ReleaseLanding Release = "landing" // the host deploys each commit of the branch
	ReleaseTag     Release = "tag"
)

// VersionWord is the word of a release command that stands for the version.
const VersionWord = "{version}"

// Shipping is how the work in a repository gets to its users.
//
//ts:export
type Shipping struct {
	Land    Land    `json:"land"`
	Release Release `json:"release"`
	// Command makes the release in place of Wallfacer, and is empty where a plain
	// tag is enough. It contains VersionWord.
	Command string `json:"command"`
}

// The reasons why a choice is not taken.
var (
	ErrLand           = errors.New("this is no way to land")
	ErrRelease        = errors.New("this is no way to release")
	ErrReleaseCommand = errors.New("the release command does not say where the version goes")
	ErrHidden         = errors.New("a command has a character that cannot be seen")
)

// Tidy returns s without the space around its command and without a command that is
// never used. It fails when s is none that can be followed.
func (s Shipping) Tidy() (Shipping, error) {
	s.Command = strings.TrimSpace(s.Command)
	if s.Release != ReleaseTag {
		s.Command = ""
	}
	switch {
	case !slices.Contains([]Land{LandHere, LandPush, LandPull, LandPullAuto}, s.Land):
		return s, fmt.Errorf("%w: %q", ErrLand, s.Land)
	case !slices.Contains([]Release{ReleaseNone, ReleaseLanding, ReleaseTag}, s.Release):
		return s, fmt.Errorf("%w: %q", ErrRelease, s.Release)
	case s.Command != "" && !strings.Contains(s.Command, VersionWord):
		return s, ErrReleaseCommand
	}
	return s, nil
}

// An OfOrganization is how an organization ships. It is proposed to its members, and
// changes no workspace before one of them takes it.
//
//ts:export OrganizationShipping
type OfOrganization struct {
	Shipping *Suggested `json:"shipping"` // null while no owner has said it
}

// Suggested is what somebody proposes to others.
//
//ts:export SuggestedShipping
type Suggested struct {
	Shipping
	// Check is a command that has to pass before work lands, or empty. Whoever takes the
	// proposal has it as a hook.
	Check string `json:"check"`
}

// Proposal returns s as somebody may propose it to others. They decide after reading
// it, and its commands then run with their rights, so it fails when s has a character
// that does not show or that changes the order of those around it.
func (s Suggested) Proposal() (Suggested, error) {
	var err error
	s.Check = strings.TrimSpace(s.Check)
	s.Shipping, err = s.Tidy()
	if err == nil && strings.ContainsFunc(s.Check+s.Command, func(r rune) bool { return !unicode.IsPrint(r) }) {
		err = ErrHidden
	}
	return s, err
}

// Over returns what a workspace with the choices chosen has once it takes s, which
// somebody proposed. A command that s leaves out says nothing, so the one of the
// workspace stays.
func (s Shipping) Over(chosen Shipping) Shipping {
	if s.Release == ReleaseTag {
		s.Command = cmp.Or(s.Command, chosen.Command)
	}
	return s
}

var (
	failChoice = failure.New(http.StatusUnprocessableEntity, "shipping_choice_invalid",
		"Choose one of the options from the list.")
	failCommand = failure.New(http.StatusUnprocessableEntity, "shipping_command_without_version",
		"The release command needs {version}.")
	failHidden = failure.New(http.StatusUnprocessableEntity, "shipping_command_hidden",
		"The command contains an invisible character. Type it again.")
)

// Failure returns how to answer a request with choices that were refused here, and false
// when err is about something else.
func Failure(err error) (failure.Failure, bool) {
	switch {
	case errors.Is(err, ErrLand), errors.Is(err, ErrRelease):
		return failChoice, true
	case errors.Is(err, ErrReleaseCommand):
		return failCommand, true
	case errors.Is(err, ErrHidden):
		return failHidden, true
	}
	return failure.Failure{}, false
}
