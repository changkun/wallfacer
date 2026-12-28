// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Principal identifies the caller of a store operation for org-scoped
// reads. Defined here (not imported from internal/auth) so the store
// stays domain-layer and never depends on the HTTP or JWT packages.
// Handlers translate the resolved auth.Identity to *store.Principal at the request
// boundary.

package store

import (
	"context"
	"slices"
)

// Principal is the minimal identity surface the store needs to filter
// records. A zero value (empty Sub and empty OrgID) represents an
// anonymous caller; TasksForPrincipal treats it identically to nil.
type Principal struct {
	Sub   string // JWT claims.Sub — used for attribution, not filtering
	OrgID string // JWT claims.OrgID — used for tenant isolation
}

// TasksForPrincipal returns the tasks visible to the given principal.
//
//	┌─────────────────────────────┬───────────────────────────────────────────┐
//	│ Task                        │ Who sees it, apart from anonymous callers │
//	├─────────────────────────────┼───────────────────────────────────────────┤
//	│ CreatedBy=""  OrgID=""      │ whoever works for no organization         │
//	│ CreatedBy=U   OrgID=""      │ U, while they work for no organization    │
//	│ CreatedBy=*   OrgID=X       │ whoever works for X                       │
//	└─────────────────────────────┴───────────────────────────────────────────┘
//
// A task of the first kind was made while nobody was signed in. The person sees
// it after signing in, so that they do not lose their history. An anonymous
// caller, p == nil, is the owner of the computer and sees all tasks.
//
// Sort order matches ListTasks: position then creation time. The
// includeArchived flag behaves identically to ListTasks.
func (s *Store) TasksForPrincipal(_ context.Context, p *Principal, includeArchived bool) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tasksForPrincipal(p, includeArchived)
}

// CountForPrincipal returns how many tasks TasksForPrincipal has with one of the statuses,
// without the archived ones. It looks at no task with another status, so it costs little in a
// store with a long history.
func (s *Store) CountForPrincipal(p *Principal, statuses ...TaskStatus) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, status := range statuses {
		for id := range s.tasksByStatus[status] {
			if t := s.tasks[id]; t != nil && !t.Archived && p.Sees(t) {
				count++
			}
		}
	}
	return count
}

// tasksForPrincipal is TasksForPrincipal for a caller that holds s.mu.
func (s *Store) tasksForPrincipal(p *Principal, includeArchived bool) []Task {
	tasks := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if t == nil {
			continue
		}
		if !includeArchived && t.Archived {
			continue
		}
		if !p.Sees(t) {
			continue
		}
		tasks = append(tasks, cloneTask(t))
	}
	slices.SortFunc(tasks, cmpTaskPositionCreatedAt)
	return tasks
}

// Sees reports whether t is visible to p, by the table above TasksForPrincipal.
func (p *Principal) Sees(t *Task) bool {
	if p == nil {
		// Local mode / anonymous call: no filtering.
		return true
	}
	if p.OrgID != "" {
		// Org view: strictly the active org. Personal tasks and
		// those without an owner stay hidden so the org workspace
		// doesn't leak in a user's private items from elsewhere.
		return t.OrgID == p.OrgID
	}
	// Personal view (p.OrgID == ""): caller's own personal tasks and
	// those without an owner, which were made without a sign-in. Other users' personal and any org-scoped task hidden.
	if t.OrgID != "" {
		return false
	}
	return t.CreatedBy == "" || t.CreatedBy == p.Sub
}
