// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package automation remembers what a workspace has done by itself, so that nothing is done
// twice: not after a restart, and not after the person has deleted what was made. It has the
// events that wait until somebody has decided about them, too.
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
	// Taken has when a task was made for an issue or an error, by [NameOf] it, Ignored when the
	// person wanted none, and Events what they have to decide about.
	Taken   map[string]time.Time `json:"taken,omitempty"`
	Ignored map[string]time.Time `json:"ignored,omitempty"`
	Events  map[string]Event     `json:"events,omitempty"`
	// Read has when agents have read an event of a kind, in the last day.
	Read map[store.AboutKind][]time.Time `json:"read,omitempty"`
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

// Taken returns when a task was made for an event, by [NameOf] it. The caller does not change
// it.
func (b *Book) Taken() (map[string]time.Time, error) {
	p, err := b.kept.View()
	return p.Taken, err
}
