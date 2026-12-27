// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package attachment keeps the files that a person gives to an agent.
//
// A file is there before what it is for: it waits in the workspace ([Waiting])
// until a task or a chat takes it into its own folder ([Folder]). It goes there as
// a hard link, so each owner has the file for itself and its content is on the
// disk once. That content never changes.
package attachment

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
)

const (
	// MostFiles is how many files can go with one text.
	MostFiles = 20
	// MostBytes is how large each of them can be.
	MostBytes = 25 << 20
	// keptFor is how long a file waits that nobody sends.
	keptFor = 7 * 24 * time.Hour
	// folderName is what the folder is called, of the workspace and of an owner.
	folderName = "files"
)

// ErrGone is returned for a file that is not there, or not any more.
var ErrGone = errors.New("the file is not there")

// A File is one that a person has given to an agent.
//
//ts:export AttachedFile
type File struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Size int64     `json:"size"`
	// Type is what a browser is told that it is.
	Type string `json:"type"`
}

// A Source is a file and where its content is.
type Source struct {
	File
	path string
}

// Open opens the content.
func (s Source) Open() (*os.File, error) { return os.Open(s.path) }

// Waiting is the folder of the files that belong to nothing yet, one folder for
// each of them.
type Waiting string

// WaitingIn returns the files that wait in a workspace.
func WaitingIn(dataDir string) Waiting { return Waiting(filepath.Join(dataDir, folderName)) }

// Keep reads a file that a person has chosen. An error of the reader comes back
// as it is, and nothing is kept then.
func (w Waiting) Keep(name string, content io.Reader) (File, error) {
	id := uuid.New()
	dir := filepath.Join(string(w), id.String())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return File{}, err
	}
	if err := write(filepath.Join(dir, cleanName(name)), content); err != nil {
		return File{}, errors.Join(err, os.RemoveAll(dir))
	}
	kept, err := w.Find(id)
	return kept.File, err
}

// Take keeps a file under the ID that it has got on another computer. Whoever takes it at
// the same time gets the same one.
func (w Waiting) Take(id uuid.UUID, name string, content io.Reader) (Source, error) {
	kept, err := w.Keep(name, content)
	if err != nil {
		return Source{}, err
	}
	as := filepath.Join(string(w), kept.ID.String())
	moved := os.Rename(as, filepath.Join(string(w), id.String()))
	found, err := w.Find(id)
	if moved == nil {
		return found, err
	}
	if removed := os.RemoveAll(as); err != nil || removed != nil {
		return Source{}, errors.Join(moved, removed)
	}
	return found, nil
}

// write makes a new file that nobody writes to again.
func write(path string, content io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, content)
	return errors.Join(err, f.Close())
}

// Find returns a file that waits, or [ErrGone].
func (w Waiting) Find(id uuid.UUID) (Source, error) {
	dir := filepath.Join(string(w), id.String())
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(entries) != 1 {
		return Source{}, ErrGone
	}
	if err != nil {
		return Source{}, err
	}
	found, err := look(filepath.Join(dir, entries[0].Name()))
	found.ID = id
	return found, err
}

// Describe returns what is to be known of a file from its content.
func Describe(id uuid.UUID, name string, content []byte) (File, error) {
	of, err := typeOf(name, bytes.NewReader(content))
	return File{ID: id, Name: cleanName(name), Size: int64(len(content)), Type: of}, err
}

// look finds out about a file by its content.
func look(path string) (Source, error) {
	s := Source{Name: filepath.Base(path), path: path}
	f, err := s.Open()
	if errors.Is(err, fs.ErrNotExist) {
		return Source{}, ErrGone
	}
	if err != nil {
		return Source{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return Source{}, err
	}
	if info.IsDir() {
		return Source{}, ErrGone
	}
	s.Size = info.Size()
	s.Type, err = typeOf(s.Name, f)
	return s, err
}

// Sweep removes the files that have waited too long at that moment. Those that
// were sent stay with what they were sent with.
func (w Waiting) Sweep(now time.Time) error {
	entries, err := os.ReadDir(string(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, entry := range entries {
		info, statErr := entry.Info()
		if statErr != nil || now.Sub(info.ModTime()) < keptFor {
			continue // another one may have removed it at the same time
		}
		err = errors.Join(err, os.RemoveAll(filepath.Join(string(w), entry.Name())))
	}
	return err
}

// Folder is where a task or a chat has its files.
type Folder string

// FolderIn returns the folder for the files of what has its data in dir.
func FolderIn(dir string) Folder { return Folder(filepath.Join(dir, folderName)) }

// Path is where a file of the folder is. It is absolute when the folder is.
func (f Folder) Path(file File) string { return filepath.Join(string(f), file.Name) }

// Find returns the file of this name, without the ID that it had when it waited, or
// [ErrGone]. The name can come from anybody.
func (f Folder) Find(name string) (Source, error) {
	if !filepath.IsLocal(name) {
		return Source{}, ErrGone
	}
	return look(filepath.Join(string(f), name))
}

// Source returns a file of the folder, for another folder to take.
func (f Folder) Source(file File) Source { return Source{File: file, path: f.Path(file)} }

// Add takes the files into the folder, all of them or none, and returns them as
// they are called there.
func (f Folder) Add(sources []Source) ([]File, error) {
	if len(sources) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(string(f), 0o755); err != nil {
		return nil, err
	}
	added := make([]File, 0, len(sources))
	for _, source := range sources {
		file, err := f.add(source)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("take the file %q: %w", source.Name, err), f.Remove(added))
		}
		added = append(added, file)
	}
	return added, nil
}

// add finds a free name by taking it, because two requests can add at once.
func (f Folder) add(source Source) (File, error) {
	file := source.File
	for n := 2; ; n++ {
		err := linkOrCopy(source.path, f.Path(file))
		if !errors.Is(err, fs.ErrExist) {
			return file, err
		}
		ending := filepath.Ext(source.Name)
		file.Name = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(source.Name, ending), n, ending)
	}
}

func linkOrCopy(from, to string) error {
	err := os.Link(from, to)
	if err == nil || errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// The disk has no links, or the two are not on the same one.
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	if err = write(to, in); err != nil && !errors.Is(err, fs.ErrExist) {
		err = errors.Join(err, os.Remove(to))
	}
	return err
}

// Remove removes files from the folder. One that is not there is no error.
func (f Folder) Remove(files []File) error {
	var errs error
	for _, file := range files {
		if err := os.Remove(f.Path(file)); !errors.Is(err, fs.ErrNotExist) {
			errs = errors.Join(errs, err)
		}
	}
	return errs
}

// Tell returns the text for an agent, and after it which files came with it.
func (f Folder) Tell(text string, files []File) string {
	if len(files) == 0 {
		return text
	}
	dir, err := filepath.Abs(string(f)) // an agent works in another folder than this program
	if err != nil {
		logger.Store.Warn("an agent is not told of the files that it was given", "folder", string(f), "error", err)
		return text
	}
	var told strings.Builder
	if text = strings.TrimSpace(text); text != "" {
		told.WriteString(text + "\n\n")
	}
	told.WriteString("These files came with this message. Read them where they are, and change nothing in them:\n")
	for _, file := range files {
		told.WriteString("\n- " + Folder(dir).Path(file))
	}
	return told.String()
}
