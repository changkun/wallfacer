// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/speech"
)

var (
	failSpeechNotRead = failure.New(http.StatusInternalServerError, "speech_not_read",
		"The settings for recordings could not be read. The server log has the reason.")
	failSpeechNotSaved = failure.New(http.StatusInternalServerError, "speech_not_saved",
		"The change could not be saved. The server log has the reason.")
	failSpeechChoice = failure.New(http.StatusUnprocessableEntity, "speech_choice_invalid",
		"This is not one of the choices.")
	failSpeechLanguage = failure.New(http.StatusUnprocessableEntity, "speech_language_invalid",
		"This is not a language. Choose one of the list.")
	failSpeechNoProgram = failure.New(http.StatusUnprocessableEntity, "speech_no_program",
		"There is no program at this path. It begins at the root of the disk and ends in whisper-cli.")
	failSpeechNoModel = failure.New(http.StatusUnprocessableEntity, "speech_no_model",
		"There is no model at this path. It is a file whose name begins with ggml and ends in .bin.")
	failSpeechAddress = failure.New(http.StatusUnprocessableEntity, "speech_address_invalid",
		"This is not the address of a service. It begins with https://, or with http:// when it is on this computer.")
	failSpeechModelName = failure.New(http.StatusUnprocessableEntity, "speech_model_missing",
		"Enter the name of the model that the service should use.")
)

// The answers to somebody who speaks in place of typing.
var dictationFailures = map[speech.Problem]failure.Failure{
	speech.Nobody: failure.New(http.StatusConflict, "dictation_nobody",
		"Nothing is chosen that writes down what you say. Choose it in the settings, under Recording."),
	speech.NoProgram: failure.New(http.StatusConflict, "dictation_no_program",
		"The program whisper-cli is not where it was. Correct it in the settings, under Recording."),
	speech.NoModel: failure.New(http.StatusConflict, "dictation_no_model",
		"No model is chosen, or its file is gone. Choose one in the settings, under Recording."),
	speech.Unreachable: failure.New(http.StatusBadGateway, "dictation_unreachable",
		"The service that writes down what you say does not answer. Try again later."),
	speech.Refused: failure.New(http.StatusUnprocessableEntity, "dictation_refused",
		"The service does not accept the key. Enter it again in the settings, under Recording."),
	speech.NotThere: failure.New(http.StatusUnprocessableEntity, "dictation_not_there",
		"The service does not know this address or this model. Correct it in the settings, under Recording."),
	speech.Limited: failure.New(http.StatusTooManyRequests, "dictation_limited",
		"The service takes no more for now, or the account is used up."),
	speech.TookLong: failure.New(http.StatusGatewayTimeout, "dictation_too_long",
		"It took too long to write down what you said."),
	speech.Unfit: failure.New(http.StatusUnprocessableEntity, "dictation_unfit",
		"The service does not take this sound. Check the model in the settings, under Recording."),
	speech.Silent: failure.New(http.StatusUnprocessableEntity, "dictation_silent",
		"Nothing was heard. Check that the right microphone is chosen and not muted."),
	speech.Failed: failure.New(http.StatusInternalServerError, "dictation_failed",
		"What you said could not be written down. The server log has the reason."),
}

// speechRoutes answers the console about who writes down what is said.
type speechRoutes struct {
	choice *speech.Choice
}

// speechSettings is what is chosen, and what can be.
//
//ts:export SpeechSettings
type speechSettings struct {
	By       speech.By     `json:"by"`
	Language string        `json:"language"` // as in "en"; empty when it is found out
	Keep     speech.Keep   `json:"keep"`
	Program  speechProgram `json:"program"`
	Service  speechService `json:"service"`
	// Problem is why nothing can be written down as it is chosen now.
	Problem speech.Problem `json:"problem,omitempty"`
}

// speechProgram is whisper-cli on this computer.
//
//ts:export SpeechProgram
type speechProgram struct {
	Path   string         `json:"path"`   // empty for the one that is found
	Found  string         `json:"found"`  // empty when there is none
	Model  string         `json:"model"`  // the file that is chosen
	Models []speech.Model `json:"models"` // that are found
}

// speechService is a service without its key.
//
//ts:export SpeechService
type speechService struct {
	Address string `json:"address"` // empty when there is none
	Model   string `json:"model"`
	HasKey  bool   `json:"has_key"`
}

// GetSpeech handles GET /api/speech.
func (s speechRoutes) GetSpeech(w http.ResponseWriter, r *http.Request) {
	settings, err := s.choice.Settings()
	if err != nil {
		failSpeechNotRead.Answer(w, r, err)
		return
	}
	service, err := s.choice.Service()
	if err != nil {
		failSpeechNotRead.Answer(w, r, err)
		return
	}
	answer := speechSettings{
		By: settings.By, Language: settings.Language, Keep: settings.Keep,
		Program: speechProgram{Path: settings.Program, Model: settings.Model},
		Service: speechService{Address: service.Address, Model: service.Model, HasKey: service.Key != ""},
	}
	answer.Program.Found, answer.Program.Models = speech.Found(settings)
	if _, _, err := s.choice.Listener(); err != nil {
		answer.Problem = speech.ProblemOf(err)
	}
	reply.JSON(w, http.StatusOK, answer)
}

// answer answers a request that changes something with what there is afterwards.
func (s speechRoutes) answer(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		s.GetSpeech(w, r)
		return
	}
	for known, f := range map[error]failure.Failure{
		speech.ErrChoice: failSpeechChoice, speech.ErrLanguage: failSpeechLanguage, speech.ErrProgram: failSpeechNoProgram,
		speech.ErrModel: failSpeechNoModel, speech.ErrAddress: failSpeechAddress, speech.ErrNoModel: failSpeechModelName,
	} {
		if errors.Is(err, known) {
			f.Answer(w, r, err)
			return
		}
	}
	failSpeechNotSaved.Answer(w, r, err)
}

// updateSpeechRequest is what changes. The rest stays.
type updateSpeechRequest struct {
	By       *speech.By   `json:"by"`
	Program  *string      `json:"program"`
	Model    *string      `json:"model"`
	Language *string      `json:"language"`
	Keep     *speech.Keep `json:"keep"`
}

// UpdateSpeech handles PATCH /api/speech.
func (s speechRoutes) UpdateSpeech(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[updateSpeechRequest](w, r)
	if !ok {
		return
	}
	s.answer(w, r, s.choice.Change(func(now *speech.Settings) {
		set(&now.By, req.By)
		set(&now.Program, req.Program)
		set(&now.Model, req.Model)
		set(&now.Language, req.Language)
		set(&now.Keep, req.Keep)
	}))
}

// set gives a field its new value when there is one.
func set[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// SetSpeechService handles PUT /api/speech/service. The key is a secret and is in no
// answer.
func (s speechRoutes) SetSpeechService(w http.ResponseWriter, r *http.Request) {
	req, ok := failure.Decode[struct {
		Address string  `json:"address"`
		Model   string  `json:"model"`
		Key     *string `json:"key"` // left out to keep the one of the same address
	}](w, r)
	if !ok {
		return
	}
	s.answer(w, r, s.choice.SetService(req.Address, req.Model, req.Key))
}

// ForgetSpeechService handles DELETE /api/speech/service.
func (s speechRoutes) ForgetSpeechService(w http.ResponseWriter, r *http.Request) {
	s.answer(w, r, s.choice.ForgetService())
}

// dictation is what somebody said.
//
//ts:export Dictation
type dictation struct {
	Text string `json:"text"`
}

// Dictate handles POST /api/speech. The sound is in memory, and with whisper-cli in a
// folder of its own until it was read.
func (s speechRoutes) Dictate(w http.ResponseWriter, r *http.Request) {
	samples, ok := failure.ReadBody(w, r)
	if !ok {
		return
	}
	listener, hint, err := s.choice.Listener()
	if err != nil {
		dictationFailures[speech.ProblemOf(err)].Answer(w, r, err)
		return
	}
	text, err := speech.Text(r.Context(), listener, speech.WaveOf(samples), hint)
	if err != nil {
		dictationFailures[speech.ProblemOf(err)].Answer(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, dictation{Text: text})
}
