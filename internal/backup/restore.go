// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"archive/zip"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

var (
	// ErrNoBackup is that a file is not one that this program has made, or not all of it.
	ErrNoBackup = errors.New("the file is not a complete backup of Wallfacer")
	// ErrNewer is that a newer Wallfacer has made the backup in a form that this one does
	// not know.
	ErrNewer = errors.New("a newer version of Wallfacer has made this backup")
	// ErrDamaged is that the content of a backup is not what was saved.
	ErrDamaged = errors.New("the backup is damaged")
)

// Restored is what a restore has done.
type Restored struct {
	Made    time.Time // when the backup was made
	Version string    // of the Wallfacer that has made it
	Secrets bool      // whether what opens accounts was in it
	Files   int
	// Aside are the folders in which the state from before is, usually one. There is none
	// when there was nothing.
	Aside []string
}

// Restore puts what is in a backup in place of what a backup of this place would hold.
// The rest stays, such as working copies and keys. Nothing is deleted: what was there is
// moved aside. When it fails, everything is as it was.
//
// It fails with [folderlock.ErrInUse] while a server uses the folder.
func Restore(ctx context.Context, p Place, file string) (_ Restored, err error) {
	if p, err = p.clean(); err != nil {
		return Restored{}, err
	}
	archive, err := zip.OpenReader(file)
	if errors.Is(err, zip.ErrFormat) {
		return Restored{}, fmt.Errorf("%w: %w", ErrNoBackup, err)
	}
	if err != nil {
		return Restored{}, err
	}
	defer func() { _ = archive.Close() }() // it was only read
	about, err := check(&archive.Reader)
	if err != nil {
		return Restored{}, err
	}
	if err := os.MkdirAll(p.Config, 0o755); err != nil {
		return Restored{}, err
	}
	lock, err := folderlock.Replace(p.Config)
	if err != nil {
		return Restored{}, err
	}
	defer lock.Close()

	r := restore{place: p, secrets: about.Secrets, unpacked: map[string]string{}, stamp: time.Now().Format("20060102-150405")}
	defer r.cleanUp()
	for _, f := range archive.File {
		if err := ctx.Err(); err != nil {
			return Restored{}, err
		}
		if err := r.unpack(f); err != nil {
			return Restored{}, fmt.Errorf("unpack %s: %w", f.Name, err)
		}
	}
	if err := r.swap(); err != nil {
		return Restored{}, err
	}
	return Restored{Made: about.Made, Version: about.Version, Secrets: about.Secrets, Files: r.files, Aside: r.aside}, nil
}

// check reads what a backup says about itself, and refuses names that would lead out of
// the folder and everything but files.
func check(archive *zip.Reader) (manifest, error) {
	raw, err := fs.ReadFile(archive, manifestName)
	if err != nil {
		return manifest{}, fmt.Errorf("%w: %w", ErrNoBackup, err)
	}
	var about manifest
	if err := json.Unmarshal(raw, &about, jsonopt.Read); err != nil {
		return manifest{}, fmt.Errorf("%w: read %s: %w", ErrNoBackup, manifestName, err)
	}
	if about.Format < 1 {
		return manifest{}, fmt.Errorf("%w: %s names no format", ErrNoBackup, manifestName)
	}
	if about.Format > format {
		return manifest{}, fmt.Errorf("%w: it is of version %s", ErrNewer, about.Version)
	}
	for _, f := range archive.File {
		if isFolder(f) {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(f.Name)) || !f.Mode().IsRegular() {
			return manifest{}, fmt.Errorf("%w: %q is no file of a backup", ErrNoBackup, f.Name)
		}
	}
	return about, nil
}

// isFolder reports whether an entry is a folder. A backup has none, but who has packed
// it again by hand has added them.
func isFolder(f *zip.File) bool { return strings.HasSuffix(f.Name, "/") }

type restore struct {
	place   Place
	secrets bool
	stamp   string
	// unpacked are the folders that hold what comes, by the folder that it goes to. They
	// are in it, so that a file only has to be renamed.
	unpacked map[string]string
	files    int
	aside    []string
}

// unpack writes a file of the backup beside its place.
func (r *restore) unpack(f *zip.File) error {
	// What a backup leaves out is not put back either: who has packed it again by hand can
	// have added it. The settings always come, and keep the keys that are on this computer
	// when the backup has none.
	if isFolder(f) || f.Name == manifestName || f.Name != settingsName && isLeftOut(f.Name, r.secrets) {
		return nil
	}
	dir, rel := r.place.locate(f.Name)
	in, err := r.folderFor(dir)
	if err != nil {
		return err
	}
	to := filepath.Join(in, rel)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	from, err := f.Open()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	defer func() { _ = from.Close() }() // it was only read
	content := io.Reader(sound{from})
	if f.Name == settingsName && !r.secrets {
		if content, err = r.settings(content); err != nil {
			return err
		}
	}
	r.files++
	return write(to, content, f.Mode().Perm()|0o600, f.Modified)
}

func (r *restore) folderFor(dir string) (string, error) {
	if in, ok := r.unpacked[dir]; ok {
		return in, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	in, err := os.MkdirTemp(dir, unpackPrefix+"*")
	if err != nil {
		return "", err
	}
	r.unpacked[dir] = in
	return in, nil
}

// settings returns the settings of a backup without keys together with the keys that are
// here.
func (r *restore) settings(saved io.Reader) (io.Reader, error) {
	portable, err := io.ReadAll(saved)
	if err != nil {
		return nil, err
	}
	present, err := os.ReadFile(r.place.EnvFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return strings.NewReader(string(envconfig.Adopt(present, portable))), nil
}

// sound marks what goes wrong while the content of a backup is read.
type sound struct{ io.Reader }

func (s sound) Read(b []byte) (int, error) {
	n, err := s.Reader.Read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return n, err
}

// write creates a file. One that is there already is in the backup twice.
func write(file string, content io.Reader, mode fs.FileMode, at time.Time) error {
	out, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, content)
	if err := errors.Join(err, out.Close()); err != nil {
		return err
	}
	// Notes take the time of their files for what they do not say themselves.
	return os.Chtimes(file, at, at)
}

type move struct{ from, to string }

// swap moves what is there aside and what was unpacked into its place, or neither.
func (r *restore) swap() error {
	moves, err := r.moves()
	if err != nil {
		return err
	}
	for i, m := range moves {
		if err := wholefile.Rename(m.from, m.to); err != nil {
			return errors.Join(err, undo(moves[:i]))
		}
	}
	return nil
}

func undo(done []move) error {
	var errs []error
	for _, m := range slices.Backward(done) {
		errs = append(errs, wholefile.Rename(m.to, m.from))
	}
	return errors.Join(errs...)
}

// moves lists first what goes and then what comes, for each folder.
func (r *restore) moves() ([]move, error) {
	dirs := map[string]bool{r.place.Config: true}
	if r.place.dataApart() {
		dirs[r.place.Data] = true
	}
	for dir := range r.unpacked {
		dirs[dir] = true
	}
	var gone, come []move
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		comes, err := namesIn(r.unpacked[dir])
		if err != nil {
			return nil, err
		}
		for _, name := range comes {
			come = append(come, move{filepath.Join(r.unpacked[dir], name), filepath.Join(dir, name)})
		}
		goes, err := namesIn(dir)
		if err != nil {
			return nil, err
		}
		goes = slices.DeleteFunc(goes, func(name string) bool { return !slices.Contains(comes, name) && !r.isSaved(dir, name) })
		if len(goes) == 0 {
			continue
		}
		aside := filepath.Join(dir, asidePrefix+r.stamp)
		if err := os.Mkdir(aside, 0o700); err != nil {
			return nil, err
		}
		r.aside = append(r.aside, aside)
		for _, name := range goes {
			gone = append(gone, move{filepath.Join(dir, name), filepath.Join(aside, name)})
		}
	}
	return append(gone, come...), nil
}

// isSaved reports whether a backup of this place would hold something that is there.
func (r *restore) isSaved(dir, name string) bool {
	switch file := filepath.Join(dir, name); {
	case r.place.dataApart() && dir == r.place.Data:
		return !leftOut(dataName+"/"+name, false)
	case dir == r.place.Config:
		return !leftOut(name, false) && file != r.place.EnvFile && (!r.place.dataApart() || file != r.place.Data && name != dataName)
	}
	return false
}

// namesIn returns what is in a folder, and nothing for one that is not there.
func namesIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if dir == "" || errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, err
}

// cleanUp removes what a restore needs only while it works. After one that has failed,
// the folders for what was there are empty.
func (r *restore) cleanUp() {
	for _, dir := range r.unpacked {
		_ = os.RemoveAll(dir) // what stays is in no backup and in nobody's way
	}
	for _, dir := range r.aside {
		_ = os.Remove(dir) // it does nothing to a folder with something in it
	}
}
