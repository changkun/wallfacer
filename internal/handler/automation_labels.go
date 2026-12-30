// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/store"
)

// An issue becomes a task by itself when it has the label that the person has named. Everybody
// can write in the issues of a public repository, so it counts who has set the label, and what
// was there when they did, see [issues.Asked].

var (
	failLabelMissing = newFailure(http.StatusUnprocessableEntity, "issue_label_missing", "Enter a label first.")
	failLabelUnknown = newFailure(http.StatusUnprocessableEntity, "issue_label_unknown",
		"No repository or team of this workspace has this label.")
)

// mostFromIssues is how many tasks that were made of issues can be open in a workspace. A label
// that a hundred issues have would fill the backlog, and start a hundred agents one after the other.
const mostFromIssues = 20

// labelOfIssues returns the label whose issues become tasks, and "" while none do.
func (b *Board) labelOfIssues() string {
	if !b.takesIssues.Load() || !b.lets("issues") {
		return ""
	}
	return value(b.issueLabel.Load())
}

// checkIssues returns what a request wants of the issues, as it is stored. Without a label no
// issue becomes a task.
func (b *Board) checkIssues(ctx context.Context, on *bool, label *string) (*bool, *string, *refusal) {
	now := b.issueLabel.Load()
	if label != nil {
		label = new(strings.TrimSpace(*label))
		now = label
	}
	switch {
	case value(on) && value(now) == "":
		return nil, nil, &refusal{failure: failLabelMissing}
	case label != nil && *label == "":
		return new(false), label, nil
	case label != nil:
		return on, label, b.checkLabel(ctx, *label)
	}
	return on, nil, nil
}

// checkLabel refuses a label that no place of the workspace has: it would wait for ever.
func (b *Board) checkLabel(ctx context.Context, label string) *refusal {
	ctx, done := context.WithTimeout(ctx, longestAsk)
	defer done()
	refused := &refusal{failure: failLabelUnknown}
	for _, place := range b.issuePlaces() {
		has := false
		sources, err := place.sources(ctx)
		if err == nil && len(sources) > 0 {
			has, err = place.HasLabel(ctx, label, sources...)
		}
		switch {
		case has:
			return nil
		case err != nil && !errors.Is(err, issues.ErrNotConnected):
			refused = &refusal{failure: place.failure(err), cause: err}
		}
	}
	return refused
}

func (b *Board) startLabelWatcher(ctx context.Context) {
	b.startWatcher(ctx, "issue-labels", watcher.Config{Interval: constants.LabelInterval, Init: b.tasksFromIssues, Action: b.tasksFromIssues})
}

// tasksFromIssues makes a task of each open issue with the label, once. The workspaces look one
// after the other, because two can have the same repository.
func (b *Board) tasksFromIssues(ctx context.Context) {
	label := b.labelOfIssues()
	if label == "" || b.breakers["issues"].isOpen() {
		return
	}
	b.takingIssues.Lock()
	defer b.takingIssues.Unlock()
	answers := askForIssues(ctx, b.issuePlaces(), func(ctx context.Context, place issuePlace, source string) ([]issues.Issue, error) {
		return place.Labelled(ctx, source, label)
	})
	var refused *refusal
	for _, a := range answers {
		why := b.takeIssues(ctx, a, label)
		if why != nil && !errors.Is(why.cause, issues.ErrNotConnected) {
			refused = why
			logger.Handler.WarnContext(ctx, "the issues with a label do not become tasks", "workspace", b.id, "source", a.source, "error", why.cause)
		}
	}
	if refused != nil {
		b.breakers["issues"].recordFailure(refused.failure.Message())
		return
	}
	b.breakers["issues"].recordSuccess()
}

// takeIssues makes the tasks for the issues of one source, as many as there is room for. The
// issue that changed last is made last, so it comes first in the backlog as in the list of the
// tracker.
func (b *Board) takeIssues(ctx context.Context, a openIssues, label string) *refusal {
	if a.err != nil {
		return &refusal{failure: a.at.failure(a.err), cause: a.err}
	}
	had, err := b.everTaken(ctx)
	if err != nil {
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
	room, err := b.roomForIssues(ctx)
	if err != nil {
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
	for _, issue := range slices.Backward(a.issues) {
		if room <= 0 {
			return nil // the next look goes on when some are done
		}
		at, left := b.unvouched[issue.Ref]
		if !b.isForUs(issue) || a.at.isIn(had, issue) || left && at.Equal(issue.UpdatedAt) {
			continue
		}
		asked, err := a.at.ReadLabelled(ctx, issue.Ref, label)
		if err != nil {
			return &refusal{failure: a.at.failure(err), cause: err}
		}
		text, ok := asked.Vouched()
		if !ok {
			b.unvouched[issue.Ref] = issue.UpdatedAt
			continue
		}
		about := a.at.about(text)
		about.Closes = true
		if refused := b.takeByItself(ctx, store.TriggerIssue, &about, issues.Prompt(text), time.Now()); refused != nil {
			return refused
		}
		b.incAutoimplementAction("issues", "created")
		room--
	}
	return nil
}

// roomForIssues returns how many more tasks may be made of issues. Those that the person has made
// of an issue do not count.
func (b *Board) roomForIssues(ctx context.Context) (int, error) {
	taken, err := b.book.Taken()
	if err != nil {
		return 0, err
	}
	room := mostFromIssues
	for _, t := range b.store.ListTasks(ctx, false) {
		if t.About == nil || t.About.Kind != store.AboutIssue || t.Status.IsFinished() {
			continue
		}
		if _, byItself := taken[automation.NameOf(*t.About)]; byItself {
			room--
		}
	}
	return room, nil
}

// isForUs reports whether nobody else is to do an issue. On a board that a team shares each
// computer looks for itself, so there it has to be somebody's.
func (b *Board) isForUs(issue issues.Issue) bool {
	return issue.Mine || !issue.Assigned && b.desk.Load() == nil
}

// isIn reports whether an issue is among what had a task, also under a name that it had before.
func (p issuePlace) isIn(had map[string]bool, issue issues.Issue) bool {
	return slices.ContainsFunc(append(issue.Formerly, issue.Ref), func(ref issues.Ref) bool {
		return had[automation.NameOf(store.About{Kind: store.AboutIssue, Tracker: p.name, Source: ref.Source, ID: ref.ID})]
	})
}

// everTaken returns what there was ever a task for, by [automation.NameOf] it: in all
// workspaces that are open, and also when the task was cancelled or deleted. The person does not
// want another then.
func (b *Board) everTaken(ctx context.Context) (map[string]bool, error) {
	had := map[string]bool{}
	for _, open := range b.workspace.Opened() {
		for _, t := range open.Store.ListTasks(ctx, true) {
			if t.About != nil {
				had[automation.NameOf(*t.About)] = true
			}
		}
		// Another workspace writes its book as a whole, so it can be read beside it.
		taken, err := automation.Open(open.ScopedDataDir).Taken()
		if err != nil {
			return nil, err
		}
		for name := range taken {
			had[name] = true
		}
	}
	return had, nil
}
