// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/place"
)

// Usual is the folder of a repository that has its specs, unless a person chose another one.
const Usual = "specs"

// A Place is where the specs of one workspace folder are.
//
// A spec is known by its address: the workspace folder and a path that begins with "specs/",
// whatever the directory with the files is called and wherever it lies. So a spec that moves
// from the data of the app to the repository is still the same one for its task, for the
// comments on it and for the specs that depend on it. Every path of a spec in this package, and
// every one that it returns, is of this kind.
type Place struct {
	Code   place.Place // where the folder is, and the versions of the specs
	Folder string      // the workspace folder that the specs are about
	Dir    string      // the directory with the files, which need not exist
}

// In returns the place of specs that are in a folder of the workspace folder, such as [Usual].
func In(code place.Place, folder, dir string) Place {
	return Place{Code: code, Folder: folder, Dir: filepath.Join(folder, filepath.FromSlash(dir))}
}

// Within returns the path of the directory in the workspace folder, with slashes. It is false
// for specs that are kept outside of it.
func (p Place) Within() (string, bool) { return below(p.Folder, p.Dir) }

// Outside reports whether the specs are kept outside of the workspace folder, which is where the
// app has them. They are in no repository of the person then.
func (p Place) Outside() bool {
	_, within := p.Within()
	return !within
}

// below returns the path from a directory to a file or directory in it, with slashes. It goes
// by the paths alone: a link among the specs is where it stands and not where it leads.
func below(dir, file string) (string, bool) {
	rel, err := filepath.Rel(dir, file)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// File returns where the file with an address is. A path that begins otherwise is one beside
// the directory with the specs, which is what a link in a spec that leads out of it means.
func (p Place) File(address string) string {
	if address == Usual {
		return p.Dir
	}
	if rest, ok := strings.CutPrefix(address, specsPrefix); ok {
		return filepath.Join(p.Dir, filepath.FromSlash(rest))
	}
	return filepath.Join(filepath.Dir(p.Dir), filepath.FromSlash(address))
}

// Address returns the address of a file that is named by where it really is, as a full path or
// from the workspace folder on. Any other path is returned as it is.
func (p Place) Address(file string) string {
	if filepath.IsAbs(file) {
		if rest, ok := below(p.Dir, file); ok {
			return path.Join(Usual, rest)
		}
		return file
	}
	if within, ok := p.Within(); ok {
		if rest, isThere := strings.CutPrefix(filepath.ToSlash(file), within+"/"); isThere {
			return specsPrefix + rest
		}
	}
	return file
}

// find returns the file at an address. It is false for a path that is none or leads out.
func (p Place) find(address string) (string, bool) {
	rest, ok := strings.CutPrefix(address, specsPrefix)
	if !ok {
		return "", false
	}
	abs, err := relpath.Join(p.Dir, rest)
	if err != nil {
		return "", false
	}
	info, err := p.held().Stat(p.InGit(p.Address(abs)))
	return abs, err == nil && !info.IsDir()
}

// Tree reads all specs of the place. What a spec depends on is named by its address there, also
// when its header has the path in the repository.
func (p Place) Tree() (*Tree, error) {
	tree, err := p.build()
	if err != nil {
		return nil, err
	}
	for _, node := range tree.All {
		for i, dependency := range node.Value.DependsOn {
			node.Value.DependsOn[i] = p.Address(dependency)
		}
	}
	tree.nameDependencies() // one that is archived has a name without the archive
	return tree, nil
}

// --- What is in it ---

// held has the files of [Place.Versioned], which are named there by [Place.InGit].
func (p Place) held() place.Files { return p.Code.Files(p.Versioned()) }

// Has reports whether there is a file with an address, or a link.
func (p Place) Has(address string) bool {
	_, err := p.held().Lstat(p.InGit(address))
	return err == nil
}

// files lists the addresses of all files of a place. A link is one when it leads to a file, and
// a hidden file is none: a file manager leaves them behind.
func (p Place) files() ([]string, error) {
	var files []string
	err := place.Walk(p.held(), p.InGit(Usual), func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if info, err := p.held().Stat(file); err == nil && info.Mode().IsRegular() {
			files = append(files, p.addressInGit(file))
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return files, err
}

// HasFiles reports whether something is in the place. One that cannot be read has something:
// nobody is to write where nobody could look.
func (p Place) HasFiles() bool {
	files, err := p.files()
	return err != nil || len(files) > 0
}

// Count returns how many specs are in the place, archived ones too.
func (p Place) Count() int {
	files, _ := p.files() // one that cannot be read has none to name
	return count(files)
}

func count(files []string) int {
	n := 0
	for _, file := range files {
		if strings.HasSuffix(file, ".md") && path.Base(file) != path.Base(roadmap) {
			n++
		}
	}
	return n
}

// --- Versions ---

// versioned returns a directory of the repository that has the versions of the specs, and the
// path of the specs in it. The directory is above the one with the specs, because git removes a
// directory whose last file goes, and no command could run in it.
func (p Place) versioned() (dir, specs string) {
	if within, ok := p.Within(); ok {
		return p.Folder, within
	}
	return filepath.Dir(p.Dir), filepath.Base(p.Dir)
}

// Versioned returns the directory of the repository that has the versions of the specs. It is
// the workspace folder, unless the specs are kept outside of it.
func (p Place) Versioned() string {
	dir, _ := p.versioned()
	return dir
}

// InGit returns the path of an address in [Place.Versioned].
func (p Place) InGit(address string) string {
	_, specs := p.versioned()
	if rest, ok := strings.CutPrefix(address, Usual); ok {
		return path.Join(specs, rest)
	}
	return address
}

// inGit is [Place.InGit] for several.
func (p Place) inGit(addresses []string) []string {
	files := make([]string, len(addresses))
	for i, address := range addresses {
		files[i] = p.InGit(address)
	}
	return files
}

// addressInGit returns the address of a file in [Place.Versioned]. One that is not below the
// specs, which a commit can have too, keeps its path.
func (p Place) addressInGit(file string) string {
	_, specs := p.versioned()
	if rest, ok := strings.CutPrefix(file, specs+"/"); ok {
		return specsPrefix + rest
	}
	return file
}

func (p Place) addressesInGit(files []string) []string {
	addresses := make([]string, len(files))
	for i, file := range files {
		addresses[i] = p.addressInGit(file)
	}
	return addresses
}

// commits returns the repository that has the versions.
func (p Place) commits() place.Repository { return p.Code.Repository(p.Versioned()) }

// A Snapshot is the state of the specs of a place that are not committed, at one moment.
type Snapshot struct {
	Place
	By     place.Person // whose work it was, before an agent could set another person
	edited []place.Edited
}

// Snapshot records which specs of the place are not committed.
func (p Place) Snapshot(ctx context.Context) (Snapshot, error) {
	_, specs := p.versioned()
	edited, err := p.commits().Edited(ctx, specs)
	return Snapshot{Place: p, By: p.Person(ctx), edited: edited}, err
}

// Written returns the files that were written since, and are not committed.
func (s Snapshot) Written(ctx context.Context) ([]string, error) {
	_, specs := s.versioned()
	edited, err := s.commits().Edited(ctx, specs)
	var written []string
	for _, file := range edited {
		if !slices.Contains(s.edited, file) {
			written = append(written, s.addressInGit(file.File))
		}
	}
	return written, err
}

// Person returns who works on the specs: the person of the workspace folder, also for those that
// are kept outside of it.
func (p Place) Person(ctx context.Context) place.Person {
	return p.Code.Repository(p.Folder).Person(ctx)
}

// Commit commits files as they are, and a change to the specs without what the person has
// edited beside it. It returns the files that had changed, and none without a repository.
func (p Place) Commit(ctx context.Context, by place.Person, message string, files []string, c Change) ([]string, error) {
	committed, err := p.commits().Save(ctx, place.Saving{By: by, Message: message, Files: p.inGit(files), Edit: c.edit()})
	return p.addressesInGit(committed), err
}

// Revert undoes a commit in a new one, as [place.Versions] does.
func (p Place) Revert(ctx context.Context, commit, message string) ([]string, error) {
	files, err := p.commits().Revert(ctx, commit, message)
	return p.addressesInGit(files), err
}

// Log returns commits of the repository that has the versions, as [place.Versions] does.
func (p Place) Log(ctx context.Context, which place.Which) ([]place.Logged, error) {
	return p.commits().Log(ctx, which)
}

// TextIn returns the text that a commit has at an address.
func (p Place) TextIn(ctx context.Context, commit, address string) ([]byte, error) {
	return p.commits().Text(ctx, commit, p.InGit(address))
}

// PatchOf returns what a commit has changed in the specs. cut is true when that is longer than
// anybody reads.
func (p Place) PatchOf(ctx context.Context, commit place.Logged) (patch string, cut bool, err error) {
	changed, err := p.commits().Compare(ctx, commit.Before, commit.Hash, p.InGit(Usual))
	return changed.Patch, changed.Cut, err
}

// Outline says in a few lines what is not committed in files, by address.
func (p Place) Outline(ctx context.Context, files []string) string {
	return p.commits().Outline(ctx, p.inGit(files)...)
}
