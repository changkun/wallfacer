// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// productionSeen is how old an answer about production may be on the page, and
	// productionUnseen while nobody looks.
	productionSeen   = 50 * time.Second
	productionUnseen = 5 * time.Minute
	// productionHot is how long after a landing or a release it counts as seen: then
	// something may have broken.
	productionHot = time.Hour
	// productionSoon is how long a page waits for a source. It has what the source said
	// before, and the next look has the new answer.
	productionSoon = 3 * time.Second
)

var (
	failSourceKind = newFailure(http.StatusUnprocessableEntity, "production_source_kind_unknown",
		"Choose a URL, Sentry or a command.")
	failSourceAddress = newFailure(http.StatusUnprocessableEntity, "production_address_invalid",
		"Enter a full URL that starts with https://. http:// works only without a token.")
	failSourceOrganization = newFailure(http.StatusUnprocessableEntity, "production_organization_invalid",
		"Enter the organization slug, such as acme, or the full URL of the organization.")
	failSourceKey = newFailure(http.StatusUnprocessableEntity, "production_key_missing",
		"Enter an auth token.")
	failSourceCommand = newFailure(http.StatusUnprocessableEntity, "production_command_missing",
		"Enter a command.")
	failSourceFolder = newFailure(http.StatusUnprocessableEntity, "production_folder_invalid",
		"Choose a folder of the workspace.")
	failSourcesMany = newFailure(http.StatusConflict, "production_sources_too_many",
		"This workspace has the maximum number of sources. Remove one first.")
	failSourceNoAnswer = newFailure(http.StatusBadGateway, "production_no_answer",
		"The source is not responding as expected. It was not connected.")
	failSourceRefused = newFailure(http.StatusBadGateway, "production_key_refused",
		"The auth token was rejected. It needs read access to the issues and events of this organization.")
	failSourceNotFound = newFailure(http.StatusBadGateway, "production_not_found",
		"The organization was not found, or the auth token has no access to it.")
	failSourceLimited = newFailure(http.StatusBadGateway, "production_limited",
		"The service's request limit is reached. Try again later.")
	failSourceNotRead = newFailure(http.StatusBadGateway, "production_not_read",
		"The output is not a valid list of errors.")
	failSourceFailed = newFailure(http.StatusBadGateway, "production_command_failed",
		"The command failed. The source was not connected.")
	failSourceSlow = newFailure(http.StatusBadGateway, "production_command_slow",
		"The command took longer than 30 seconds. The source was not connected.")
	failSourceNoCommand = newFailure(http.StatusBadGateway, "production_command_not_started",
		"The command could not be started.")
	failErrorUnknown = newFailure(http.StatusNotFound, "production_error_not_found",
		"This error is no longer available.")
	failProductionStored = newFailure(http.StatusInternalServerError, "production_not_stored",
		"The production data could not be read or saved. See the server log.")
)

// sourceFailures has the answers for a source that does not say what is wrong.
var sourceFailures = map[production.Problem]failure{
	production.NoAnswer: failSourceNoAnswer, production.Refused: failSourceRefused, production.NotFound: failSourceNotFound,
	production.Limited: failSourceLimited, production.NotRead: failSourceNotRead, production.Failed: failSourceFailed,
	production.TooSlow: failSourceSlow, production.NoCommand: failSourceNoCommand,
}

// fieldFailures has the answers for a field of a source that cannot be used.
var fieldFailures = map[string]failure{
	"kind": failSourceKind, "address": failSourceAddress, "organization": failSourceOrganization, "key": failSourceKey, "command": failSourceCommand,
}

// failProduction answers a request that asked for production and got err.
func failProduction(w http.ResponseWriter, r *http.Request, err error) {
	productionRefusal(err).answer(w, r)
}

// productionRefusal is what somebody is answered who asked for production and got err.
func productionRefusal(err error) *refusal {
	if field, ok := errors.AsType[*production.FieldError](err); ok {
		return &refusal{failure: fieldFailures[field.Field], cause: err}
	}
	if _, ok := errors.AsType[*production.SourceError](err); ok {
		return &refusal{failure: sourceFailures[production.ProblemOf(err)], cause: err, details: map[string]any{"said": production.SaidIn(err)}}
	}
	switch {
	case errors.Is(err, production.ErrUnknown):
		return &refusal{failure: failErrorUnknown}
	case errors.Is(err, production.ErrMany):
		return &refusal{failure: failSourcesMany}
	}
	return &refusal{failure: failProductionStored, cause: err}
}

// sourcesIn returns the sources of the workspace whose data is in the folder data, until ctx
// ends.
func (h *Handler) sourcesIn(ctx context.Context, data string) *production.Desk {
	return production.Open(ctx, data, func(source string) production.Keeper {
		return envconfig.Secret{EnvFile: h.envFile, Name: production.SecretName(source)}
	})
}

// GetProduction answers with what is wrong in production, and with which releases and tasks
// it has to do.
func (b *Board) GetProduction(w http.ResponseWriter, r *http.Request) {
	soon, enough := context.WithTimeout(r.Context(), productionSoon)
	defer enough()
	states, err := b.production.Read(soon, productionSeen)
	if err != nil {
		failProduction(w, r, err)
		return
	}
	var sources []shipping.Source
	var work []shipping.Work
	if len(states) > 0 {
		sources, work = b.whatShipped(r.Context(), principalFromRequest(r))
	}
	reply.JSON(w, http.StatusOK, b.origins.Production(r.Context(), states, sources, work, time.Now()))
}

// whatShipped returns the repositories of the workspace and the work in them that somebody may
// see.
func (b *Board) whatShipped(ctx context.Context, who *store.Principal) ([]shipping.Source, []shipping.Work) {
	return b.repositories(ctx, b.record()), workOf(b.store.TasksForPrincipal(ctx, who, true))
}

// ConnectProduction connects a source to the workspace when it answers.
func (b *Board) ConnectProduction(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Kind production.Kind `json:"kind"`
		// Each kind has some of the others.
		Address      string `json:"address,omitzero"`
		Organization string `json:"organization,omitzero"`
		Project      string `json:"project,omitzero"`
		Environment  string `json:"environment,omitzero"`
		Command      string `json:"command,omitzero"`
		Folder       string `json:"folder,omitzero"`
		Key          string `json:"key,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	if req.Kind == production.Command && !slices.Contains(b.Folders(), req.Folder) {
		fail(w, r, failSourceFolder, nil)
		return
	}
	source, err := b.production.Connect(r.Context(), production.Source{
		Kind: req.Kind, Address: req.Address, Organization: req.Organization, Project: req.Project,
		Environment: req.Environment, Command: req.Command, Folder: req.Folder,
	}, req.Key)
	if err != nil {
		failProduction(w, r, err)
		return
	}
	b.boards.settings.Publish(struct{}{}) // errors can become tasks now
	reply.JSON(w, http.StatusCreated, source)
}

// ForgetProduction takes a source away, with its key.
func (b *Board) ForgetProduction(w http.ResponseWriter, r *http.Request) {
	if err := b.production.Forget(r.PathValue("source")); err != nil {
		failProduction(w, r, err)
		return
	}
	b.boards.settings.Publish(struct{}{})
	w.WriteHeader(http.StatusNoContent)
}

// productionError is an error with the prompt of a task that repairs it.
//
//ts:export ProductionErrorDetails
type productionError struct {
	shipping.ErrorNote
	Prompt string `json:"prompt"`
}

// GetProductionError answers with all that is known about one error.
func (b *Board) GetProductionError(w http.ResponseWriter, r *http.Request) {
	details, err := b.lookInto(r.Context(), principalFromRequest(r), r.PathValue("source"), r.PathValue("error"))
	if err != nil {
		failProduction(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, details)
}

// lookInto returns all that is known about one error to somebody who sees the tasks of who.
func (b *Board) lookInto(ctx context.Context, who *store.Principal, source, fault string) (productionError, error) {
	of, found, err := b.production.Look(ctx, source, fault)
	if err != nil {
		return productionError{}, err
	}
	sources, work := b.whatShipped(ctx, who)
	note := b.origins.Explain(ctx, of, found, sources, work, time.Now())
	return productionError{ErrorNote: note, Prompt: shipping.AboutProduction(note, of)}, nil
}

// PutErrorAside hides an error until it happens in a newer release.
func (b *Board) PutErrorAside(w http.ResponseWriter, r *http.Request) {
	if err := b.production.PutAside(r.PathValue("source"), r.PathValue("error")); err != nil {
		failProduction(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// startProductionWatcher asks the sources while the workspace is open, so that the page and
// the mark beside it are not behind, and tells the person what is new if they want that.
func (b *Board) startProductionWatcher(ctx context.Context) {
	b.startWatcher(ctx, "production", watcher.Config{Interval: constants.ProductionInterval, Init: b.lookAtProduction, Action: b.lookAtProduction})
}

// lookAtProduction asks the sources whose answers are too old, and makes tasks of new errors
// with the switch for it. All that is new at once is one notice. What is new while the person
// does not want to be told is no news later.
func (b *Board) lookAtProduction(ctx context.Context) {
	if !b.hasSources() {
		return
	}
	age := productionUnseen
	if b.mayHaveBroken(ctx) {
		age = productionSeen
	}
	states, err := b.production.Read(ctx, age)
	var news []production.News
	if err == nil {
		news, err = b.production.Untold(states)
	}
	if err != nil {
		logger.Handler.WarnContext(ctx, "it is not known what is wrong in production", "workspace", b.id, "error", err)
	}
	if left := b.tasksFromErrors(ctx, states); left > 0 && b.tellErrorsWait(ctx, left) {
		return // it has said how many there are
	}
	if len(news) > 0 && b.tellsOfProduction() {
		b.crier(ctx, b.noticeOfProduction(news))
	}
}

// tellsOfProduction reports whether the person wants to be told what is wrong in production.
func (b *Board) tellsOfProduction() bool { return b.crier != nil && b.wishes.Get().production }

func (b *Board) hasSources() bool {
	has, err := b.production.Has()
	if err != nil {
		logger.Handler.Warn("nobody asks what is wrong in production, because the sources cannot be read", "workspace", b.id, "error", err)
	}
	return has
}

// mayHaveBroken reports whether work got to the users a short time ago.
func (b *Board) mayHaveBroken(ctx context.Context) bool {
	if at := b.released.Load(); at != nil && time.Since(*at) < productionHot {
		return true
	}
	return slices.ContainsFunc(b.store.ListTasks(ctx, true), func(t store.Task) bool { return time.Since(lastLanding(&t)) < productionHot })
}

const pathOfProduction = "/shipping"

func (b *Board) noticeOfProduction(news []production.News) notice.Notice {
	if len(news) == 1 {
		title, text := sayProduction(news[0])
		return b.noticeAbout(title, text, pathOfProduction)
	}
	titles := make([]string, 0, len(news))
	for _, n := range news {
		titles = append(titles, sanitize.Truncate(n.Title, longestSaid/4))
	}
	return b.noticeAbout(fmt.Sprintf("%d new errors in production", len(news)), sanitize.Truncate(strings.Join(titles, ", "), longestSaid), pathOfProduction)
}

// sayProduction says what is wrong as the title of a message and the text below it.
func sayProduction(n production.News) (title, text string) {
	if n.Source.Kind == production.Address {
		return n.Source.Address + " is down", n.Title
	}
	return "New error in production", sanitize.Truncate(n.Title, longestSaid)
}

// addProduction adds the new errors that nobody works on to the day of the person.
func (b *Board) addProduction(ctx context.Context, d *Day) error {
	soon, enough := context.WithTimeout(ctx, productionSoon)
	defer enough()
	states, err := b.production.Read(soon, productionUnseen)
	if err != nil {
		return fmt.Errorf("read what is wrong in production: %w", err)
	}
	for _, n := range shipping.Unanswered(states, b.store.TasksForPrincipal(ctx, principalFrom(ctx), true)) {
		title, text := sayProduction(n)
		d.Waiting = append(d.Waiting, DayItem{Workspace: b.id, Title: title, Text: text, Path: pathOfProduction, At: n.First})
	}
	return nil
}

// sendProduction sends how many errors in production wait for the person, unless the client
// knows it. No source is asked for that.
func (s *boardStream) sendProduction(ctx context.Context) error {
	states, err := s.production.Last()
	if err != nil {
		logger.Handler.WarnContext(ctx, "a page does not say that something is wrong in production", "workspace", s.id, "error", err)
	}
	waits := 0
	if len(production.NewIn(states)) > 0 {
		waits = len(shipping.Unanswered(states, s.store.TasksForPrincipal(ctx, s.viewer, true)))
	}
	if s.wrong != nil && *s.wrong == waits {
		return nil
	}
	s.wrong = &waits
	return s.out.JSON("production", productionWaits{Waits: waits})
}

// productionWaits is the event "production" of the board.
//
//ts:export ProductionWaits
type productionWaits struct {
	Waits int `json:"waits"`
}
