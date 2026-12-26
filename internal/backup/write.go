// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package backup saves what Wallfacer keeps on this computer in one file, and puts it
// back.
//
// What is in it, why, and how both stay correct while a server runs or a disk is full is
// in specs/local/backup.md.
package backup

import (
	"archive/zip"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	// ErrNothing is that there is no folder of Wallfacer yet.
	ErrNothing = errors.New("there is nothing to back up yet")
	// ErrNoFolder is that the folder for the backup is not there.
	ErrNoFolder = errors.New("there is no such folder")
	// ErrNoRight is that nothing can be written into the folder for the backup.
	ErrNoRight = errors.New("nothing can be written into the folder")
	// ErrInside is that the folder for the backup is a part of what is saved, so that each
	// backup would hold those before it.
	ErrInside = errors.New("the folder is part of what is saved")
)

// format is the number of the form that a backup has. It grows when an earlier version
// could not restore a file correctly.
const format = 1

// manifestName is the file in a backup that says what it is.
const manifestName = "wallfacer-backup.json"

type manifest struct {
	Format  int       `json:"format"`
	Made    time.Time `json:"made"`
	Version string    `json:"version"` // of Wallfacer
	Secrets bool      `json:"secrets"`
}

// Options is what is not the same for each backup.
type Options struct {
	Version string // of this Wallfacer
	// Secrets adds what opens accounts. Without it there is no secret in the file.
	Secrets bool
	// SecretNames are those of the [envconfig.Secret] that can be in the keyring of the
	// system. Those in files are found.
	SecretNames []string
}

// Made is a backup that is on the disk.
//
//ts:export BackupMade
type Made struct {
	File  string    `json:"file"`
	At    time.Time `json:"at"`
	Bytes int64     `json:"bytes"`
	Files int       `json:"files"`
}

// Write saves everything of a place that cannot be made again as file, which must not be
// there. The file is complete or absent. A server may run meanwhile.
func Write(ctx context.Context, p Place, file string, o Options) (_ Made, err error) {
	if p, err = p.clean(); err != nil {
		return Made{}, err
	}
	if _, err := os.Lstat(file); err == nil {
		return Made{}, fmt.Errorf("write %s: %w", file, fs.ErrExist)
	}
	if p.holds(filepath.Dir(file)) {
		return Made{}, fmt.Errorf("write %s: %w", file, ErrInside)
	}
	// A restore would change the folder while it is read.
	lock, err := folderlock.Use(p.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return Made{}, fmt.Errorf("%s: %w", p.Config, ErrNothing)
	}
	if err != nil {
		return Made{}, err
	}
	defer lock.Close()

	out, err := beside(file)
	if err != nil {
		return Made{}, err
	}
	defer func() {
		if err != nil {
			_ = out.Close() // what is in it is of no use
			_ = os.Remove(out.Name())
		}
	}()
	made := Made{File: file, At: time.Now()}
	if made.Files, err = pack(ctx, p, out, o, made.At); err != nil {
		return Made{}, err
	}
	if made.Bytes, err = out.Seek(0, io.SeekEnd); err != nil {
		return Made{}, fmt.Errorf("write %s: %w", file, err)
	}
	// Else a crash after the renaming could leave a file with nothing in it.
	if err := errors.Join(out.Sync(), out.Close()); err != nil {
		return Made{}, fmt.Errorf("write %s: %w", file, err)
	}
	if err := os.Rename(out.Name(), file); err != nil {
		return Made{}, fmt.Errorf("write %s: %w", file, err)
	}
	return made, nil
}

// beside creates the file under whose name a backup is written until it is complete.
// Only its person can read it.
func beside(file string) (*os.File, error) {
	out, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+".*"+partEnding)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %w", ErrNoFolder, err)
	case errors.Is(err, fs.ErrPermission):
		return nil, fmt.Errorf("%w: %w", ErrNoRight, err)
	}
	return out, err
}

// partEnding is that of a backup that is not complete.
const partEnding = ".part"

// pack writes the files of a place and returns how many there are.
func pack(ctx context.Context, p Place, to io.Writer, o Options, now time.Time) (int, error) {
	w := packer{ctx: ctx, zip: zip.NewWriter(to), place: p, secrets: o.Secrets, links: map[string]bool{}}
	about, err := json.Marshal(manifest{Format: format, Made: now, Version: o.Version, Secrets: o.Secrets}, jsonopt.Write)
	if err != nil {
		return 0, err
	}
	if err := w.content(manifestName, about, now, 0o600); err != nil {
		return 0, err
	}
	w.files = 0 // the first file says what the others are
	if err := w.settings(o.SecretNames, now); err != nil {
		return 0, err
	}
	if err := w.folder(p.Config, "."); err != nil {
		return 0, fmt.Errorf("save %s: %w", p.Config, err)
	}
	if err := w.folder(p.Data, dataName); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, fmt.Errorf("save %s: %w", p.Data, err)
	}
	return w.files, w.zip.Close()
}

type packer struct {
	ctx     context.Context
	zip     *zip.Writer
	place   Place
	secrets bool
	links   map[string]bool // the folders that links led to
	files   int
}

// settings adds what is not taken from the disk as it is.
func (w *packer) settings(names []string, now time.Time) error {
	read := envconfig.Portable
	if w.secrets {
		read = envconfig.WithSecrets
	}
	content, err := read(w.place.EnvFile)
	if err == nil {
		err = w.content(settingsName, content, now, 0o600)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("save the settings: %w", err)
	}
	if !w.secrets {
		return nil
	}
	dir := filepath.Dir(w.place.EnvFile)
	server, err := os.ReadFile(filepath.Join(dir, serverName))
	if err == nil {
		err = w.content(serverName, server, now, 0o600)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("save the connection to a server: %w", err)
	}
	inFiles, err := filepath.Glob(filepath.Join(dir, "*"+secretEnding))
	if err != nil {
		return err
	}
	for _, file := range inFiles {
		names = append(slices.Clone(names), strings.TrimSuffix(filepath.Base(file), secretEnding))
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		value, err := envconfig.Secret{EnvFile: w.place.EnvFile, Name: name}.Load()
		if err != nil {
			return fmt.Errorf("save the secret %s: %w", name, err)
		}
		if value == "" {
			continue
		}
		if err := w.content(name+secretEnding, []byte(value), now, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// isWritten reports whether something of the folder is added by settings, or as the data.
func (w *packer) isWritten(file, name string) bool {
	if file == w.place.EnvFile || file == w.place.Data || name == dataName {
		return true
	}
	return name == settingsName || name == serverName || path.Dir(name) == "." && strings.HasSuffix(name, secretEnding)
}

// patience is how long a file that another program has for itself is waited for. The server
// has one as long as it deletes it, and a virus scanner for some seconds.
const patience = 5 * time.Second

// folder adds what is in dir under a name. The server can delete a file between the list
// and the reading, and has then written what was in it to another one before. So the
// folder is listed again until nothing is gone. A file that is busy is waited for.
func (w *packer) folder(dir, name string) error {
	done, gone, busy := map[string]bool{}, map[string]bool{}, map[string]time.Time{}
	for {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		again, wait := false, false
		for _, e := range entries {
			file, as := filepath.Join(dir, e.Name()), path.Join(name, e.Name())
			if done[e.Name()] || leftOut(as, w.secrets) || w.isWritten(file, as) {
				continue
			}
			err := w.add(file, as)
			switch {
			case err == nil:
				done[e.Name()] = true
			case errors.Is(err, fs.ErrNotExist):
				// One that is listed and gone twice is a link to nothing.
				done[e.Name()] = gone[e.Name()]
				gone[e.Name()], again = true, true
			case isBusy(err) && !e.IsDir(): // the files of a folder have been waited for
				if busy[e.Name()].IsZero() {
					busy[e.Name()] = time.Now()
				} else if time.Since(busy[e.Name()]) > patience {
					return err
				}
				again, wait = true, true
			default:
				return err
			}
		}
		if !again {
			return nil
		}
		if wait {
			select {
			case <-w.ctx.Done():
				return w.ctx.Err()
			case <-time.After(patience / 100):
			}
		}
	}
}

// add adds what a path leads to, also over a link, as when the person has moved the data
// to a larger disk or keeps their agents in another folder.
func (w *packer) add(file, name string) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	switch {
	case info.Mode().IsRegular():
		return w.file(file, name)
	case info.IsDir() && !w.isAgain(file):
		return w.folder(file, name)
	}
	return nil // a socket, or a folder that is added already
}

// isAgain reports whether a path is a link to a folder that another link led to. Without
// it, a link to a folder above it would have no end.
func (w *packer) isAgain(file string) bool {
	info, err := os.Lstat(file)
	if err != nil || info.IsDir() {
		return false
	}
	to := resolve(file)
	again := w.links[to]
	w.links[to] = true
	return again
}

// readAtOnce is the size up to which a file is closed again before it is packed. On
// Windows, the server cannot replace a file that is open here.
const readAtOnce = 16 << 20

func (w *packer) file(file, name string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // it was only read
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if info.Size() <= readAtOnce {
		content, err := io.ReadAll(in)
		if err != nil {
			return err
		}
		_ = in.Close() // it was only read
		return w.content(name, content, info.ModTime(), info.Mode())
	}
	entry, err := w.entry(name, info.ModTime(), info.Mode())
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, in)
	return err
}

func (w *packer) content(name string, content []byte, at time.Time, mode fs.FileMode) error {
	entry, err := w.entry(name, at, mode)
	if err != nil {
		return err
	}
	_, err = entry.Write(content)
	return err
}

func (w *packer) entry(name string, at time.Time, mode fs.FileMode) (io.Writer, error) {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at}
	header.SetMode(mode.Perm())
	w.files++
	return w.zip.CreateHeader(header)
}
