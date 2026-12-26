// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package shipchoice is what a person or an organization chooses about how work gets
// to its users.
package shipchoice

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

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

// ByPull reports whether the host merges the work, and not wallfacer.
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
	Land Land `json:"land"`
	// Check is a command that has to pass before work lands, or empty.
	Check   string  `json:"check"`
	Release Release `json:"release"`
	// Command makes the release in place of wallfacer, and is empty where a plain
	// tag is enough. It contains VersionWord.
	Command string `json:"command"`
}

// The reasons why a choice is not taken.
var (
	ErrLand           = errors.New("this is no way to land")
	ErrRelease        = errors.New("this is no way to release")
	ErrReleaseCommand = errors.New("the release command does not say where the version goes")
)

// Tidy returns s without the space around its commands and without a command that is
// never used. It fails when s is none that can be followed.
func (s Shipping) Tidy() (Shipping, error) {
	s.Check, s.Command = strings.TrimSpace(s.Check), strings.TrimSpace(s.Command)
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

var (
	failChoice = failure.New(http.StatusUnprocessableEntity, "shipping_choice_invalid",
		"There is no such way to land or to release. Choose one of those that are offered.")
	failCommand = failure.New(http.StatusUnprocessableEntity, "shipping_command_without_version",
		"The command for a release needs {version} where the version goes.")
)

// Failure returns how to answer a request with choices that Tidy refused, and false
// when err is about something else.
func Failure(err error) (failure.Failure, bool) {
	switch {
	case errors.Is(err, ErrLand), errors.Is(err, ErrRelease):
		return failChoice, true
	case errors.Is(err, ErrReleaseCommand):
		return failCommand, true
	}
	return failure.Failure{}, false
}
