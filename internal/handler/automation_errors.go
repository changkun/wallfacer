// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

const (
	// mostFromErrors is how many tasks a workspace makes of errors in errorsDay. An outage has
	// hundreds of errors with one reason.
	mostFromErrors = 10
	errorsDay      = 24 * time.Hour
)

// takesErrors reports whether new errors in production become tasks.
func (b *Board) takesErrors() bool { return b.errorsSince.Load() != nil && b.lets("errors") }

// setErrors has the errors that begin from now on become tasks, or none.
func (b *Board) setErrors(on bool) {
	switch {
	case !on:
		b.errorsSince.Store(nil)
	case b.errorsSince.Load() == nil:
		b.errorsSince.Store(new(time.Now()))
	}
}

// hasErrors reports whether tasks can be made of errors in the workspace. That an address does
// not answer is none: it often ends by itself, and most times the reason is not in the code. On
// a board that a team shares, each computer would make a task of the same error.
func (b *Board) hasErrors(ctx context.Context) bool {
	if b.desk.Load() != nil {
		return false
	}
	states, err := b.production.Last()
	if err != nil {
		logger.Handler.WarnContext(ctx, "it is not known whether there are errors in production", "workspace", b.id, "error", err)
	}
	return slices.ContainsFunc(states, func(s production.State) bool { return s.Source.Kind != production.Address })
}

// tasksFromErrors makes a task of each error that is new, the oldest first, and returns how
// many get none because the workspace has made enough today.
func (b *Board) tasksFromErrors(ctx context.Context, states []production.State) (left int) {
	since, now := b.errorsSince.Load(), time.Now()
	if since == nil || !b.takesErrors() || !b.hasErrors(ctx) || b.breakers["errors"].isOpen() {
		return 0
	}
	waiting, err := b.errorsWithoutTask(ctx, states, *since)
	if err != nil {
		b.errorsFail(ctx, &refusal{failure: failProductionStored, cause: err})
		return 0
	}
	made, err := b.book.TakenSince(store.AboutError, now.Add(-errorsDay))
	if err != nil {
		b.errorsFail(ctx, &refusal{failure: failProductionStored, cause: err})
		return 0
	}
	room := min(max(mostFromErrors-made, 0), len(waiting))
	for _, n := range waiting[:room] {
		if refused := b.taskFromError(ctx, n, now); refused != nil {
			b.errorsFail(ctx, refused)
			return 0
		}
		b.breakers["errors"].recordSuccess()
		b.incAutoimplementAction("errors", "created")
	}
	return len(waiting) - room
}

func (b *Board) errorsFail(ctx context.Context, refused *refusal) {
	logger.Handler.WarnContext(ctx, "no task is made of an error in production", "workspace", b.id, "error", refused.cause)
	b.breakers["errors"].recordFailure(nil, refused.failure.Message())
}

// errorsWithoutTask returns the errors that began after a time and never had a task, the oldest
// first. One whose task was cancelled or deleted had one: the person does not want another.
func (b *Board) errorsWithoutTask(ctx context.Context, states []production.State, since time.Time) ([]production.News, error) {
	had := map[store.About]bool{}
	for _, t := range b.store.ListTasks(ctx, true) {
		if t.About != nil {
			had[store.About{Kind: t.About.Kind, Source: t.About.Source, ID: t.About.ID}] = true
		}
	}
	var without []production.News
	for _, n := range production.NewIn(states) {
		about := store.About{Kind: store.AboutError, Source: n.Source.ID, ID: n.ID}
		if n.Source.Kind == production.Address || !n.First.After(since) || had[about] {
			continue
		}
		taken, err := b.book.Taken(about)
		if err != nil {
			return nil, err
		}
		if !taken {
			without = append(without, n)
		}
	}
	slices.SortStableFunc(without, func(a, b production.News) int { return a.First.Compare(b.First) })
	return without, nil
}

// taskFromError puts a task that repairs an error into the backlog. The task is made before it
// is noted: when the server stops in between, the task is found, and else there would be none.
func (b *Board) taskFromError(ctx context.Context, n production.News, now time.Time) *refusal {
	details, err := b.lookInto(ctx, nil, n.Source.ID, n.ID)
	if err != nil {
		return productionRefusal(err)
	}
	about := &store.About{Kind: store.AboutError, Source: n.Source.ID, ID: n.ID, Title: n.Title}
	if production.IsWebPage(n.URL) {
		about.URL = n.URL
	}
	return b.takeByItself(ctx, store.TriggerError, about, details.Prompt, now)
}

// takeByItself puts a task for an issue or an error into the backlog, which belongs to whom the
// workspace belongs to, and notes that there was one.
func (b *Board) takeByItself(ctx context.Context, by store.Trigger, about *store.About, prompt string, now time.Time) *refusal {
	if refused := checkAbout(about); refused != nil {
		return refused
	}
	ws := b.record()
	if _, err := b.createOne(ctx, by, work.Wait, store.TaskCreateOptions{
		Title: about.Title, Prompt: prompt, About: about, CreatedBy: ws.CreatedBy, OrgID: ws.OrgID,
	}); err != nil {
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
	if err := b.book.Take(*about, now); err != nil {
		return &refusal{failure: failTaskNotSaved, cause: fmt.Errorf("note that there is a task for it: %w", err)}
	}
	return nil
}

// tellErrorsWait tells the person once a day how many errors have no task, and reports whether
// it did.
func (b *Board) tellErrorsWait(ctx context.Context, left int) bool {
	if !b.tellsOfProduction() {
		return false
	}
	now := time.Now()
	tell, err := b.book.Waits(now.Add(-errorsDay), now)
	if err != nil {
		logger.Handler.WarnContext(ctx, "it is not known whether the person knows of the errors that wait", "workspace", b.id, "error", err)
	}
	if tell {
		b.crier(ctx, b.noticeAbout(counted(left, "new error")+" in production", fmt.Sprintf("No tasks were created for them, because the limit is %d a day", mostFromErrors), pathOfProduction))
	}
	return tell
}
