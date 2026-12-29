// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Principal identifies the caller of a store operation for org-scoped
// reads. Defined here (not imported from internal/auth) so the store
// stays domain-layer and never depends on the HTTP or JWT packages.
// Handlers translate the resolved auth.Identity to *store.Principal at the request
// boundary.

package store

import "context"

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
// includeArchived flag behaves identically to ListTasks, and their parts are left out too.
func (s *Store) TasksForPrincipal(_ context.Context, p *Principal, includeArchived bool) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tasksForPrincipal(p, includeArchived)
}

// OpenCount is how many tasks are at work, and how many wait for their person.
type OpenCount struct{ AtWork, Waiting int }

// CountForPrincipal counts the open tasks of TasksForPrincipal without the archived ones. A task
// whose parts go on is at work. It looks at no task that has ended or has not begun, so it costs
// little in a store with a long history.
func (s *Store) CountForPrincipal(p *Principal) (count OpenCount) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, status := range []TaskStatus{TaskStatusInProgress, TaskStatusCommitting, TaskStatusWaiting, TaskStatusFailed} {
		for id := range s.tasksByStatus[status] {
			t := s.tasks[id]
			switch {
			case t == nil || t.Archived || t.IsPart() || !p.Sees(t):
			case t.Status == TaskStatusInProgress || t.Status == TaskStatusCommitting || t.WaitsForParts():
				count.AtWork++
			default:
				count.Waiting++
			}
		}
	}
	return count
}

// tasksForPrincipal is TasksForPrincipal for a caller that holds s.mu.
func (s *Store) tasksForPrincipal(p *Principal, includeArchived bool) []Task {
	return s.listLocked(func(t *Task) bool { return (includeArchived || !t.Archived) && !t.IsPart() && p.Sees(t) })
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
