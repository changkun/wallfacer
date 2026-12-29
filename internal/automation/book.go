// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package automation remembers what a workspace has done by itself, so that nothing is done
// twice: not after a restart, and not after the person has deleted what was made.
package automation

import (
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/store"
)

// A Book is the memory of one workspace.
type Book struct{ kept jsonfile.Kept[pages] }

// pages is what the file has.
type pages struct {
	// Taken has when a task was made for an issue or an error, by [NameOf] it.
	Taken map[string]time.Time `json:"taken,omitempty"`
	// Waited is when the person was told that there are more errors than tasks for them.
	Waited time.Time `json:"waited,omitzero"`
	// Attempts has the last release of each folder that was tried without a person, and
	// Released the versions that were made so, the newest last.
	Attempts map[string]Attempt  `json:"attempts,omitempty"`
	Released map[string][]string `json:"released,omitempty"`
}

// Open returns the book of the workspace whose data is in the folder data.
func Open(data string) *Book {
	return &Book{kept: jsonfile.Kept[pages]{Path: filepath.Join(data, "automation.json")}}
}

// NameOf names what a task is for. A tracker takes capital letters in the name of a repository
// for small ones, but the ID of an error can differ in them alone.
func NameOf(about store.About) string {
	name := strings.Join([]string{string(about.Kind), string(about.KeptIn()), about.Source, about.ID}, " ")
	if about.Kind == store.AboutIssue {
		return strings.ToLower(name)
	}
	return name
}

// Taken returns when a task was made for an issue or an error by itself, by [NameOf] it. The
// caller does not change it.
func (b *Book) Taken() (map[string]time.Time, error) {
	p, err := b.kept.View()
	return p.Taken, err
}

// Take notes that a task was made for this.
func (b *Book) Take(about store.About, now time.Time) error {
	return b.kept.Change(func(p pages) (pages, error) {
		p.Taken = with(p.Taken, NameOf(about), now)
		return p, nil
	})
}

// TakenSince returns for how many of a kind a task was made after a time.
func (b *Book) TakenSince(kind store.AboutKind, since time.Time) (int, error) {
	p, err := b.kept.View()
	n := 0
	for name, at := range p.Taken {
		if strings.HasPrefix(name, string(kind)+" ") && at.After(since) {
			n++
		}
	}
	return n, err
}

// Waits notes that the person is told that errors wait, and reports whether they were not told
// after since.
func (b *Book) Waits(since, now time.Time) (tell bool, err error) {
	p, err := b.kept.View()
	if err != nil || p.Waited.After(since) {
		return false, err
	}
	return true, b.kept.Change(func(p pages) (pages, error) {
		p.Waited = now
		return p, nil
	})
}
