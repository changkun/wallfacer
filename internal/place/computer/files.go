// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	slashpath "path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
)

// files is a folder on this computer, by its path.
type files string

// Files implements [place.Place].
func (computer) Files(folder string) place.Files { return files(folder) }

// path returns where a file is. do is what somebody wants with it.
func (f files) path(do, name string) (string, error) {
	local, err := localized(do, name)
	if err != nil {
		return "", err
	}
	return filepath.Join(string(f), local), nil
}

// localized returns a name as this system writes it. Windows has names that lead to a device, or out
// of the folder.
func localized(do, name string) (string, error) {
	local, err := filepath.Localize(name)
	if err != nil {
		return "", &fs.PathError{Op: do, Path: name, Err: err}
	}
	return local, nil
}

// --- Reading ---

func (f files) Open(name string) (fs.File, error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (f files) Stat(name string) (fs.FileInfo, error) {
	path, err := f.path("stat", name)
	if err != nil {
		return nil, err
	}
	return os.Stat(path)
}

func (f files) Lstat(name string) (fs.FileInfo, error) {
	path, err := f.path("lstat", name)
	if err != nil {
		return nil, err
	}
	return os.Lstat(path)
}

func (f files) ReadDir(name string) ([]fs.DirEntry, error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	return os.ReadDir(path)
}

func (f files) Entries(name string) ([]fs.DirEntry, error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	return folderlist.Read(path)
}

func (f files) ReadFile(name string) ([]byte, error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	return wholefile.Read(path)
}

var (
	errOutside       = errors.New("path is outside workspace")
	errNotAccessible = errors.New("workspace path not accessible")
)

// Locate resolves before it looks whether the path is in the folder: link/.. is not the folder in
// which the link is, and the folder itself can be known by a link.
func (f files) Locate(path string) (place.Located, error) {
	whole, err := filepath.EvalSymlinks(path)
	if err != nil {
		parent, name := filepath.Split(path)
		if folder, err := filepath.EvalSymlinks(parent); err == nil {
			whole = filepath.Join(folder, name)
		} else {
			whole = path
		}
	}
	if whole, err = filepath.Abs(whole); err != nil {
		return place.Located{}, errNotAccessible
	}
	switch inside, err := relpath.Contains(string(f), whole); {
	case err != nil:
		return place.Located{}, errNotAccessible
	case !inside:
		return place.Located{}, errOutside
	}
	folder, err := filepath.Abs(string(f))
	if err != nil {
		return place.Located{}, errNotAccessible
	}
	folder = withoutLinks(folder)
	name, err := filepath.Rel(folder, withoutLinks(whole))
	if err != nil || !filepath.IsLocal(name) { // a link was set meanwhile
		return place.Located{}, errOutside
	}
	return place.Located{Folder: folder, Name: filepath.ToSlash(name)}, nil
}

// withoutLinks resolves as much of a clean path as is there.
func withoutLinks(path string) string {
	rest := ""
	for at := path; ; at = filepath.Dir(at) {
		if there, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(there, rest)
		}
		if at == filepath.Dir(at) {
			return path
		}
		rest = filepath.Join(filepath.Base(at), rest)
	}
}

// settled is how long nothing happens after the last change of several that are one: a save writes
// another file first, and gives it the name then.
const settled = 150 * time.Millisecond

// Watch watches the folder that has the file, because a save replaces the file.
func (f files) Watch(ctx context.Context, name string) (<-chan struct{}, error) {
	path, err := f.path("watch", name)
	if err != nil {
		return nil, err
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := watcher.Add(filepath.Dir(path)); err != nil {
		_ = watcher.Close() // nothing is watched
		return nil, err
	}
	changed := make(chan struct{}, 1)
	go func() {
		defer func() { _ = watcher.Close() }() // nobody listens any more
		var over <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-watcher.Events:
				if filepath.Base(event.Name) == filepath.Base(path) {
					over = time.After(settled)
				}
			case err := <-watcher.Errors:
				logger.Main.WarnContext(ctx, "watch a file", "path", path, "err", err)
			case <-over:
				over = nil
				select {
				case changed <- struct{}{}:
				default: // the last one was not looked at yet
				}
			}
		}
	}()
	return changed, nil
}

// --- What a person changes in a list ---

// inside does something in the folder. Whatever a path becomes meanwhile, it leads to nothing outside
// of it.
func (f files) inside(ctx context.Context, do func(*os.Root) error) error {
	root, err := os.OpenRoot(string(f))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // nothing was written through it
	_, err = wholefile.WhenFree(ctx.Done(), func() (struct{}, error) { return struct{}{}, do(root) })
	if errors.Is(err, syscall.ENAMETOOLONG) {
		return &place.NameTooLong{Err: err}
	}
	return err
}

func (f files) MakeFile(ctx context.Context, name string) error {
	path, err := localized("open", name)
	if err != nil {
		return err
	}
	return f.inside(ctx, func(root *os.Root) error {
		file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, syscall.EISDIR) { // only Windows tells a folder with this name from a file
			return fs.ErrExist
		}
		if err != nil {
			return err
		}
		return file.Close()
	})
}

func (f files) MakeFolder(ctx context.Context, name string) error {
	path, err := localized("mkdir", name)
	if err != nil {
		return err
	}
	return f.inside(ctx, func(root *os.Root) error { return root.Mkdir(path, 0o755) })
}

func (f files) Rename(ctx context.Context, from, to string) error {
	was, err := localized("rename", from)
	if err != nil {
		return err
	}
	now, err := localized("rename", to)
	if err != nil {
		return err
	}
	return f.inside(ctx, func(root *os.Root) error {
		// A system replaces a file by itself, also where it has nothing to do with this one.
		is, err := root.Lstat(was)
		if err != nil {
			return err
		}
		if there, err := root.Lstat(now); err == nil {
			// A disk that does not tell capitals apart finds the file itself by its new name.
			itself := os.SameFile(is, there) && strings.EqualFold(was, now)
			if !itself {
				return fs.ErrExist
			}
		}
		return root.Rename(was, now)
	})
}

func (f files) Delete(ctx context.Context, name string, contents bool) error {
	path, err := localized("remove", name)
	if err != nil {
		return err
	}
	err = f.inside(ctx, func(root *os.Root) error { return root.Remove(path) })
	if !errors.Is(err, fs.ErrExist) { // the system says so of a folder that has something in it
		return err
	}
	if !contents {
		return place.ErrNotEmpty
	}
	if err := f.withoutRepository(ctx, name); err != nil {
		return err
	}
	if err := f.inside(ctx, func(root *os.Root) error { return root.RemoveAll(path) }); err != nil {
		return &place.HalfDeleted{Err: err}
	}
	return nil
}

// withoutRepository returns [place.ErrHasRepository] for a folder with git's own data somewhere in
// it: a repository, or a working copy. Any other error says that this is not known.
func (f files) withoutRepository(ctx context.Context, name string) error {
	has := false
	err := f.inside(ctx, func(root *os.Root) error {
		return fs.WalkDir(root.FS(), name, func(path string, _ fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return fmt.Errorf("look into %s: %w", path, err)
			case place.IsGitPath(path):
				has = true
				return fs.SkipAll
			}
			return ctx.Err()
		})
	})
	switch {
	case has:
		return place.ErrHasRepository
	case err != nil:
		return errors.New(err.Error()) // a file that has gone from the folder does not mean that the folder has
	}
	return nil
}

// --- What Wallfacer writes ---

func (f files) Write(name string, content []byte) error {
	return f.write(name, content, wholefile.Write)
}

func (f files) WriteSync(name string, content []byte) error {
	return f.write(name, content, wholefile.WriteSync)
}

func (f files) write(name string, content []byte, write func(string, []byte, fs.FileMode) error) error {
	path, err := f.path("open", name)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return write(path, content, mode)
}

// Replace keeps what it has replaced until all is written.
func (f files) Replace(texts map[string][]byte) error {
	var backs []func() error
	for name, text := range texts {
		back, err := f.replace(name, text)
		if err != nil {
			return &place.NotWritten{Name: name, Err: errors.Join(err, undo(backs))}
		}
		backs = append(backs, back)
	}
	return nil
}

func (f files) replace(name string, text []byte) (back func() error, err error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	was, err := wholefile.Read(path)
	if err != nil {
		return nil, err
	}
	return func() error {
		if err := wholefile.Write(path, was, info.Mode()); err != nil {
			return fmt.Errorf("restore %s: %w", path, err)
		}
		return nil
	}, wholefile.Write(path, text, info.Mode())
}

// undo does what takes back several steps, from the last one to the first.
func undo(backs []func() error) error {
	var errs []error
	for _, back := range slices.Backward(backs) {
		errs = append(errs, back())
	}
	return errors.Join(errs...)
}

func (f files) Add(texts map[string][]byte) (made []string, err error) {
	for name, text := range texts {
		one, err := f.add(name, text)
		made = slices.Concat(one, made)
		if err != nil {
			return nil, &place.NotWritten{Name: name, Err: errors.Join(err, f.Remove(made...))}
		}
	}
	return made, nil
}

// add returns what it has made also when it fails.
func (f files) add(name string, text []byte) (made []string, err error) {
	path, err := f.path("open", name)
	if err != nil {
		return nil, err
	}
	var folders []string
	for folder := slashpath.Dir(name); folder != "."; folder = slashpath.Dir(folder) {
		if _, err := f.Lstat(folder); err == nil {
			break
		}
		folders = append(folders, folder)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		there := func(folder string) bool { _, err := f.Lstat(folder); return err == nil }
		return slices.DeleteFunc(folders, func(folder string) bool { return !there(folder) }), err
	}
	if err := writeNew(path, text); err != nil {
		return folders, err
	}
	return append([]string{name}, folders...), nil
}

// writeNew creates a file. Of two calls for one path at the same time only one creates it. A file that
// could not be written whole is removed again.
func writeNew(path string, text []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(text)
	if err = errors.Join(err, file.Close()); err != nil {
		err = errors.Join(err, os.Remove(path))
	}
	return err
}

func (f files) Move(moved map[string]string) error {
	for from, to := range moved {
		if _, err := f.Lstat(to); err == nil {
			return &place.Taken{From: from, To: to}
		}
	}
	var backs []func() error
	for from, to := range moved {
		if err := f.move(from, to); err != nil {
			return errors.Join(err, undo(backs))
		}
		backs = append(backs, func() error { return f.move(to, from) })
	}
	return nil
}

func (f files) move(from, to string) error {
	was, err := f.path("rename", from)
	if err != nil {
		return err
	}
	now, err := f.path("rename", to)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(now), 0o755); err != nil {
		return err
	}
	return wholefile.Rename(was, now)
}

func (f files) Remove(names ...string) error {
	var errs []error
	for _, name := range names {
		path, err := f.path("remove", name)
		if err == nil {
			err = os.Remove(path)
		}
		if is, no := f.Lstat(name); err != nil && (no != nil || !is.IsDir()) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
