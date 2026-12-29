// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

var (
	// ErrLeadsOut is returned for a place whose directory leads out of its workspace folder.
	ErrLeadsOut = errors.New("the directory is not in the workspace folder")
	// ErrIgnored is returned for a place whose files git would not take.
	ErrIgnored = errors.New("git ignores the directory")
)

// A TakenError is returned when files are already where those of the specs should go.
type TakenError struct{ Files []string } // from the workspace folder on

func (e *TakenError) Error() string {
	return strings.Join(e.Files, ", ") + ": other files are already there"
}

// A Moved is what [Move] has done.
type Moved struct {
	Specs int
	Files []string // where they are now, from the workspace folder on
}

// Move brings all files of a place to another one of the same workspace folder, in the folder,
// and commits them there. Either all of them go or none does. It writes over nothing: when a
// file with another text is there, the error is a [*TakenError]. Only a roadmap that is there
// gets the text of the other one below its own.
//
// settle writes down where the specs are from now on. It is called when the files are in both
// places, and when it fails they stay only where they were. A process that ends in between
// leaves them in both, and the next call finds them equal and goes on. A place without files is
// moved already.
func Move(ctx context.Context, from, to Place, settle func() error) (Moved, error) {
	defer changing.Lock(from.Folder)()
	files, err := from.files()
	if err != nil || len(files) == 0 {
		return Moved{}, err
	}
	if err := to.takesFiles(ctx); err != nil {
		return Moved{}, err
	}
	texts, err := from.texts(files, to)
	if err != nil {
		return Moved{}, err
	}
	undo, err := to.put(texts)
	if err != nil {
		return Moved{}, err
	}
	if err := settle(); err != nil {
		return Moved{}, errors.Join(err, undo())
	}
	moved := Moved{Specs: count(files), Files: to.inGit(files)}
	within, _ := to.Within()
	if _, err := to.Commit(ctx, to.Person(ctx), fmt.Sprintf("%s: add %d specs", within, moved.Specs), files, Change{}); err != nil {
		slog.Warn("spec: the specs are in the folder and not committed", "folder", to.Folder, "err", err)
	}
	from.clear(ctx, files)
	return moved, nil
}

// takesFiles returns why no specs can be moved to the place, or nil.
func (p Place) takesFiles(ctx context.Context) error {
	if inside, err := relpath.Contains(p.Folder, p.Dir); err != nil || !inside {
		return errors.Join(ErrLeadsOut, err)
	}
	// It fails when the folder is in no repository, and when git takes the file.
	if cmdexec.Git(p.Folder, "check-ignore", "--quiet", "--", p.InGit(roadmap)).WithContext(ctx).Run() == nil {
		return ErrIgnored
	}
	return nil
}

// texts reads files of the place, by address, as they have to be in another one. Those that are
// there already with the same text are left out.
func (p Place) texts(files []string, to Place) (map[string][]byte, error) {
	texts := map[string][]byte{}
	var taken []string
	for _, file := range files {
		text, err := os.ReadFile(p.File(file))
		if err != nil {
			return nil, err
		}
		text = p.byAddress(text)
		there, err := os.ReadFile(to.File(file))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			texts[file] = text
		case err == nil && file == roadmap:
			if joined := joinedRoadmap(there, text); !bytes.Equal(joined, there) {
				texts[file] = joined
			}
		case err != nil, !bytes.Equal(there, text):
			taken = append(taken, to.InGit(file))
		}
	}
	if len(taken) > 0 {
		slices.Sort(taken)
		return nil, &TakenError{Files: taken}
	}
	return texts, nil
}

// byAddress returns a text in which the specs of the place are named by their addresses. An agent
// may have written where the files are, which is nowhere once they have moved.
func (p Place) byAddress(text []byte) []byte {
	text = bytes.ReplaceAll(text, []byte(p.Dir+string(filepath.Separator)), []byte(specsPrefix))
	return bytes.ReplaceAll(text, []byte(filepath.ToSlash(p.Dir)+"/"), []byte(specsPrefix))
}

// joinedRoadmap returns a roadmap with the text of another one below its own, without the title
// of that. One that has the text already stays as it is.
func joinedRoadmap(there, other []byte) []byte {
	text := bytes.TrimSpace(other)
	if title, rest, ok := bytes.Cut(text, []byte("\n")); ok && bytes.HasPrefix(title, []byte("# ")) {
		text = bytes.TrimSpace(rest)
	}
	if bytes.Contains(there, text) {
		return there
	}
	return slices.Concat(bytes.TrimRight(there, "\n"), []byte("\n\n"), text, []byte("\n"))
}

// put writes files, all of them or none. undo takes them away again.
func (p Place) put(texts map[string][]byte) (undo func() error, err error) {
	var backs []func() error
	undo = func() error {
		var errs []error
		for _, back := range slices.Backward(backs) {
			errs = append(errs, back())
		}
		return errors.Join(errs...)
	}
	for file, text := range texts {
		back, err := p.putFile(file, text)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("write %s: %w", p.InGit(file), err), ErrNotWritten, undo())
		}
		backs = append(backs, back)
	}
	return undo, nil
}

// putFile writes a new file, or the roadmap in place of the one that is there. back makes the
// place what it was.
func (p Place) putFile(file string, text []byte) (back func() error, err error) {
	abs := p.File(file)
	if was, err := os.ReadFile(abs); err == nil {
		return func() error { return wholefile.Write(abs, was, 0o644) }, wholefile.WriteSync(abs, text, 0o644)
	}
	dir := filepath.Dir(abs)
	made := missing(dir)
	remove := func() error {
		for _, d := range made {
			_ = os.Remove(d) // it stays when somebody else has put something into it
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, errors.Join(err, remove())
	}
	if err := writeNew(abs, string(text)); err != nil {
		return nil, errors.Join(err, remove())
	}
	return func() error { return errors.Join(os.Remove(abs), remove()) }, nil
}

// missing returns which of a directory and those above it are not there, the lowest first.
func missing(dir string) []string {
	var dirs []string
	for {
		if _, err := os.Lstat(dir); err == nil || filepath.Dir(dir) == dir {
			return dirs
		}
		dirs = append(dirs, dir)
		dir = filepath.Dir(dir)
	}
}

// clear takes files out of the place, whose versions keep them. A failure is logged: the specs
// are where they should be, and [Move] tidies up here when it is called again.
func (p Place) clear(ctx context.Context, files []string) {
	for _, file := range files {
		if err := os.Remove(p.File(file)); err != nil {
			slog.Warn("spec: a file that was moved is still at its old place", "file", p.File(file), "err", err)
			continue
		}
		removeEmpty(p, file)
	}
	if _, err := p.Commit(ctx, p.Person(ctx), "specs: moved to the repository", files, Change{}); err != nil {
		slog.Warn("spec: that the specs were moved is not among their versions", "folder", p.Folder, "err", err)
	}
}
