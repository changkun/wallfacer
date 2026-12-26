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

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/sanitize"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/production"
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
		"There is no such source of errors. It is an address, Sentry or a command.")
	failSourceAddress = newFailure(http.StatusUnprocessableEntity, "production_address_invalid",
		"Enter a full address that begins with https://. Without encryption, only an app without a key can be asked.")
	failSourceOrganization = newFailure(http.StatusUnprocessableEntity, "production_organization_invalid",
		"Enter the name of the organization as it is in the address of its pages, such as acme.")
	failSourceKey = newFailure(http.StatusUnprocessableEntity, "production_key_missing",
		"Enter the key with which the errors can be read.")
	failSourceCommand = newFailure(http.StatusUnprocessableEntity, "production_command_missing",
		"Enter the command that prints the errors.")
	failSourceFolder = newFailure(http.StatusUnprocessableEntity, "production_folder_invalid",
		"The command runs in a folder of the workspace. Choose one of them.")
	failSourcesMany = newFailure(http.StatusConflict, "production_sources_too_many",
		"This workspace has as many sources as it can. Remove one first.")
	failSourceNoAnswer = newFailure(http.StatusBadGateway, "production_no_answer",
		"It does not answer as it should, so it was not connected.")
	failSourceRefused = newFailure(http.StatusBadGateway, "production_key_refused",
		"The key was refused. It has to be allowed to read the errors of this organization.")
	failSourceNotFound = newFailure(http.StatusBadGateway, "production_not_found",
		"There is no such organization, or the key may not see it.")
	failSourceLimited = newFailure(http.StatusBadGateway, "production_limited",
		"The service takes no more questions for a while. Try again later.")
	failSourceNotRead = newFailure(http.StatusBadGateway, "production_not_read",
		"The answer is not a list of errors as Wallfacer reads it.")
	failSourceFailed = newFailure(http.StatusBadGateway, "production_command_failed",
		"The command failed, so it was not connected.")
	failSourceSlow = newFailure(http.StatusBadGateway, "production_command_slow",
		"The command did not end within 30 seconds, so it was not connected.")
	failSourceNoCommand = newFailure(http.StatusBadGateway, "production_command_not_started",
		"The command could not be started.")
	failErrorUnknown = newFailure(http.StatusNotFound, "production_error_not_found",
		"This error is not there any more.")
	failProductionStored = newFailure(http.StatusInternalServerError, "production_not_stored",
		"What Wallfacer knows about production could not be read or saved. The server log has the reason.")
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
	if field, ok := errors.AsType[*production.FieldError](err); ok {
		fail(w, r, fieldFailures[field.Field], err)
		return
	}
	if _, ok := errors.AsType[*production.SourceError](err); ok {
		failWith(w, r, sourceFailures[production.ProblemOf(err)], err, map[string]any{"said": production.SaidIn(err)})
		return
	}
	switch {
	case errors.Is(err, production.ErrUnknown):
		fail(w, r, failErrorUnknown, nil)
	case errors.Is(err, production.ErrMany):
		fail(w, r, failSourcesMany, nil)
	default:
		fail(w, r, failProductionStored, err)
	}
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
		sources, work = b.whatShipped(r)
	}
	httpjson.Write(w, http.StatusOK, b.origins.Production(r.Context(), states, sources, work, time.Now()))
}

// whatShipped returns the repositories of the workspace and the work in them that the person
// may see.
func (b *Board) whatShipped(r *http.Request) ([]shipping.Source, []shipping.Work) {
	return b.repositories(r.Context(), b.record()), workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true))
}

// ConnectProduction connects a source to the workspace when it answers.
func (b *Board) ConnectProduction(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Kind         production.Kind `json:"kind"`
		Address      string          `json:"address"`
		Organization string          `json:"organization"`
		Project      string          `json:"project"`
		Environment  string          `json:"environment"`
		Command      string          `json:"command"`
		Folder       string          `json:"folder"`
		Key          string          `json:"key"`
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
	httpjson.Write(w, http.StatusCreated, source)
}

// ForgetProduction takes a source away, with its key.
func (b *Board) ForgetProduction(w http.ResponseWriter, r *http.Request) {
	if err := b.production.Forget(r.PathValue("source")); err != nil {
		failProduction(w, r, err)
		return
	}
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
	of, found, err := b.production.Look(r.Context(), r.PathValue("source"), r.PathValue("error"))
	if err != nil {
		failProduction(w, r, err)
		return
	}
	sources, work := b.whatShipped(r)
	note := b.origins.Explain(r.Context(), of, found, sources, work, time.Now())
	httpjson.Write(w, http.StatusOK, productionError{ErrorNote: note, Prompt: shipping.AboutProduction(note, of)})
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

// lookAtProduction asks the sources whose answers are too old. All that is new at once is
// one notice. What is new while the person does not want to be told is no news later.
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

var failTaskAbout = newFailure(http.StatusUnprocessableEntity, "task_about_invalid",
	"The task does not say what it is for in a way that Wallfacer can find it again.")

// longestTitle is how much of the title of an error is kept with its task, in characters.
const longestTitle = 300

// checkAbout refuses what a task cannot be for, and shortens its title. The texts come from
// another service, so its address can only be a web page.
func checkAbout(about *store.About) *refusal {
	if about == nil {
		return nil
	}
	if about.Kind != store.AboutError || about.Source == "" || about.ID == "" || about.URL != "" && !production.IsWebPage(about.URL) {
		return &refusal{failure: failTaskAbout}
	}
	about.Title = sanitize.Truncate(about.Title, longestTitle)
	return nil
}
