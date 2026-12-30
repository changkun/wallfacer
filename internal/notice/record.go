// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
)

const (
	// recordHolds is how many notices are kept. Nobody reads further back.
	recordHolds = 50
	// recordFor is how long each of them is.
	recordFor = 14 * 24 * time.Hour
)

// A Record keeps the last notices in a file, so that the person finds one that has gone from
// the screen, also after the server was started again.
type Record struct {
	file jsonfile.Kept[recorded]
}

type recorded struct {
	Notices []Notice `json:"notices"` // the oldest first
}

// NewRecord returns the record in the file at path, which need not be there yet.
func NewRecord(path string) *Record {
	return &Record{file: jsonfile.Kept[recorded]{Path: path}}
}

// List returns what is kept, the newest first.
func (r *Record) List() ([]Notice, error) {
	all, err := r.file.View()
	if err != nil {
		return nil, err
	}
	fresh := stillFresh(all.Notices, time.Now())
	slices.Reverse(fresh)
	return fresh, nil
}

// Forget drops the notices about a workspace, whose pages are gone.
func (r *Record) Forget(workspace string) error {
	return r.file.Change(func(all recorded) (recorded, error) {
		return recorded{slices.DeleteFunc(slices.Clone(all.Notices), func(n Notice) bool { return n.Workspace == workspace })}, nil
	})
}

// add keeps a notice. That it could not be is no reason not to tell the person.
func (r *Record) add(n Notice) {
	if err := r.file.Change(func(all recorded) (recorded, error) {
		kept := append(stillFresh(all.Notices, n.At), n)
		return recorded{kept[max(0, len(kept)-recordHolds):]}, nil
	}); err != nil {
		logger.Main.Warn("notice: what the person was told is not kept", "error", err)
	}
}

func stillFresh(all []Notice, now time.Time) []Notice {
	return slices.DeleteFunc(slices.Clone(all), func(n Notice) bool { return now.Sub(n.At) >= recordFor })
}
