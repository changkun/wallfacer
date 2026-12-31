// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/triage"
	"latere.ai/x/wallfacer/internal/work"
)

// An event is an issue or an error that is no task yet. An agent reads it and writes the task,
// and the person creates that or not, unless they want it created without them.

var (
	failEventNotSaved = newFailure(http.StatusInternalServerError, "inbox_event_not_saved",
		"The Inbox could not be saved. See the server log.")
	failEventGone = newFailure(http.StatusNotFound, "inbox_event_not_found",
		"This is no longer in the Inbox.")
	failEventNotRead = newFailure(http.StatusBadGateway, "inbox_event_not_read",
		"The agent gave no answer.")
	failEventLimit = newFailure(http.StatusBadGateway, "inbox_event_limit",
		"The usage limit of the account is reached.")
	failEventNoAgent = newFailure(http.StatusBadGateway, "inbox_event_no_agent",
		"The program of the agent is not installed.")
)

// mostRead is how many events of a kind agents read in one [automation.Day]. An outage has
// hundreds of errors with one reason.
var mostRead = map[store.AboutKind]int{store.AboutIssue: 20, store.AboutError: 10}

// doneLately is how long a task that is done is named to the agent.
const doneLately = 30 * 24 * time.Hour

// startEventWatcher has agents read what has arrived. It is a watcher of its own, because
// reading takes minutes and the others go on meanwhile.
func (b *Board) startEventWatcher(ctx context.Context) {
	b.startWatcher(ctx, "inbox-events", watcher.Config{Wake: &b.arrived, Interval: constants.LabelInterval, Init: b.readEvents, Action: b.readEvents})
}

// readEvents has an agent read the events that wait for that, one after the other.
func (b *Board) readEvents(ctx context.Context) {
	for ctx.Err() == nil && !b.breakers["events"].isOpen() {
		event, err := b.nextToRead()
		if err != nil {
			logger.Handler.WarnContext(ctx, "it is not known what is in the Inbox", "workspace", b.id, "error", err)
			return
		}
		if event == nil {
			return
		}
		b.readEvent(ctx, *event)
	}
}

// nextToRead returns the event that waits longest for an agent, and nil when none does or enough
// were read today.
func (b *Board) nextToRead() (*automation.Event, error) {
	events, err := b.book.Events()
	if err != nil {
		return nil, err
	}
	now, today := b.inboxNow(), time.Now().Add(-automation.Day)
	var next *automation.Event
	for _, e := range events {
		if e.IsRead() || !now.Of(automation.SourceOf(e.About)).Takes.Reads() || next != nil && !e.At.Before(next.At) {
			continue
		}
		read, err := b.book.ReadSince(e.About.Kind, today)
		if err != nil {
			return nil, err
		}
		if read < mostRead[e.About.Kind] {
			next = &e
		}
	}
	return next, nil
}

// readEvent has an agent write the task for an event, and creates it when the person wants that
// done without them. A task that is there already is for the person to see.
func (b *Board) readEvent(ctx context.Context, event automation.Event) {
	name := automation.NameOf(event.About)
	proposal, err := b.proposalFor(ctx, event)
	if ctx.Err() != nil {
		return // the next start reads it
	}
	said := func(e *automation.Event) {
		if e.Prompt == event.Prompt { // and else it has changed meanwhile, and is read again
			e.Proposal = &proposal
		}
	}
	if err != nil {
		failed, counts := eventProblem(err)
		logger.Handler.WarnContext(ctx, "an agent has not read an event", "workspace", b.id, "event", name, "error", err)
		b.breakers["events"].recordFailure(failed.Message())
		b.incAutoimplementAction("events", "failed")
		if !counts {
			return
		}
		said = func(e *automation.Event) { e.Tries++ }
	} else {
		b.breakers["events"].recordSuccess()
		b.incAutoimplementAction("events", "read")
	}
	if err := b.book.Read(event.About, time.Now(), said); err != nil {
		logger.Handler.WarnContext(ctx, "it is not stored what an agent says about an event", "workspace", b.id, "event", name, "error", err)
		b.breakers["events"].recordFailure(failEventNotSaved.Message()) // or the same is read again at once
		return
	}
	b.boardsChanged()
	if proposal.Title == "" || proposal.Same || !b.createsFrom(automation.SourceOf(event.About)) {
		return
	}
	task, refused := b.taskFromEvent(ctx, name, false)
	if refused != nil {
		logger.Handler.WarnContext(ctx, "no task was created from an event", "workspace", b.id, "event", name, "error", refused.cause)
		return
	}
	if b.crier != nil && b.wishes.Get().waiting {
		b.crier(ctx, b.noticeAbout(task.Label(), "Task created from "+saidOf(event.About), pathOfTask(task)))
	}
}

// createsFrom reports whether tasks are created from a source without the person. A rule can be
// against that, and then the person is asked.
func (b *Board) createsFrom(id automation.SourceID) bool {
	now := b.inboxNow()
	return now.Of(id).Takes == automation.Create && b.may(rules.Start)
}

// eventProblem returns what the person is told of a failure, and whether it speaks against the
// event. That there is no agent at the moment does not.
func eventProblem(err error) (failed failure, counts bool) {
	switch ask.ProblemOf(err) {
	case ask.AtLimit:
		return failEventLimit, false
	case ask.NoAgent:
		return failEventNoAgent, false
	}
	return failEventNotRead, true
}

// proposalFor has an agent read an event.
func (b *Board) proposalFor(ctx context.Context, event automation.Event) (automation.Proposal, error) {
	subject := triage.Subject{Event: event}
	folders := b.Folders()
	for i, name := range repositoryNames(folders) {
		// A new task begins at this commit as well.
		commit, err := gitref.Tip(ctx, folders[i], "HEAD")
		if err != nil || commit == "" {
			continue // it is no repository, or has no commit: there is nothing to read
		}
		subject.Repositories = append(subject.Repositories, triage.Repository{Name: name, Folder: folders[i], Commit: commit})
	}
	b.mainFirst(subject.Repositories, event.About)
	projects, err := b.store.Projects().List()
	if err != nil {
		return automation.Proposal{}, err
	}
	subject.Projects = slices.DeleteFunc(slices.Clone(projects), func(p project.Project) bool { return p.Name == "" || !p.Closed.IsZero() })
	for _, t := range b.store.ListTasks(ctx, true) {
		done := t.Status == store.TaskStatusDone
		if t.IsRoutine() || t.Status == store.TaskStatusCancelled || done && time.Since(lastLanding(&t)) > doneLately || !done && t.Archived {
			continue
		}
		subject.Tasks = append(subject.Tasks, triage.Task{ID: t.ID, Title: t.Label(), Done: done})
	}
	at := atwork.Piece{Kind: atwork.Event, ID: automation.NameOf(event.About), Name: event.About.Title}
	return triage.Read(ctx, subject, b.withoutTools(at, store.SandboxActivityTriage, false))
}

// mainFirst puts the repository first that an issue is from.
func (b *Board) mainFirst(repositories []triage.Repository, about store.About) {
	slices.SortStableFunc(repositories, func(x, y triage.Repository) int {
		return cmp.Compare(b.isFrom(y.Folder, about), b.isFrom(x.Folder, about))
	})
}

func (b *Board) isFrom(folder string, about store.About) int {
	if remote := b.remoteOf(folder); remote != nil && about.KeptIn() == store.TrackerGitHub && remote.Repo.String() == about.Source {
		return 1
	}
	return 0
}

// taskFromEvent puts the task for an event into the backlog, because a person wants it or because
// nobody was asked. Whoever wants it a second time gets the same one.
//
// The task is made before the event is over: when the server stops in between, the task is
// found, and else there would be none.
func (b *Board) taskFromEvent(ctx context.Context, name string, wanted bool) (*store.Task, *refusal) {
	b.deciding.Lock()
	defer b.deciding.Unlock()
	events, err := b.book.Events()
	if err != nil {
		return nil, &refusal{failure: failEventNotSaved, cause: err}
	}
	event, waits := events[name]
	if !waits {
		all := b.store.ListTasks(ctx, true)
		if i := slices.IndexFunc(all, func(t store.Task) bool { return t.About != nil && automation.NameOf(*t.About) == name }); i >= 0 {
			return &all[i], nil
		}
		return nil, &refusal{failure: failEventGone}
	}
	opts := store.TaskCreateOptions{Title: event.About.Title, Prompt: triage.Prompt(event), About: &event.About, Criteria: triage.Requirements(event.Proposal)}
	if p := event.Proposal; p != nil {
		opts.Title, opts.Project = p.Title, b.projectAfter(p.Project)
	}
	trigger := store.TriggerUser
	if wanted {
		opts.CreatedBy = personIn(ctx)
	} else {
		ws := b.record()
		opts.CreatedBy, trigger = ws.CreatedBy, triggerOf(event.About)
	}
	task, err := b.createOne(ctx, trigger, work.Wait, opts)
	if err == nil {
		err = b.book.Take(event.About, time.Now())
	}
	if err != nil {
		return nil, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return task, nil
}

func triggerOf(about store.About) store.Trigger {
	if about.Kind == store.AboutError {
		return store.TriggerError
	}
	return store.TriggerIssue
}

// saidOf names an event in a sentence.
func saidOf(about store.About) string {
	switch about.KeptIn() {
	case store.TrackerGitHub:
		return "GitHub issue #" + about.ID
	case store.TrackerLinear:
		return "Linear issue " + about.ID
	}
	return "an error in production"
}

type eventRequest struct {
	ID string `json:"id"` // of the event, as an item of the Inbox has it
}

// CreateFromEvent puts the task for an event into the backlog.
func (b *Board) CreateFromEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[eventRequest](w, r)
	if !ok {
		return
	}
	task, refused := b.taskFromEvent(r.Context(), req.ID, true)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	b.boardsChanged()
	reply.JSON(w, http.StatusCreated, task)
}

// IgnoreEvent takes an event out of the Inbox without a task.
func (b *Board) IgnoreEvent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[eventRequest](w, r)
	if !ok {
		return
	}
	if refused := b.dropEvent(req.ID); refused != nil {
		refused.answer(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// dropEvent takes an event out of the Inbox because the person wants no task for it. An error
// comes back when it happens in a newer release, as when it is ignored on the page about shipping.
func (b *Board) dropEvent(name string) *refusal {
	b.deciding.Lock()
	defer b.deciding.Unlock()
	events, err := b.book.Events()
	event, waits := events[name]
	switch {
	case err != nil:
	case !waits:
		return &refusal{failure: failEventGone}
	case event.About.Kind == store.AboutError:
		if err := b.production.PutAside(event.About.Source, event.About.ID); err != nil {
			return productionRefusal(err)
		}
		err = b.book.Drop(func(e automation.Event) bool { return e.About == event.About })
	default:
		err = b.book.Ignore(event.About, time.Now())
	}
	if err != nil {
		return &refusal{failure: failEventNotSaved, cause: err}
	}
	b.boardsChanged()
	return nil
}

// InboxEvent is an issue or an error in the Inbox that is no task yet.
//
//ts:export
type InboxEvent struct {
	ID     string              `json:"id"`
	Source automation.SourceID `json:"source"`
	URL    string              `json:"url"` // its page at the source, which can be empty
	// Proposal is the task that an agent has written, or null when none has.
	Proposal *InboxProposal `json:"proposal"`
}

// InboxProposal is the task that an agent has written for an event.
//
//ts:export
type InboxProposal struct {
	Title string   `json:"title"`
	Text  string   `json:"text"` // Markdown
	Done  []string `json:"done"` // what has to be true in the end
	// Like is a task with the same subject, or null, and Same reports that it does all of it.
	Like *shipping.TaskName `json:"like"`
	Same bool               `json:"same"`
}

// shownEvent is an event for somebody who sees these tasks.
func shownEvent(name string, e automation.Event, tasks []store.Task) *InboxEvent {
	shown := &InboxEvent{ID: name, Source: automation.SourceOf(e.About), URL: e.About.URL}
	p := e.Proposal
	if p == nil {
		return shown
	}
	shown.Proposal = &InboxProposal{Title: p.Title, Text: p.Text, Done: append([]string{}, p.Done...)}
	if i := slices.IndexFunc(tasks, func(t store.Task) bool { return p.Like != nil && t.ID == *p.Like }); i >= 0 {
		shown.Proposal.Like, shown.Proposal.Same = &shipping.TaskName{ID: tasks[i].ID, Title: tasks[i].Label(), Project: tasks[i].Project}, p.Same
	}
	return shown
}

// needsOfIssues returns the issues that nobody has decided about. One that an agent may still
// read is none yet, unless that takes long.
func (b *Board) needsOfIssues(tasks []store.Task) (map[string]*need, error) {
	needs := map[string]*need{}
	events, err := b.book.Events()
	now := b.inboxNow()
	for name, e := range events {
		if e.About.Kind != store.AboutIssue || !now.Of(automation.SourceOf(e.About)).Takes.Reads() {
			continue
		}
		n := &need{Kind: InboxIssue, Title: e.About.Title, At: e.At, Path: "/inbox", Event: shownEvent(name, e, tasks), why: saidOf(e.About)}
		if !e.IsRead() {
			n.after = endsByItself
		}
		if e.Proposal != nil {
			n.project = &e.Proposal.Project
		}
		needs[name] = n
	}
	return needs, err
}
