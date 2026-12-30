// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/headline"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// The files of a note.
const (
	textFile       = "note.md"
	recordFile     = "note.json"
	transcriptFile = "transcript.md"
)

var (
	// ErrNotFound is the answer for a note that is not there.
	ErrNotFound = errors.New("there is no such note")
	// ErrRecord is a note.json that cannot be read. It is left as it is, because
	// somebody may have edited it, so nothing that is kept there can change.
	ErrRecord = errors.New("note.json cannot be read")
)

// ErrChanged refuses a save that did not start from what is there now.
type ErrChanged struct {
	Now Note
}

func (*ErrChanged) Error() string { return "the note is not the version that was read" }

// A Folder has the notes of one workspace. Two of the same folder may be used at once.
type Folder struct {
	dir string
}

// In returns the notes that are in dir, which need not exist.
func In(dir string) Folder { return Folder{dir: dir} }

// Of returns the notes of the workspace whose data are in the folder data.
func Of(data string) Folder { return In(filepath.Join(data, "notes")) }

// changing makes reading a note and writing it again one step. The files are small,
// so all notes share it.
var changing sync.Mutex

// New is what a note begins with. Everything in it can be left out.
type New struct {
	Title string
	Text  string
	At    time.Time // when it was said; zero is now
	// Project is the one that it belongs to.
	Project string
	// People are those who took part. Who speaks in the transcript is added.
	People     []string
	Event      *calendar.Event
	Transcript []Line

	shared *Sharing
}

// Create makes a note.
func (f Folder) Create(n New) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	return f.create(n)
}

func (f Folder) create(n New) (Note, error) {
	if n.At.IsZero() {
		n.At = time.Now()
	}
	id, err := f.claim(n.Title, n.At)
	if err != nil {
		return Note{}, err
	}
	if err := f.begin(id, n); err != nil {
		_ = os.RemoveAll(filepath.Join(f.dir, id)) // what is left has no text and is not listed
		return Note{}, err
	}
	f.renewIndex()
	return f.read(id)
}

// begin writes the files of a new note.
func (f Folder) begin(id string, n New) error {
	record := Record{At: n.At.Truncate(time.Second), Project: n.Project, People: withPeople(nil, n.People...), Event: n.Event, Proposals: []Proposal{}, Shared: n.shared}
	if err := f.addLines(id, &record, n.Transcript); err != nil {
		return err
	}
	if err := f.writeRecord(id, record); err != nil {
		return err
	}
	return f.write(id, textFile, join(n.Title, n.Text))
}

// ForEvent returns the note of an event, and makes one with its title, its time and its
// people when there is none. A note that is there already follows the event until it has
// something of it: it can have been made for a brief, before the event was moved.
func (f Folder) ForEvent(e calendar.Event) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.all()
	if err != nil {
		return Note{}, err
	}
	if k := slices.IndexFunc(all, func(n Note) bool { return n.Event != nil && n.Event.Is(e) }); k >= 0 {
		return f.follow(all[k], e)
	}
	return f.create(New{Title: e.Title, At: e.Start, People: namesOf(e.People), Event: &e})
}

// follow gives a note the event as it is now.
func (f Folder) follow(n Note, e calendar.Event) (Note, error) {
	happened := n.WriteUp.State != NotWritten || n.Transcript || n.Sound.State != NoSound
	if happened || reflect.DeepEqual(*n.Event, e) {
		return n, nil
	}
	n.At, n.Event, n.People = e.Start.Truncate(time.Second), &e, withPeople(n.People, namesOf(e.People)...)
	if err := f.writeRecord(n.ID, n.Record); err != nil {
		return Note{}, err
	}
	f.renewIndex()
	return n, nil
}

// namesOf returns how to call the people of an event, without those who do not come.
func namesOf(people []calendar.Person) []string {
	names := make([]string, 0, len(people))
	for _, p := range people {
		if p.Answer != calendar.Declined {
			names = append(names, cmp.Or(p.Name, p.Email))
		}
	}
	return names
}

// Read returns a note.
func (f Folder) Read(id string) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	return f.read(id)
}

// Save replaces the title and the text of a note. version is that of the note it was
// made from; when there is another one now, the answer is an [*ErrChanged] with it.
//
// A write-up is no reason for that: what was typed before and while the agent wrote
// belongs below it, so a save from that time gets there.
func (f Folder) Save(id, title, text, version string) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	now, err := f.read(id)
	if err != nil {
		return Note{}, err
	}
	switch up := now.WriteUp; {
	case version == now.Version:
		if title == now.Title && strings.TrimSpace(text) == now.Text {
			return now, nil
		}
	case version != "" && version == up.Before && now.Version == up.After:
		if versionOf(join(title, text)) == version {
			return now, nil
		}
		written, _ := now.parts()
		_, typed := cutMine(text)
		title, text = cmp.Or(title, now.Title), withMine(written, typed)
		now.WriteUp.After = versionOf(join(title, text))
		if err := f.writeRecord(id, now.Record); err != nil {
			return Note{}, err
		}
	default:
		return Note{}, &ErrChanged{Now: now}
	}
	if err := f.write(id, textFile, join(title, text)); err != nil {
		return Note{}, err
	}
	f.renewIndex()
	return f.read(id)
}

// MoveToProject has a note belong to another project.
func (f Folder) MoveToProject(id, to string) error {
	_, err := f.change(id, func(n *Note) error {
		n.Project = to
		return nil
	})
	return err
}

// Delete removes a note with all of its files. A copy goes when it is not shared any more.
func (f Folder) Delete(id string) error {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return err
	}
	if n.IsCopy() {
		return ErrNotYours
	}
	return f.remove(id)
}

// DeleteEmpty removes a note into which nobody has put anything, and leaves every other one.
// Whoever leaves such a note cannot know whether somebody writes in it in another window.
func (f Folder) DeleteEmpty(id string) error {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil || !n.Empty {
		return err
	}
	return f.remove(id)
}

func (f Folder) remove(id string) error {
	if err := os.RemoveAll(filepath.Join(f.dir, id)); err != nil {
		return fmt.Errorf("delete the note %s: %w", id, err)
	}
	f.renewIndex()
	return nil
}

// change reads the record of a note, has fn change it, and writes it again unless fn
// fails.
func (f Folder) change(id string, fn func(*Note) error) (Note, error) {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return Note{}, err
	}
	if err := fn(&n); err != nil {
		return n, err
	}
	n.derive()
	return n, f.writeRecord(id, n.Record)
}

// all reads every note, the latest first. What cannot be read is left out and logged.
func (f Folder) all() ([]Note, error) { return f.having(func(string) bool { return true }) }

// having is all for the notes whose ID is wanted.
func (f Folder) having(wanted func(id string) bool) ([]Note, error) {
	entries, err := folderlist.Read(f.dir)
	if err != nil {
		return nil, fmt.Errorf("list the notes: %w", err)
	}
	notes := []Note{}
	for _, e := range entries {
		if !wanted(e.Name()) {
			continue
		}
		n, err := f.read(e.Name())
		switch {
		case errors.Is(err, ErrNotFound):
			continue
		case err != nil:
			logger.Store.Warn("a note is left out of the list", "note", e.Name(), "error", err)
			continue
		}
		notes = append(notes, n)
	}
	slices.SortFunc(notes, func(a, b Note) int { return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.ID, a.ID)) })
	return notes, nil
}

// has reports whether id is the name of a folder with a note.
func (f Folder) has(id string) bool {
	if id == "" || id[0] == '.' || strings.ContainsAny(id, `/\:`) {
		return false
	}
	for _, file := range []string{textFile, recordFile} {
		if info, err := os.Stat(filepath.Join(f.dir, id, file)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// read returns a note as its files are now.
func (f Folder) read(id string) (Note, error) {
	if !f.has(id) {
		return Note{}, ErrNotFound
	}
	content, err := f.load(id, textFile)
	if err != nil {
		return Note{}, err
	}
	n := Note{ID: id, Version: versionOf(content)}
	n.Title, n.Text = split(content)
	data, err := f.load(id, recordFile)
	if err != nil {
		return Note{}, err
	}
	if data != "" && json.Unmarshal([]byte(data), &n.Record, jsonopt.Read) != nil {
		n.Record, n.Broken = Record{}, true
	}
	n.complete()
	if n.Shared != nil && !f.has(n.Shared.Kept) {
		n.Shared.Kept = "" // the person has deleted it
	}
	if n.At.IsZero() {
		n.At = f.dateOf(id)
	}
	info, err := os.Stat(filepath.Join(f.dir, id, transcriptFile))
	n.Transcript = err == nil && info.Size() > 0
	n.derive()
	return n, nil
}

// dateOf returns the day in the name of a folder that somebody made by hand, else when
// its text was changed.
func (f Folder) dateOf(id string) time.Time {
	if len(id) >= len(time.DateOnly) {
		if day, err := time.ParseInLocation(time.DateOnly, id[:len(time.DateOnly)], time.Local); err == nil {
			return day
		}
	}
	if info, err := os.Stat(filepath.Join(f.dir, id, textFile)); err == nil {
		return info.ModTime()
	}
	return time.Time{}
}

// load returns the content of a file of a note, which is empty when there is none.
func (f Folder) load(id, file string) (string, error) {
	data, err := wholefile.Read(filepath.Join(f.dir, id, file))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read %s of the note %s: %w", file, id, err)
	}
	return string(data), nil
}

func (f Folder) write(id, file, content string) error {
	if err := wholefile.Write(filepath.Join(f.dir, id, file), []byte(content), 0o600); err != nil {
		return fmt.Errorf("write %s of the note %s: %w", file, id, err)
	}
	return nil
}

func (f Folder) writeRecord(id string, r Record) error {
	if data, err := f.load(id, recordFile); err != nil {
		return err
	} else if data != "" {
		if err := json.Unmarshal([]byte(data), &Record{}, jsonopt.Read); err != nil {
			return fmt.Errorf("%w: %w", ErrRecord, err)
		}
	}
	if err := wholefile.WriteJSON(filepath.Join(f.dir, id, recordFile), r, 0o600); err != nil {
		return fmt.Errorf("write %s of the note %s: %w", recordFile, id, err)
	}
	return nil
}

// claim makes the folder for a note with this title, with a number behind its name
// when there is one already.
func (f Folder) claim(title string, at time.Time) (string, error) {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return "", fmt.Errorf("make the folder for notes: %w", err)
	}
	name := at.Local().Format(time.DateOnly) + "-" + cmp.Or(headline.FileName(title), "note")
	id := name
	for n := 2; ; n++ {
		err := os.Mkdir(filepath.Join(f.dir, id), 0o700)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("make the folder of a note: %w", err)
		}
		id = fmt.Sprintf("%s-%d", name, n)
	}
}
