// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrBadCursor is returned for a cursor that no page of archived tasks ended
// with.
var ErrBadCursor = errors.New("not a cursor of the archived tasks")

// ArchiveQuery selects a page of the archived tasks.
type ArchiveQuery struct {
	Principal *Principal // whose tasks; nil for all
	Project   *string    // whose tasks; nil for those of every project
	Text      string     // what the tasks have to have, as for SearchTasks; empty for all
	Before    string     // Next of the page before; empty for the first
	Limit     int
}

// ArchivePage is a part of the archived tasks, the last changed first. A task
// changes when it is archived and rarely afterwards.
type ArchivePage struct {
	Tasks []Task
	Next  string // cursor of the following page; empty on the last
	Total int    // number of archived tasks that match, on all pages
}

// ArchivedTasks returns a page of the archived tasks. A cursor names a place in
// the order and not a task, so it stays good when tasks leave the archive.
func (s *Store) ArchivedTasks(_ context.Context, q ArchiveQuery) (ArchivePage, error) {
	after, err := parseArchivePlace(q.Before)
	if err != nil {
		return ArchivePage{}, err
	}
	filter := parseTaskFilter(q.Text)

	s.mu.RLock()
	defer s.mu.RUnlock()
	var matching []*Task
	for id, t := range s.tasks {
		if !t.Archived || t.IsPart() || !q.Principal.Sees(t) || q.Project != nil && t.Project != *q.Project {
			continue
		}
		if _, _, ok := filter.match(t, s.searchIndex[id]); !ok {
			continue
		}
		matching = append(matching, t)
	}
	slices.SortFunc(matching, func(a, b *Task) int { return placeInArchive(a).compare(placeInArchive(b)) })

	page := ArchivePage{Tasks: []Task{}, Total: len(matching)}
	if q.Before != "" {
		i, found := slices.BinarySearchFunc(matching, after, func(t *Task, at archivePlace) int {
			return placeInArchive(t).compare(at)
		})
		if found {
			i++
		}
		matching = matching[i:]
	}
	if limit := max(q.Limit, 1); len(matching) > limit {
		matching = matching[:limit]
		page.Next = placeInArchive(matching[limit-1]).String()
	}
	for _, t := range matching {
		page.Tasks = append(page.Tasks, cloneTask(t))
	}
	return page, nil
}

// archivePlace is where a task stands in the archive.
type archivePlace struct {
	changed int64 // nanoseconds
	id      uuid.UUID
}

func placeInArchive(t *Task) archivePlace { return archivePlace{t.UpdatedAt.UnixNano(), t.ID} }

func (p archivePlace) compare(q archivePlace) int {
	if p.changed != q.changed {
		if p.changed > q.changed {
			return -1
		}
		return 1
	}
	return strings.Compare(p.id.String(), q.id.String())
}

func (p archivePlace) String() string { return fmt.Sprintf("%d_%s", p.changed, p.id) }

func parseArchivePlace(cursor string) (archivePlace, error) {
	if cursor == "" {
		return archivePlace{}, nil
	}
	changed, id, _ := strings.Cut(cursor, "_")
	at, err := strconv.ParseInt(changed, 10, 64)
	if err != nil {
		return archivePlace{}, ErrBadCursor
	}
	task, err := uuid.Parse(id)
	if err != nil {
		return archivePlace{}, ErrBadCursor
	}
	return archivePlace{at, task}, nil
}

// TaskRecord is a task together with when it was deleted, if it was.
type TaskRecord struct {
	Task
	DeletedAt *time.Time // nil unless deleted
}

// FindTask returns a task that p may see, whether it is live, archived or
// deleted, and false when there is none.
func (s *Store) FindTask(_ context.Context, p *Principal, id uuid.UUID) (TaskRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, live := s.tasks[id]
	if !live {
		t = s.deleted[id]
	}
	if t == nil || !p.Sees(t) {
		return TaskRecord{}, false
	}
	rec := TaskRecord{Task: deepCloneTask(t)}
	if !live {
		rec.DeletedAt = s.deletedAt(t)
	}
	return rec, true
}

// shortID is how many characters of an ID the agents and the links in a text name a task by.
const shortID = 8

// IsShortID reports whether a name of a task is the beginning of its ID, see [Store.FindShortID].
func IsShortID(named string) bool { return len(named) == shortID }

// FindShortID returns the task that p may see whose ID begins with these 8 characters. It is
// false when there is none, or several, and a deleted task is not found by it.
func (s *Store) FindShortID(_ context.Context, p *Principal, short string) (TaskRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var found *Task
	for id, t := range s.tasks {
		if !IsShortID(short) || !strings.HasPrefix(id.String(), short) || !p.Sees(t) {
			continue
		}
		if found != nil {
			return TaskRecord{}, false
		}
		found = t
	}
	if found == nil {
		return TaskRecord{}, false
	}
	return TaskRecord{Task: deepCloneTask(found)}, true
}

// DeletedTasks returns the deleted tasks that p may see and that can still be
// restored, the last deleted first.
func (s *Store) DeletedTasks(_ context.Context, p *Principal) []TaskRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]TaskRecord, 0, len(s.deleted))
	for _, t := range s.deleted {
		if p.Sees(t) && !t.IsPart() {
			out = append(out, TaskRecord{Task: deepCloneTask(t), DeletedAt: s.deletedAt(t)})
		}
	}
	slices.SortFunc(out, func(a, b TaskRecord) int {
		return b.DeletedAt.Compare(*a.DeletedAt)
	})
	return out
}

// deletedAt returns when a deleted task was deleted. A task stays deleted when
// the mark that says so cannot be read; its last change stands in then.
func (s *Store) deletedAt(t *Task) *time.Time {
	tomb, err := s.readTombstone(t.ID)
	if err != nil || tomb.DeletedAt.IsZero() {
		at := t.UpdatedAt
		return &at
	}
	return &tomb.DeletedAt
}
