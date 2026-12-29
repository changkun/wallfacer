// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

const (
	// Folder is the name of the folder in the home folder of a person that has everything,
	// unless they name another one.
	Folder = ".neutron"
	// OldFolder is what it was up to v0.8.0.
	OldFolder = ".wallfacer"
)

// Folders are the two places in a home folder where everything can be.
type Folders struct{ Now, Old string }

// UsualFolders returns the two for whoever runs this program.
func UsualFolders() (Folders, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Folders{}, err
	}
	return foldersIn(home), nil
}

func foldersIn(home string) Folders {
	return Folders{Now: filepath.Join(home, Folder), Old: filepath.Join(home, OldFolder)}
}

// InUse returns the one that has everything. For somebody who is new it is the one with the
// present name, which is not there yet.
func (f Folders) InUse() string {
	if !f.isOurs() && isFolder(f.Old) {
		return f.Old
	}
	return f.Now
}

// Beside returns the one that has things of an earlier version and is not in use, or "".
func (f Folders) Beside() string {
	if f.isOurs() && isFolder(f.Old) {
		return f.Old
	}
	return ""
}

// IsTaken reports whether something of another program is where the folder would be.
func (f Folders) IsTaken() bool {
	if f.isOurs() {
		return false
	}
	entries, err := os.ReadDir(f.Now)
	if err != nil {
		return !IsGone(f.Now)
	}
	return len(entries) > 0
}

// isOurs goes by what a start, a restore and a connection to a server make in the folder.
func (f Folders) isOurs() bool {
	return slices.ContainsFunc([]string{".env", "worktrees", "server.json", "format.json", "data/format.json"}, func(name string) bool {
		_, err := os.Lstat(filepath.Join(f.Now, filepath.FromSlash(name)))
		return err == nil
	})
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// IsGone reports whether nothing is at a path. One that cannot be looked at is not gone. A file
// can be where a folder above it was.
func IsGone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// Moved returns where something is now that was in the folder with its old name, after that has
// become the one with the present name. Any other path comes back as it is.
func Moved(path string) string {
	f, err := UsualFolders()
	if err != nil || isFolder(f.Old) {
		return path
	}
	return within(path, func(f Folders) (from, to string) { return f.Old, f.Now })
}

// Lasting returns a path by which something is named that is kept elsewhere, such as an entry in
// a keyring. It is the same for both names of the folder: the other name would lead to nothing.
func Lasting(path string) string {
	return within(path, func(f Folders) (from, to string) { return f.Now, f.Old })
}

// within puts a path that is in one folder into another. Git writes paths without links in them,
// so the home folder is compared in both forms.
func within(path string, pair func(Folders) (from, to string)) string {
	home, err := os.UserHomeDir()
	if err != nil || path == "" {
		return path
	}
	whole, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	homes := []string{home}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		homes = append(homes, resolved)
	}
	for _, home := range homes {
		from, to := pair(foldersIn(home))
		if in, err := filepath.Rel(from, whole); err == nil && filepath.IsLocal(in) {
			return filepath.Join(to, in)
		}
	}
	return path
}
