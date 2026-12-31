// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package automation

import (
	"maps"
	"slices"
	"time"
)

// An Attempt is the last release of a repository that was to be made without a person.
type Attempt struct {
	Commit  string    `json:"commit"`
	Version string    `json:"version"`
	At      time.Time `json:"at"`
	// Ended is false while it is being made, and after the server stopped in the middle.
	Ended bool `json:"ended,omitzero"`
	// Failed says to the person why there is no release, and is empty otherwise.
	Failed string `json:"failed,omitempty"`
	// Held is true when it has not begun, because it waits for an answer of the person.
	Held bool `json:"held,omitzero"`
}

// IsOpen reports whether nothing is known of how the attempt has ended.
func (a Attempt) IsOpen() bool { return a.Commit != "" && !a.Ended }

// HasFailedAt reports whether a release of the commit was tried in vain. Whatever kept it from
// being made is for the person, and the next commit can have solved it.
func (a Attempt) HasFailedAt(commit string) bool {
	return a.Commit == commit && a.Failed != "" && !a.Held
}

// mostMade is how many releases of a repository are known as made without a person.
const mostMade = 100

// Attempt returns the last one in the repository of a folder, and the zero one without any.
func (b *Book) Attempt(folder string) (Attempt, error) {
	p, err := b.kept.View()
	return p.Attempts[folder], err
}

// Released returns the versions of a repository that were made without a person.
func (b *Book) Released(folder string) ([]string, error) {
	p, err := b.kept.View()
	return p.Released[folder], err
}

// Try notes an attempt. It is noted before the release begins, because one that is interrupted
// can have done anything, and is not made again without a person.
func (b *Book) Try(folder string, a Attempt) error {
	return b.kept.Change(func(p pages) (pages, error) {
		p.Attempts = with(p.Attempts, folder, a)
		return p, nil
	})
}

// Made notes that the last attempt has made the release.
func (b *Book) Made(folder string) error {
	return b.kept.Change(func(p pages) (pages, error) {
		a := p.Attempts[folder]
		a.Ended = true
		made := append(slices.Clone(p.Released[folder]), a.Version)
		p.Attempts, p.Released = with(p.Attempts, folder, a), with(p.Released, folder, made[max(len(made)-mostMade, 0):])
		return p, nil
	})
}

// Fail notes why the last attempt has made no release.
func (b *Book) Fail(folder, reason string) error {
	return b.kept.Change(func(p pages) (pages, error) {
		a := p.Attempts[folder]
		a.Ended, a.Failed = true, reason
		p.Attempts = with(p.Attempts, folder, a)
		return p, nil
	})
}

// Forget removes the last attempt: nothing was done, or somebody has made the release.
func (b *Book) Forget(folder string) error {
	return b.kept.Change(func(p pages) (pages, error) {
		p.Attempts = maps.Clone(p.Attempts)
		delete(p.Attempts, folder)
		return p, nil
	})
}

// with returns all with one value set, and leaves all as it is.
func with[K comparable, V any](all map[K]V, name K, value V) map[K]V {
	all = maps.Clone(all)
	if all == nil {
		all = map[K]V{}
	}
	all[name] = value
	return all
}

// without returns a map without an entry, and leaves the one that others may read as it is.
func without[K comparable, V any](all map[K]V, name K) map[K]V {
	all = maps.Clone(all)
	delete(all, name)
	return all
}
