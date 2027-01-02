// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// ProductionSeen is how old an answer about production may be on the page, and
	// productionUnseen while nobody looks.
	ProductionSeen   = 50 * time.Second
	productionUnseen = 5 * time.Minute
	// productionHot is how long after a landing or a release it counts as seen: then
	// something may have broken.
	productionHot = time.Hour
	// ProductionSoon is how long a page waits for a source. It has what the source said
	// before, and the next look has the new answer.
	ProductionSoon = 3 * time.Second
)

var (
	failSourceKind = failure.New(failure.Unprocessable, "production_source_kind_unknown",
		"Choose a URL, Sentry or a command.")
	failSourceAddress = failure.New(failure.Unprocessable, "production_address_invalid",
		"Enter a full URL that starts with https://. http:// works only without a token.")
	failSourceOrganization = failure.New(failure.Unprocessable, "production_organization_invalid",
		"Enter the organization slug, such as acme, or the full URL of the organization.")
	failSourceKey = failure.New(failure.Unprocessable, "production_key_missing",
		"Enter an auth token.")
	failSourceCommand = failure.New(failure.Unprocessable, "production_command_missing",
		"Enter a command.")
	failSourcesMany = failure.New(failure.Conflict, "production_sources_too_many",
		"This workspace has the maximum number of sources. Remove one first.")
	failSourceNoAnswer = failure.New(failure.Upstream, "production_no_answer",
		"The source is not responding as expected. It was not connected.")
	failSourceRefused = failure.New(failure.Upstream, "production_key_refused",
		"The auth token was rejected. It needs read access to the issues and events of this organization.")
	failSourceNotFound = failure.New(failure.Upstream, "production_not_found",
		"The organization was not found, or the auth token has no access to it.")
	failSourceLimited = failure.New(failure.Upstream, "production_limited",
		"The service's request limit is reached. Try again later.")
	failSourceNotRead = failure.New(failure.Upstream, "production_not_read",
		"The output is not a valid list of errors.")
	failSourceFailed = failure.New(failure.Upstream, "production_command_failed",
		"The command failed. The source was not connected.")
	failSourceSlow = failure.New(failure.Upstream, "production_command_slow",
		"The command took longer than 30 seconds. The source was not connected.")
	failSourceNoCommand = failure.New(failure.Upstream, "production_command_not_started",
		"The command could not be started.")
	failErrorUnknown = failure.New(failure.NotFound, "production_error_not_found",
		"This error is no longer available.")
	failProductionStored = failure.New(failure.Fault, "production_not_stored",
		"The production data could not be read or saved. See the server log.")
)

// sourceFailures has the answers for a source that does not say what is wrong.
var sourceFailures = map[production.Problem]failure.Failure{
	production.NoAnswer: failSourceNoAnswer, production.Refused: failSourceRefused, production.NotFound: failSourceNotFound,
	production.Limited: failSourceLimited, production.NotRead: failSourceNotRead, production.Failed: failSourceFailed,
	production.TooSlow: failSourceSlow, production.NoCommand: failSourceNoCommand,
}

// fieldFailures has the answers for a field of a source that cannot be used.
var fieldFailures = map[string]failure.Failure{
	"kind": failSourceKind, "address": failSourceAddress, "organization": failSourceOrganization, "key": failSourceKey, "command": failSourceCommand,
}

// ProductionRefusal is what somebody is answered who asked for production and got err.
func ProductionRefusal(err error) *Refusal {
	if field, ok := errors.AsType[*production.FieldError](err); ok {
		return &Refusal{Failure: fieldFailures[field.Field], Cause: err}
	}
	if _, ok := errors.AsType[*production.SourceError](err); ok {
		return &Refusal{Failure: sourceFailures[production.ProblemOf(err)], Cause: err, Details: map[string]any{"said": production.SaidIn(err)}}
	}
	switch {
	case errors.Is(err, production.ErrUnknown):
		return &Refusal{Failure: failErrorUnknown}
	case errors.Is(err, production.ErrMany):
		return &Refusal{Failure: failSourcesMany}
	}
	return &Refusal{Failure: failProductionStored, Cause: err}
}

// sourcesIn returns the sources of the workspace whose data is in the folder data, until ctx
// ends.
func (a *App) sourcesIn(ctx context.Context, data string) *production.Desk {
	return production.Open(ctx, data, a.place, func(source string) production.Keeper {
		return envconfig.Secret{EnvFile: a.envFile, Name: production.SecretName(source)}
	})
}

// whatShipped returns the repositories of the workspace and the work in them.
func (b *Board) whatShipped(ctx context.Context) ([]shipping.Source, []shipping.Work) {
	return b.Repositories(ctx, b.Record()), WorkOfTasks(b.Store.ListTasks(ctx, true))
}

// InProduction puts what the sources say together with the releases and the tasks that it has to do
// with.
func (b *Board) InProduction(ctx context.Context, states []production.State) shipping.Production {
	var sources []shipping.Source
	var work []shipping.Work
	if len(states) > 0 {
		sources, work = b.whatShipped(ctx)
	}
	return b.origins.Production(ctx, b.place, states, sources, work, time.Now())
}

// ProductionError is an error with the prompt of a task that repairs it.
//
//ts:export ProductionErrorDetails
type ProductionError struct {
	shipping.ErrorNote
	Prompt string `json:"prompt"`
}

// LookIntoError returns all that is known about one error.
func (b *Board) LookIntoError(ctx context.Context, source, fault string) (ProductionError, error) {
	of, found, err := b.Production.Look(ctx, source, fault)
	if err != nil {
		return ProductionError{}, err
	}
	sources, work := b.whatShipped(ctx)
	note := b.origins.Explain(ctx, b.place, of, found, sources, work, time.Now())
	return ProductionError{ErrorNote: note, Prompt: shipping.AboutProduction(note, of)}, nil
}

// startProductionWatcher asks the sources while the workspace is open, so that the page and
// the mark beside it are not behind, and tells the person what is new if they want that.
func (b *Board) startProductionWatcher(ctx context.Context) {
	b.startWatcher(ctx, "production", watcher.Config{Interval: constants.ProductionInterval, Init: b.lookAtProduction, Action: b.lookAtProduction})
}

// lookAtProduction asks the sources whose answers are too old, and has agents read the new errors
// if the person wants that. All that is new at once is one notice. What is new while the person
// does not want to be told is no news later.
func (b *Board) lookAtProduction(ctx context.Context) {
	if !b.hasSources() {
		return
	}
	age := productionUnseen
	if b.mayHaveBroken(ctx) {
		age = ProductionSeen
	}
	states, err := b.Production.Read(ctx, age)
	var news []production.News
	if err == nil {
		news, err = b.Production.Untold(states)
	}
	if err != nil {
		logger.Core.WarnContext(ctx, "it is not known what is wrong in production", "workspace", b.id, "error", err)
	}
	b.takeErrors(ctx, states)
	if len(news) > 0 && b.tellsOfProduction() {
		b.crier(ctx, b.noticeOfProduction(news))
	}
}

// tellsOfProduction reports whether the person wants to be told what is wrong in production.
func (b *Board) tellsOfProduction() bool { return b.crier != nil && b.wishes.Get().production }

func (b *Board) hasSources() bool {
	has, err := b.Production.Has()
	if err != nil {
		logger.Core.Warn("nobody asks what is wrong in production, because the sources cannot be read", "workspace", b.id, "error", err)
	}
	return has
}

// mayHaveBroken reports whether work got to the users a short time ago.
func (b *Board) mayHaveBroken(ctx context.Context) bool {
	if at := b.released.Load(); at != nil && time.Since(*at) < productionHot {
		return true
	}
	return slices.ContainsFunc(b.Store.ListTasks(ctx, true), func(t store.Task) bool { return time.Since(lastLanding(&t)) < productionHot })
}

const pathOfShipping = "/shipping"

func (b *Board) noticeOfProduction(news []production.News) notice.Notice {
	title, text := sayProduction(news[0])
	if len(news) > 1 {
		titles := make([]string, 0, len(news))
		for _, n := range news {
			titles = append(titles, sanitize.Truncate(n.Title, longestSaid/4))
		}
		title, text = fmt.Sprintf("%d new errors in production", len(news)), sanitize.Truncate(strings.Join(titles, ", "), longestSaid)
	}
	about := b.noticeAbout(title, text, pathOfShipping)
	about.Waits = true
	return about
}

// sayProduction says what is wrong as the title of a message and the text below it.
func sayProduction(n production.News) (title, text string) {
	if n.Source.Kind == production.Address {
		return n.Source.Address + " is down", n.Title
	}
	return "New error in production", sanitize.Truncate(n.Title, longestSaid)
}
