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
	"path/filepath"
	"slices"
	"strings"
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

// Move brings all files of a place to another one of the same workspace folder, in the folder,
// and commits them there. Either all of them go or none does. It writes over nothing: when a
// file with another text is there, the error is a [*TakenError]. Only a roadmap that is there
// gets the text of the other one below its own.
//
// settle writes down where the specs are from now on. It is called when the files are in both
// places, and when it fails they stay only where they were. A process that ends in between
// leaves them in both, and the next call finds them equal and goes on. A place without files is
// moved already.
func Move(ctx context.Context, from, to Place, settle func() error) error {
	defer changing.Lock(from.Folder)()
	files, err := from.files()
	if err != nil || len(files) == 0 {
		return err
	}
	if err := to.takesFiles(ctx); err != nil {
		return err
	}
	texts, err := from.texts(files, to)
	if err != nil {
		return err
	}
	undo, err := to.put(texts)
	if err != nil {
		return err
	}
	if err := settle(); err != nil {
		return errors.Join(err, undo())
	}
	within, _ := to.Within()
	if _, err := to.Commit(ctx, to.Person(ctx), fmt.Sprintf("%s: add %d specs", within, count(files)), files, Change{}); err != nil {
		slog.Warn("spec: the specs are in the folder and not committed", "folder", to.Folder, "err", err)
	}
	from.clear(ctx, files)
	return nil
}

// takesFiles returns why no specs can be moved to the place, or nil.
func (p Place) takesFiles(ctx context.Context) error {
	if _, err := p.Code.Files(p.Folder).Locate(p.Dir); err != nil {
		return errors.Join(ErrLeadsOut, err)
	}
	if p.Code.Repository(p.Folder).Ignores(ctx, p.InGit(roadmap)) {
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
		text, err := p.held().ReadFile(p.InGit(file))
		if err != nil {
			return nil, err
		}
		text = p.byAddress(text)
		there, err := to.held().ReadFile(to.InGit(file))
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

// put writes files, all of them or none. They are new, apart from the roadmap, which takes the place
// of the one that is there. undo makes the place what it was.
func (p Place) put(texts map[string][]byte) (undo func() error, err error) {
	files := make(map[string][]byte, len(texts))
	for file, text := range texts {
		files[p.InGit(file)] = text
	}
	readme := p.InGit(roadmap)
	was, err := p.held().ReadFile(readme)
	text, joined := files[readme]
	if joined = joined && err == nil; joined {
		delete(files, readme)
	}
	made, err := p.held().Add(files)
	if err != nil {
		return nil, errors.Join(notWritten(err), ErrNotWritten)
	}
	if !joined {
		return func() error { return p.held().Remove(made...) }, nil
	}
	if err := p.held().WriteSync(readme, text); err != nil {
		return nil, errors.Join(fmt.Errorf("write %s: %w", readme, err), ErrNotWritten, p.held().Remove(made...))
	}
	return func() error {
		return errors.Join(p.held().Replace(map[string][]byte{readme: was}), p.held().Remove(made...))
	}, nil
}

// clear takes files out of the place, whose versions keep them. A failure is logged: the specs
// are where they should be, and [Move] tidies up here when it is called again.
func (p Place) clear(ctx context.Context, files []string) {
	if err := p.held().Remove(slices.Concat(p.inGit(files), p.above(files))...); err != nil {
		slog.Warn("spec: files that were moved are still at their old place", "folder", p.Dir, "err", err)
	}
	if _, err := p.Commit(ctx, p.Person(ctx), "specs: moved to the repository", files, Change{}); err != nil {
		slog.Warn("spec: that the specs were moved is not among their versions", "folder", p.Folder, "err", err)
	}
}
