// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"slices"
	"sync"
	"time"
)

// Origins remembers which repository a folder is checked out from, for those who ask every
// second: git is started for each question.
type Origins struct {
	ask func(folder string) string

	mu    sync.Mutex
	known map[string]origin
}

// NewOrigins returns one that knows none yet. ask returns the [RepoKey] of a folder.
func NewOrigins(ask func(folder string) string) *Origins {
	return &Origins{ask: ask, known: map[string]origin{}}
}

type origin struct {
	repository string
	asked      time.Time
}

// originCounts is how long an answer does. A folder seldom gets another remote.
const originCounts = 10 * time.Minute

// Of returns the [RepoKey] of a folder, as of the last minutes.
func (o *Origins) Of(folder string) string {
	o.mu.Lock()
	known, ok := o.known[folder]
	o.mu.Unlock()
	if ok && time.Since(known.asked) < originCounts {
		return known.repository
	}
	known = origin{o.ask(folder), time.Now()}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.known[folder] = known
	return known.repository
}

// OfAll returns the repositories of all folders, or none when one of them has no address at
// a host: nobody can be asked then who may read it.
func (o *Origins) OfAll(folders []string) []string {
	repositories := []string{}
	for _, folder := range folders {
		repository := o.Of(folder)
		if repository == "" {
			return []string{}
		}
		repositories = append(repositories, repository)
	}
	slices.Sort(repositories)
	return slices.Compact(repositories)
}
