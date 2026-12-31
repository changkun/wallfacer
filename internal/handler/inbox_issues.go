// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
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

// An issue is an event when it has the label that the person has named. Everybody can write in
// the issues of a public repository, so it counts who has set the label, and what was there when
// they did, see [issues.Asked].

// mostFromIssues is how many events of issues wait in a workspace, with the open tasks that came
// from some. A label that a hundred issues have would fill the Inbox and the backlog.
const mostFromIssues = 20

func (b *Board) startLabelWatcher(ctx context.Context) {
	b.startWatcher(ctx, "issue-labels", watcher.Config{Interval: constants.LabelInterval, Init: b.lookForIssues, Action: b.lookForIssues})
}

// readsIssues reports whether the issues of a tracker with a label are events.
func (b *Board) readsIssues() bool {
	now := b.inboxNow()
	return now.GitHub.Takes.Reads() || now.Linear.Takes.Reads()
}

// lookForIssues makes an event of each open issue with the label, once, and takes away those
// that have it no more. The workspaces look one after the other, because two can have the same
// repository.
func (b *Board) lookForIssues(ctx context.Context) {
	if b.breakers["issues"].isOpen() {
		return
	}
	now := b.inboxNow()
	labelOf := func(place issuePlace) string { return now.Of(automation.SourceID(place.name)).Label }
	places := slices.DeleteFunc(b.issuePlaces(), func(place issuePlace) bool {
		return !now.Of(automation.SourceID(place.name)).Takes.Reads() || labelOf(place) == ""
	})
	if len(places) == 0 {
		return
	}
	b.takingIssues.Lock()
	defer b.takingIssues.Unlock()
	answers := askForIssues(ctx, places, func(ctx context.Context, place issuePlace, source string) ([]issues.Issue, error) {
		return place.Labelled(ctx, source, labelOf(place))
	})
	var refused *refusal
	if err := b.dropSources(places, answers); err != nil {
		refused = &refusal{failure: failEventNotSaved, cause: err}
	}
	for _, a := range answers {
		why := b.takeIssues(ctx, a, labelOf(a.at))
		if why != nil && !errors.Is(why.cause, issues.ErrNotConnected) {
			refused = why
			logger.Handler.WarnContext(ctx, "the issues with a label do not come to the Inbox", "workspace", b.id, "source", a.source, "error", why.cause)
		}
	}
	if refused != nil {
		b.breakers["issues"].recordFailure(refused.failure.Message())
		return
	}
	b.breakers["issues"].recordSuccess()
}

// takeIssues makes the events for the issues of one source, as many as there is room for. The
// issue that changed last is the newest event.
func (b *Board) takeIssues(ctx context.Context, a openIssues, label string) *refusal {
	if a.err != nil {
		return &refusal{failure: a.at.failure(a.err), cause: a.err}
	}
	stored := func(err error) *refusal { return &refusal{failure: failEventNotSaved, cause: err} }
	if err := b.dropIssues(a); err != nil {
		return stored(err)
	}
	events, err := b.book.Events()
	if err != nil {
		return stored(err)
	}
	had, err := b.everDecided(ctx)
	if err != nil {
		return stored(err)
	}
	room, err := b.roomForIssues(ctx, events)
	if err != nil {
		return stored(err)
	}
	for _, issue := range slices.Backward(a.issues) {
		event, waits := events[automation.NameOf(a.at.refers(issue.Ref))]
		switch at, left := b.unvouched[issue.Ref]; {
		case !b.isForUs(issue), waits && event.Changed.Equal(issue.UpdatedAt), left && at.Equal(issue.UpdatedAt):
			continue
		case !waits && (room <= 0 || a.at.isIn(had, issue)):
			continue // with no room, the next look goes on when some are done
		}
		asked, err := a.at.ReadLabelled(ctx, issue.Ref, label)
		if err != nil {
			return &refusal{failure: a.at.failure(err), cause: err}
		}
		text, ok := asked.Vouched()
		if !ok {
			b.unvouched[issue.Ref] = issue.UpdatedAt
			if err := b.book.Drop(func(e automation.Event) bool { return waits && e.About == event.About }); err != nil {
				return stored(err)
			}
			continue
		}
		about := a.at.about(text)
		about.Closes = true
		if refused := checkAbout(&about); refused != nil {
			return refused
		}
		prompt := issues.Prompt(text)
		if !waits {
			event = automation.Event{At: time.Now()}
			room--
		} else if prompt != event.Prompt {
			event.Proposal, event.Tries = nil, 0 // it is about an earlier text
		}
		event.About, event.Prompt, event.Changed = about, prompt, issue.UpdatedAt
		if err := b.book.Put(event); err != nil {
			return stored(err)
		}
		b.arrived.Ring()
	}
	return nil
}

// dropSources takes the events away whose repository or team the workspace does not have any
// more. A tracker that does not say which there are says nothing about that.
func (b *Board) dropSources(places []issuePlace, answers []openIssues) error {
	return b.book.Drop(func(e automation.Event) bool {
		return e.About.Kind == store.AboutIssue && slices.ContainsFunc(places, func(p issuePlace) bool { return p.name == e.About.KeptIn() }) &&
			!slices.ContainsFunc(answers, func(a openIssues) bool {
				return a.at.name == e.About.KeptIn() && (a.source == "" || strings.EqualFold(a.source, e.About.Source))
			})
	})
}

// dropIssues takes the events away whose issue is closed, has the label no more, or is for
// somebody else. A tracker names no more than issues.MostListed at once, and does not say then
// what became of the others.
func (b *Board) dropIssues(a openIssues) error {
	if len(a.issues) >= issues.MostListed {
		return nil
	}
	return b.book.Drop(func(e automation.Event) bool {
		return e.About.KeptIn() == a.at.name && strings.EqualFold(e.About.Source, a.source) && !slices.ContainsFunc(a.issues, func(issue issues.Issue) bool {
			return issue.ID == e.About.ID && b.isForUs(issue)
		})
	})
}

// roomForIssues returns how many more issues may be events.
func (b *Board) roomForIssues(ctx context.Context, events map[string]automation.Event) (int, error) {
	taken, err := b.book.Taken()
	if err != nil {
		return 0, err
	}
	room := mostFromIssues
	for _, e := range events {
		if e.About.Kind == store.AboutIssue {
			room--
		}
	}
	for _, t := range b.store.ListTasks(ctx, false) {
		if t.About == nil || t.About.Kind != store.AboutIssue || t.Status.IsFinished() {
			continue
		}
		if _, was := taken[automation.NameOf(*t.About)]; was {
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

// refers names an issue of the tracker as a task does that is about it.
func (p issuePlace) refers(ref issues.Ref) store.About {
	return store.About{Kind: store.AboutIssue, Tracker: p.name, Source: ref.Source, ID: ref.ID}
}

// isIn reports whether an issue is among these names, also under one that it had before.
func (p issuePlace) isIn(had map[string]bool, issue issues.Issue) bool {
	return slices.ContainsFunc(append(issue.Formerly, issue.Ref), func(ref issues.Ref) bool { return had[automation.NameOf(p.refers(ref))] })
}

// everDecided returns what nobody has to decide about here, by [automation.NameOf] it: what
// there was ever a task for in a workspace that is open, also when the task was cancelled or
// deleted, what the person has ignored in one, and what waits in another one.
func (b *Board) everDecided(ctx context.Context) (map[string]bool, error) {
	had := map[string]bool{}
	for _, open := range b.workspace.Opened() {
		for _, t := range open.Store.ListTasks(ctx, true) {
			if t.About != nil {
				had[automation.NameOf(*t.About)] = true
			}
		}
		// Another workspace writes its book as a whole, so it can be read beside it.
		book := b.book
		if open.Key != b.key {
			book = automation.Open(open.ScopedDataDir)
			events, err := book.Events()
			if err != nil {
				return nil, err
			}
			for name := range events {
				had[name] = true
			}
		}
		decided, err := book.Decided()
		if err != nil {
			return nil, err
		}
		for name := range decided {
			had[name] = true
		}
	}
	return had, nil
}
