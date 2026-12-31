// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
)

var (
	failLabelMissing = newFailure(http.StatusUnprocessableEntity, "issue_label_missing", "Enter a label first.")
	failLabelUnknown = newFailure(http.StatusUnprocessableEntity, "issue_label_unknown",
		"No repository or team of this workspace has this label.")
	failSourceTakes = newFailure(http.StatusUnprocessableEntity, "inbox_choice_invalid", "This choice does not exist.")
	failNoSource    = newFailure(http.StatusNotFound, "inbox_source_not_found", "This source does not exist.")
)

// inboxNow returns what is done with issues and errors that are no task yet.
func (b *Board) inboxNow() *automation.Inbox { return new(optional.Value(b.inbox.Load())) }

// InboxSources has from where issues and errors can come to the Inbox of a workspace.
//
//ts:export
type InboxSources struct {
	Sources []InboxSource `json:"sources"`
	// HeldBy is the organization whose rule has the person asked also where tasks are to be
	// created without them, and empty when none has.
	HeldBy string `json:"held_by"`
}

// InboxSource is one of them with what was chosen for it.
//
//ts:export
type InboxSource struct {
	ID    automation.SourceID `json:"id"`
	Takes automation.Takes    `json:"takes"`
	Label string              `json:"label"` // the issues that have it come to the Inbox; kept while it is off
	// Places are the repositories, the teams that were chosen, or what says which errors there
	// are. Without any, Linear has all teams of the person.
	Places    []string `json:"places"`
	Connected bool     `json:"connected"`
	// Problem is why nothing comes from it at the moment, or why no agent reads what does. It is
	// empty while all is well.
	Problem string `json:"problem"`
}

// GetInboxSources answers with the sources of the workspace.
func (b *Board) GetInboxSources(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.inboxSources(r.Context()))
}

// inboxSources returns where the events in the Inbox come from, and what is done with them.
func (b *Board) inboxSources(ctx context.Context) InboxSources {
	now := b.inboxNow()
	all := InboxSources{Sources: []InboxSource{}}
	add := func(id automation.SourceID, watcher string, connected bool, places []string) {
		of := now.Of(id)
		s := InboxSource{ID: id, Takes: cmp.Or(of.Takes, automation.Off), Label: of.Label, Places: append([]string{}, places...), Connected: connected}
		if of.Takes.Reads() {
			s.Problem = cmp.Or(b.breakers[watcher].healthEntry(watcher).LastReason, b.breakers["events"].healthEntry("events").LastReason)
		}
		all.Sources = append(all.Sources, s)
	}
	if b.github != nil {
		if repositories, _ := b.issueRepositories(ctx); len(repositories) > 0 {
			connected, err := b.github.IsConnected()
			if err != nil {
				logger.Handler.WarnContext(ctx, "it is not known whether GitHub is connected", "error", err)
			}
			add(automation.GitHub, "issues", connected, repositories)
		}
	}
	if b.linear != nil {
		status, err := b.linear.Status()
		if err != nil {
			logger.Handler.WarnContext(ctx, "it is not known whether Linear is connected", "error", err)
		}
		add(automation.Linear, "issues", status.Connected, b.record().LinearTeams)
	}
	if b.Desk() == nil { // and else nobody reads them, see hasErrors
		from := b.sourcesOfErrors(ctx)
		names := make([]string, 0, len(from))
		for _, s := range from {
			names = append(names, cmp.Or(s.Command, "Sentry · "+strings.Trim(s.Organization+"/"+s.Project, "/")))
		}
		add(automation.Errors, "errors", len(from) > 0, names)
	}
	if !b.may(rules.Start) {
		all.HeldBy = b.rules.From(b.Folders()...).Organization
	}
	return all
}

// sourcesOfErrors returns those of the workspace whose errors an agent can read. That an address
// does not answer is none: it often ends by itself, and most times the reason is not in the code.
func (b *Board) sourcesOfErrors(ctx context.Context) []production.Source {
	states, err := b.production.Last()
	if err != nil {
		logger.Handler.WarnContext(ctx, "it is not known whether there are errors in production", "workspace", b.id, "error", err)
	}
	var from []production.Source
	for _, s := range states {
		if s.Source.Kind != production.Address {
			from = append(from, s.Source)
		}
	}
	return from
}

// UpdateInboxSource changes what is done with what a source has, and answers with all sources.
// What is new there is looked for at once.
func (b *Board) UpdateInboxSource(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Takes *automation.Takes `json:"takes,omitzero"`
		Label *string           `json:"label,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	id := automation.SourceID(r.PathValue("source"))
	if refused := b.changeSource(r.Context(), id, req.Takes, req.Label); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, b.inboxSources(r.Context()))
}

// changeSource gives a source another choice, another label, or both. The first label sets it up:
// the person is asked about each issue from then on.
func (b *Board) changeSource(ctx context.Context, id automation.SourceID, takes *automation.Takes, label *string) *refusal {
	was := b.inboxNow().Of(id)
	if was == nil {
		return &refusal{failure: failNoSource}
	}
	if takes != nil && !takes.IsKnown() {
		return &refusal{failure: failSourceTakes}
	}
	is := *was
	is.Takes = optional.Value(cmp.Or(takes, &is.Takes))
	if id != automation.Errors {
		if label != nil {
			is.Label = strings.TrimSpace(*label)
			is.Takes = cmp.Or(is.Takes, automation.Ask)
		}
		switch {
		case is.Label == "" && optional.Value(takes).Reads():
			return &refusal{failure: failLabelMissing}
		case is.Label == "":
			is.Takes = automation.Off
		case is.Label != was.Label:
			if refused := b.checkLabel(ctx, id, is.Label); refused != nil {
				return refused
			}
		}
	}
	b.keepSource(ctx, id, is)
	if !is.Takes.Reads() {
		return nil
	}
	if id == automation.Errors {
		b.startPasses(b.lookAtProduction)
	} else {
		b.startPasses(b.lookForIssues)
	}
	return nil
}

// keepSource puts a choice into force and stores it for the next start. What waits from a source
// that is off waits no more.
func (b *Board) keepSource(ctx context.Context, id automation.SourceID, is automation.Source) {
	b.deciding.Lock()
	defer b.deciding.Unlock()
	now := b.inboxNow()
	of := now.Of(id)
	switch {
	case !is.Takes.Reads():
		is.Since = time.Time{}
	case id == automation.Errors && !of.Takes.Reads():
		is.Since = time.Now()
	}
	*of = is
	b.inbox.Store(now)
	err := b.workspace.SetInbox(b.id, *now)
	if !is.Takes.Reads() {
		err = errors.Join(err, b.book.Drop(func(e automation.Event) bool { return automation.SourceOf(e.About) == id }))
	}
	if err != nil {
		// The choice is in force either way; only a restart loses it.
		logger.Handler.WarnContext(ctx, "what is done with issues and errors could not be saved", "workspace", b.id, "error", err)
	}
	b.settingsChanged()
	b.boardsChanged()
}

// setUpErrors has the person asked about each error from the first source that has some. Whoever
// has made a choice before keeps it.
func (b *Board) setUpErrors(ctx context.Context, connected production.Source) {
	first := connected.Kind != production.Address && len(b.sourcesOfErrors(ctx)) == 1
	if first && b.inboxNow().Errors.Takes == "" && b.Desk() == nil {
		b.keepSource(ctx, automation.Errors, automation.Source{Takes: automation.Ask})
	}
}

// checkLabel refuses a label that no place of a tracker has: it would wait for ever.
func (b *Board) checkLabel(ctx context.Context, id automation.SourceID, label string) *refusal {
	places := b.issuePlaces()
	i := slices.IndexFunc(places, func(p issuePlace) bool { return automation.SourceID(p.name) == id })
	if i < 0 {
		return &refusal{failure: failNoSource}
	}
	ctx, done := context.WithTimeout(ctx, longestAsk)
	defer done()
	has := false
	sources, err := places[i].sources(ctx)
	if err == nil && len(sources) > 0 {
		has, err = places[i].HasLabel(ctx, label, sources...)
	}
	switch {
	case has:
		return nil
	case err != nil && !errors.Is(err, issues.ErrNotConnected):
		return &refusal{failure: places[i].failure(err), cause: err}
	}
	return &refusal{failure: failLabelUnknown}
}
