// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// By is who writes down what is said.
//
//ts:export SpeechBy
type By string

// Those who can. ByNobody keeps a recording until the person chooses.
const (
	ByNobody  By = "nobody"
	ByProgram By = "program" // whisper-cli on this computer
	ByService By = "service"
)

// Keep is how long the sound of a note stays after its transcript is there.
//
//ts:export SoundKeep
type Keep string

// How long. Sound that was not written down is kept with each of them.
const (
	KeepNot   Keep = "not"
	KeepWeek  Keep = "week"
	KeepMonth Keep = "month"
	KeepNote  Keep = "note" // as long as the note
)

// Until is when sound that is complete at present has to be gone, or nil when that is up
// to the person.
func (k Keep) Until(now time.Time) *time.Time {
	switch k {
	case KeepNote:
		return nil
	case KeepWeek:
		now = now.AddDate(0, 0, 7)
	case KeepMonth:
		now = now.AddDate(0, 0, 30)
	}
	return &now
}

// Settings is what a person chose. Program is empty for the one on the path, and
// Language for one that is found out.
type Settings struct {
	By       By     `json:"by"`
	Program  string `json:"program,omitempty"`
	Model    string `json:"model,omitempty"` // the file of the model of whisper-cli
	Language string `json:"language,omitempty"`
	Keep     Keep   `json:"keep"`
}

func (s Settings) withDefaults() Settings {
	if s.By == "" {
		s.By = ByNobody
	}
	if s.Keep == "" {
		s.Keep = KeepNot
	}
	return s
}

// Why settings are not taken.
var (
	ErrChoice   = errors.New("speech: not one of the choices")
	ErrProgram  = errors.New("speech: no program is there")
	ErrModel    = errors.New("speech: no model is there")
	ErrLanguage = errors.New("speech: not a language")
	ErrNoModel  = errors.New("speech: the service has no name of a model")
)

var language = regexp.MustCompile(`^[a-z]{2,3}$`)

func (s Settings) check() error {
	switch {
	case !slices.Contains([]By{ByNobody, ByProgram, ByService}, s.By),
		!slices.Contains([]Keep{KeepNot, KeepWeek, KeepMonth, KeepNote}, s.Keep):
		return ErrChoice
	case s.Program != "" && !isFile(s.Program):
		return ErrProgram
	case s.Model != "" && !isFile(s.Model):
		return ErrModel
	case s.Language != "" && !language.MatchString(s.Language):
		return ErrLanguage
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && filepath.IsAbs(path) && info.Mode().IsRegular()
}

// A Keeper keeps a secret of the person.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}

// Choice keeps what the person chose.
type Choice struct {
	settings jsonfile.Kept[Settings]
	service  Keeper
	dir      string // for sound that whisper-cli reads
	changed  func() // is nil when nobody wants to know
}

// New returns the choice that the file has. service keeps the service with its key, and
// dir is a folder that nobody else uses. What a server left there that was stopped at
// work is removed.
func New(file string, service Keeper, dir string) *Choice {
	if err := os.RemoveAll(dir); err != nil {
		logger.Main.Warn("sound of an earlier transcription is still there", "folder", dir, "error", err)
	}
	return &Choice{settings: jsonfile.Kept[Settings]{Path: file}, service: service, dir: dir}
}

// OnChange has fn called after each change. It is called before anybody else uses the choice.
func (c *Choice) OnChange(fn func()) { c.changed = fn }

func (c *Choice) tellChange(err error) error {
	if err == nil && c.changed != nil {
		c.changed()
	}
	return err
}

// Settings returns what is chosen.
func (c *Choice) Settings() (Settings, error) {
	s, err := c.settings.View()
	return s.withDefaults(), err
}

// Change saves what fn makes of the settings.
func (c *Choice) Change(fn func(*Settings)) error {
	return c.tellChange(c.settings.Change(func(s Settings) (Settings, error) {
		s = s.withDefaults()
		fn(&s)
		return s, s.check()
	}))
}

// Service returns the service that is saved, or one without an address.
func (c *Choice) Service() (Service, error) {
	raw, err := c.service.Load()
	if raw == "" || err != nil {
		return Service{}, err
	}
	var s Service
	if err := json.Unmarshal([]byte(raw), &s, jsonopt.Read); err != nil {
		return Service{}, errors.New("speech: the saved service cannot be read") // the cause can have the key in it
	}
	return s, nil
}

// SetService saves a service in place of the one before. Without a new key the one that
// is saved goes on to count, but only for the address that it was given for: whoever is
// at another one must not get it.
func (c *Choice) SetService(address, model string, key *string) error {
	address, err := parseAddress(address)
	if err != nil {
		return err
	}
	s := Service{Address: address, Model: strings.TrimSpace(model)}
	if s.Model == "" {
		return ErrNoModel
	}
	if key != nil {
		s.Key = strings.TrimSpace(*key)
	} else {
		old, err := c.Service()
		if err != nil {
			return err
		}
		if old.Address == address {
			s.Key = old.Key
		}
	}
	raw, err := json.Marshal(s, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("speech: save the service: %w", err)
	}
	return c.tellChange(c.service.Save(string(raw)))
}

// ForgetService removes the service with its key. Nobody writes down any more when it
// was the one that did.
func (c *Choice) ForgetService() error {
	if err := c.Change(func(s *Settings) {
		if s.By == ByService {
			s.By = ByNobody
		}
	}); err != nil {
		return err
	}
	return c.service.Delete()
}

// Listener returns who writes down what is said, with the language that the person
// speaks as a hint. It is an [*Error] when nobody can.
func (c *Choice) Listener() (Listener, Hint, error) {
	s, err := c.Settings()
	if err != nil {
		return nil, Hint{}, err
	}
	hint := Hint{Language: s.Language}
	switch s.By {
	case ByProgram:
		path := s.Program
		if path == "" {
			if path, err = exec.LookPath(ProgramName); err != nil {
				return nil, hint, problem(NoProgram, "find %s: %w", ProgramName, err)
			}
		}
		if !isFile(path) {
			return nil, hint, problem(NoProgram, "%w: %s", ErrProgram, path)
		}
		if !isFile(s.Model) {
			return nil, hint, problem(NoModel, "%w: %q", ErrModel, s.Model)
		}
		return program{path: path, model: s.Model, dir: c.dir}, hint, nil
	case ByService:
		service, err := c.Service()
		if err != nil {
			return nil, hint, err
		}
		if service.Address == "" {
			return nil, hint, problem(NoAddress, "the service has no address")
		}
		return service, hint, nil
	}
	return nil, hint, problem(Nobody, "nobody is chosen")
}
