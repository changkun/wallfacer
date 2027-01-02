// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	slashpath "path"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place"
)

// beside is the name of the folder beside the copies in a room.
const beside = ".task"

// taskFolder is the one in the room of an owner.
type taskFolder struct{ rooms, owner string }

// Beside implements [place.TaskFolders].
func (c computer) Beside(owner string) place.TaskFolder { return taskFolder{c.rooms, owner} }

func (f taskFolder) Path(name string) string {
	return filepath.Join(f.rooms, f.owner, beside, filepath.FromSlash(name))
}

// inAll does something in the folder of all rooms.
func (f taskFolder) inAll(do func(all *os.Root) error) error {
	if f.rooms == "" {
		return errNoRooms
	}
	all, err := os.OpenRoot(f.rooms)
	if err != nil {
		return err
	}
	defer func() { _ = all.Close() }() // a root has nothing to write
	return do(all)
}

// inRoom does something in the room, out of which no link leads. Agents write there too, so the way is
// gone one step at a time from the folder of all rooms.
func (f taskFolder) inRoom(do func(room *os.Root) error) error {
	return f.inAll(func(all *os.Root) error { return below(all, f.owner, do) })
}

// inside does something in the folder, out of which no link leads.
func (f taskFolder) inside(do func(*os.Root) error) error {
	return f.inRoom(func(room *os.Root) error { return below(room, beside, do) })
}

// below does something in a folder of a root. A link in its place is an error.
func below(root *os.Root, name string, do func(*os.Root) error) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is no folder", filepath.Join(root.Name(), name))
	}
	in, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // a root has nothing to write
	return do(in)
}

// made is inside for somebody who needs the folder.
func (f taskFolder) made(do func(*os.Root) error) error {
	if f.rooms != "" {
		if err := os.MkdirAll(f.rooms, 0o755); err != nil {
			return err
		}
	}
	if err := f.inAll(func(all *os.Root) error { return makeOne(all, f.owner) }); err != nil {
		return err
	}
	if err := f.inRoom(func(room *os.Root) error { return makeOne(room, beside) }); err != nil {
		return err
	}
	return f.inside(do)
}

// makeOne makes a folder unless something has the name.
func makeOne(in *os.Root, name string) error {
	if err := in.Mkdir(name, 0o755); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

func (f taskFolder) Make(folders ...string) error {
	return f.made(func(in *os.Root) error {
		for _, name := range folders {
			path, err := localized("mkdir", name)
			if err != nil {
				return err
			}
			if err := in.MkdirAll(path, 0o755); err != nil {
				return err
			}
		}
		return nil
	})
}

func (f taskFolder) Write(files ...place.TaskFile) error {
	return f.made(func(in *os.Root) error {
		for _, file := range files {
			path, err := localized("open", file.Name)
			if err != nil {
				return err
			}
			if err := in.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := wholefile.WriteIn(in, path, file.Content, 0o644); err != nil {
				return err
			}
		}
		return nil
	})
}

// TakeFrom gives the files another name within the room, so that they keep their times.
func (f taskFolder) TakeFrom(copied, folder, into string) error {
	name, err := localized("rename", folder)
	if err != nil {
		return err
	}
	here, err := f.hasCopy(copied)
	if err != nil || !here {
		return err
	}
	from := filepath.Join(filepath.Base(copied), name)
	return f.inRoom(func(room *os.Root) error {
		info, err := room.Lstat(from)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := f.Make(into); err != nil { // which fails when it leads out of the folder
				return err
			}
			if err := moveFiles(room, from, filepath.Join(beside, filepath.FromSlash(into))); err != nil {
				return err
			}
		}
		return room.RemoveAll(from)
	})
}

// hasCopy reports whether a working copy is there, and fails for one that is not in the room. Its path
// can lead there by another way, as that of a task from before the folder of the program was moved does.
func (f taskFolder) hasCopy(copied string) (bool, error) {
	in, err := os.Stat(filepath.Dir(copied))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	room, err := os.Stat(filepath.Join(f.rooms, f.owner))
	if err != nil || !os.SameFile(in, room) {
		return false, errors.Join(fmt.Errorf("%s is no working copy of %s", copied, f.owner), err)
	}
	return true, nil
}

// moveFiles moves the files of a folder into another one of the room, and nothing else that is in it.
func moveFiles(room *os.Root, from, to string) error {
	files, err := filesIn(room, from)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := wholefile.RenameIn(room, filepath.Join(from, file.Name), filepath.Join(to, file.Name)); err != nil {
			return err
		}
	}
	return nil
}

func (f taskFolder) Look(name string) (found place.Found, err error) {
	path, err := localized("stat", name)
	if err != nil {
		return place.Found{}, err
	}
	err = f.inside(func(in *os.Root) error {
		info, err := in.Lstat(path)
		if err == nil {
			found = place.Found{Name: name, Size: info.Size(), At: info.ModTime()}
		}
		return err
	})
	return found, err
}

func (f taskFolder) List(folder string) (files []place.Found, err error) {
	path, err := localized("open", folder)
	if err != nil {
		return nil, err
	}
	err = f.inside(func(in *os.Root) error {
		// Windows calls a folder missing when a file is in its place.
		if info, err := in.Stat(path); err != nil {
			return err
		} else if !info.IsDir() {
			return fmt.Errorf("%s is no folder", f.Path(folder))
		}
		files, err = filesIn(in, path)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return files, err
}

// filesIn returns the regular files in a folder of a root, by name. One that goes meanwhile is left out.
func filesIn(root *os.Root, folder string) ([]place.Found, error) {
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(folder))
	if err != nil {
		return nil, err
	}
	var files []place.Found
	for _, entry := range entries {
		info, err := root.Lstat(filepath.Join(folder, entry.Name()))
		if err == nil && info.Mode().IsRegular() {
			files = append(files, place.Found{Name: entry.Name(), Size: info.Size(), At: info.ModTime()})
		}
	}
	return files, nil
}

func (f taskFolder) Read(name string, most int) (content []byte, err error) {
	path, err := localized("open", name)
	if err != nil {
		return nil, err
	}
	err = f.inside(func(in *os.Root) error {
		info, err := in.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() { // to open a pipe would wait for its other end
			return fmt.Errorf("%s is no file", slashpath.Base(name))
		}
		file, err := in.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }() // it was only read
		content, err = io.ReadAll(io.LimitReader(file, int64(most)))
		return err
	})
	return content, err
}

func (f taskFolder) Remove(name string) error {
	path, err := localized("remove", name)
	if err != nil {
		return err
	}
	err = f.inside(func(in *os.Root) error { return in.Remove(path) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
