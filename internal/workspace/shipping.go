// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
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
	ErrFolderNotOf    = errors.New("the folder is not in the workspace")
)

// tidy returns s without the space around its commands and without a command
// that is never used.
func (s Shipping) tidy() Shipping {
	s.Check, s.Command = strings.TrimSpace(s.Check), strings.TrimSpace(s.Command)
	if s.Release != ReleaseTag {
		s.Command = ""
	}
	return s
}

func (s Shipping) valid() error {
	switch {
	case !slices.Contains([]Land{LandHere, LandPush, LandPull, LandPullAuto}, s.Land):
		return fmt.Errorf("%w: %q", ErrLand, s.Land)
	case !slices.Contains([]Release{ReleaseNone, ReleaseLanding, ReleaseTag}, s.Release):
		return fmt.Errorf("%w: %q", ErrRelease, s.Release)
	case s.Command != "" && !strings.Contains(s.Command, VersionWord):
		return ErrReleaseCommand
	}
	return nil
}

// ShippingFor returns the choices that count for a folder of the workspace: its
// own, or those of the workspace. Work of a workspace without a choice lands on
// this computer and is not released.
func (w Workspace) ShippingFor(folder string) Shipping {
	s, own := w.ShippingOf[folder]
	if !own {
		s = w.Shipping
	}
	s.Land, s.Release = cmp.Or(s.Land, LandHere), cmp.Or(s.Release, ReleaseNone)
	return s
}

// checkShipping makes the choices ready to be stored. had are the folders of the
// workspace before: the choices of one that has left it go with it.
func (w *Workspace) checkShipping(had []string) error {
	w.Shipping = w.Shipping.tidy()
	if err := w.Shipping.valid(); w.Shipping != (Shipping{}) && err != nil {
		return err
	}
	of := make(map[string]Shipping, len(w.ShippingOf))
	for folder, s := range w.ShippingOf {
		switch {
		case slices.Contains(w.Folders, folder):
			of[folder] = s.tidy()
			if err := of[folder].valid(); err != nil {
				return &FolderError{Path: folder, Err: err}
			}
		case !slices.Contains(had, folder):
			return &FolderError{Path: folder, Err: ErrFolderNotOf}
		}
	}
	w.ShippingOf = of
	return nil
}

// PushByDefault gives the choice to push to all workspaces that have none. It is
// for a setting of the whole server that existed before the choices did.
func (m *Manager) PushByDefault() error {
	return m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		for i := range groups {
			if groups[i].Shipping == (Shipping{}) {
				groups[i].Shipping = Shipping{Land: LandPush, Release: ReleaseNone}
			}
		}
		return groups, nil
	})
}
