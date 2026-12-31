// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package migrate brings what earlier versions have stored into the present form.
//
// No other package knows those forms, and it has to run before one of them reads what is
// stored. Every step looks at what is in a file and not at the version that wrote it, so
// that it can be cut short and done again.
//
// The steps write fields by their names and do not use the types of the packages that read
// them. When a type changes later, format grows, and a step of its own goes from this form
// to that one.
package migrate

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/running"
)

// format is the number of the present form.
const format = organizationsForm

// numberFile says which form a folder has. The tasks can be in another folder than the rest,
// and in another one at each start, so they have a number of their own.
const numberFile = "format.json"

type number struct {
	Format int `json:"format"`
}

// ErrNewer is that a later version of Wallfacer has used the folder.
var ErrNewer = errors.New("a newer version of Wallfacer has used this folder; update this one")

// ErrInUse is that another Wallfacer uses the folder while something in it has to change.
var ErrInUse = errors.New("another Wallfacer uses this folder; stop it, then try again")

// Run brings what is stored at a place into the present form. When it has that already, this
// is the reading of a few small files. A fault is no reason to go on: the rest of the server
// cannot read an earlier form.
func Run(p backup.Place) error {
	m, err := at(p)
	if err != nil {
		return err
	}
	if err := m.begin(); err != nil {
		return err
	}
	return m.run(m.parts())
}

// Organizations converts only which organizations this computer has joined, for the commands
// that read nothing else.
func Organizations(p backup.Place) error {
	m, err := at(p)
	if err != nil {
		return err
	}
	return m.run([]part{m.organizations()})
}

func (m *migration) run(parts []part) error {
	due, err := m.due(parts)
	if err != nil || len(due) == 0 {
		return err
	}
	lock, err := folderlock.Replace(m.Config)
	if errors.Is(err, folderlock.ErrInUse) {
		return fmt.Errorf("%s: %w", m.Config, ErrInUse)
	}
	if err != nil {
		logger.Main.Warn("nothing keeps another Wallfacer from using the folder meanwhile", "error", err)
	}
	defer lock.Close()
	for _, part := range due {
		if err := part.convert(); err != nil {
			return fmt.Errorf("bring %s into the form of this version: %w", part.name, err)
		}
	}
	m.tell()
	return nil
}

// Due reports whether something at a place still has an earlier form.
func Due(p backup.Place) (bool, error) {
	m, err := at(p)
	if err != nil {
		return false, err
	}
	due, err := m.due(m.parts())
	return len(due) > 0, err
}

// migration is one run at one place.
type migration struct {
	backup.Place
	// config and data keep what was replaced in each of the two folders.
	config, data *aside
}

func at(p backup.Place) (*migration, error) {
	for _, path := range []*string{&p.Config, &p.Data, &p.EnvFile} {
		whole, err := filepath.Abs(*path)
		if err != nil {
			return nil, err
		}
		*path = whole
	}
	stamp := time.Now().Format("20060102-150405")
	m := &migration{Place: p, config: newAside(p.Config, stamp)}
	m.data = m.config
	if in, err := filepath.Rel(p.Config, p.Data); err != nil || !filepath.IsLocal(in) {
		m.data = newAside(p.Data, stamp)
	}
	return m, nil
}

// A part is converted when it is due, without regard to the others.
type part struct {
	name    string
	isDue   func() (bool, error)
	convert func() error
}

func (m *migration) parts() []part {
	return []part{
		{"the chats and the workspaces", m.hasEarlierFolder, m.convertFolder},
		{"the tasks", m.hasEarlierTasks, m.convertData},
		// These are of the env file or beside it, which can be another one at each start. The
		// keys are first, because they say which account the agents use.
		{"the keys", m.isWrongInKeyring, m.cleanKeyring},
		{"the settings", m.hasEarlierSettings, m.convertSettings},
		{"the drawings", m.hasSingleDrawings, m.convertDrawings},
		m.organizations(),
	}
}

func (m *migration) organizations() part {
	return part{"the organizations", m.hasOneServer, m.convertServer}
}

// due returns those of the parts that have an earlier form. A folder that is not there has
// none.
func (m *migration) due(parts []part) ([]part, error) {
	if _, err := os.Stat(m.Config); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var due []part
	for _, part := range parts {
		is, err := part.isDue()
		if err != nil {
			return nil, err
		}
		if is {
			due = append(due, part)
		}
	}
	return due, nil
}

// begin says of each folder that holds nothing yet that it has the present form. Nothing in
// it has to change, so another Wallfacer that uses the rest is no obstacle: one can be started
// beside it with tasks of its own.
func (m *migration) begin() error {
	if _, err := os.Stat(m.Config); errors.Is(err, fs.ErrNotExist) {
		return nil // nobody has used Wallfacer here
	}
	if isNew, err := m.isNew(); err != nil {
		return err
	} else if isNew {
		if err := setNumber(m.Config); err != nil {
			return err
		}
	}
	if isNew, err := isEmpty(m.Data); err != nil || !isNew {
		return err
	}
	if err := os.MkdirAll(m.Data, 0o755); err != nil {
		return err
	}
	return setNumber(m.Data)
}

func (m *migration) hasEarlierFolder() (bool, error) {
	if isNew, err := m.isNew(); err != nil || isNew {
		return false, err
	}
	return isBehind(m.Config)
}

// isNew reports whether nobody has worked with the folder yet. The settings are converted by
// themselves, and a person can write them before the first start.
func (m *migration) isNew() (bool, error) {
	if noTasks, err := isEmpty(m.Data); err != nil || !noTasks {
		return false, err
	}
	return isEmpty(m.Config, m.EnvFile, m.Data)
}

// isEmpty reports whether nothing is in a folder besides some paths, or it is not there. A
// server says that it has the folder, or that it has moved it, before anything is converted, and
// that is no content.
func isEmpty(dir string, besides ...string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	about := []string{running.Name, folderlock.Name, homefolder.MovedFile}
	return !slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return !slices.Contains(about, e.Name()) && !slices.Contains(besides, filepath.Join(dir, e.Name()))
	}), err
}

func isBehind(dir string) (bool, error) {
	is, err := formOf(dir)
	return is < format, err
}

// formOf returns the number of the form that a folder has, which is 0 for one from before
// there were numbers.
func formOf(dir string) (int, error) {
	raw, err := wholefile.Read(filepath.Join(dir, numberFile))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	var is number
	if err == nil {
		err = json.Unmarshal(raw, &is, jsonopt.Read)
	}
	if err != nil {
		return 0, fmt.Errorf("read which form %s has: %w", dir, err)
	}
	if is.Format > format {
		return 0, fmt.Errorf("%s: %w", dir, ErrNewer)
	}
	return is.Format, nil
}

func setNumber(dir string) error {
	return wholefile.WriteJSON(filepath.Join(dir, numberFile), number{format}, 0o644)
}

func (m *migration) convertFolder() error {
	was, err := formOf(m.Config)
	if err != nil {
		return err
	}
	for _, step := range []struct {
		to int // the form that the step leads to
		do func() error
	}{
		{1, m.deleteBorrowedTokens}, {1, m.convertChats}, {1, m.convertWorkspaces},
		{2, m.convertChecks},
		{3, m.convertSetups},
		{4, m.convertSwitches},
		{reviewsForm, m.convertReviews},
		{inboxForm, m.convertInbox},
		{organizationsForm, m.convertOrganizations}, {organizationsForm, m.deleteCookieKey},
	} {
		if step.to <= was {
			continue
		}
		if err := step.do(); err != nil {
			return err
		}
	}
	return setNumber(m.Config)
}

// deleteBorrowedTokens deletes the tokens of GitHub that version 0.8 had from latere.ai.
// They open an account, so they are not kept. In a folder that no Wallfacer has worked with, what is
// called like that belongs to another program.
func (m *migration) deleteBorrowedTokens() error {
	if !homefolder.IsUsed(m.Config) {
		return nil
	}
	return os.RemoveAll(filepath.Join(m.Config, "github"))
}

// deleteCookieKey deletes the key of the cookies in which browsers had their own sign-ins. The one
// sign-in of the computer has taken their place.
func (m *migration) deleteCookieKey() error {
	if !homefolder.IsUsed(m.Config) { // see deleteBorrowedTokens
		return nil
	}
	return os.RemoveAll(filepath.Join(m.Config, "cookie-key"))
}

// tell says where the files from before are, when there were some.
func (m *migration) tell() {
	for _, a := range []*aside{m.config, m.data} {
		if a.used.Load() {
			logger.Main.Info("what an earlier version has stored is in the form of this one now", "before", a.dir)
		}
		if m.config == m.data {
			return
		}
	}
}
