// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/pkg/keylock"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// changing keeps two changes to the specs of one folder apart. All of them write the roadmap,
// and some move files. The key is the folder.
var changing keylock.Locks[string]

// A Change is what an action does to the specs of a folder. Every change that Wallfacer makes to
// the status of a spec is one, because the rest follows from it: a row of the roadmap says the
// status of its spec, and a link between specs leads to where the file is.
//
// It works on the texts of any version of the specs. First it is made to the files in the folder,
// and then its commit makes it to the last commit. What the user has edited and not committed is
// in the first and not in the second.
type Change struct {
	folder string
	turns  []turn
	moved  map[string]string // where files go, by where they are, relative to the folder
}

// A turn is what becomes of the text of one spec.
type turn struct {
	File
	text func(text string) (string, error)
}

// with sets fields of the header, and the date of the last update to today if they have none.
func (f File) with(fields map[string]any) turn {
	updates := map[string]any{"updated": time.Now()}
	maps.Copy(updates, fields)
	return turn{f, func(text string) (string, error) { return withFields(text, updates) }}
}

// as gives the spec a text of its own.
func (f File) as(text string) turn {
	return turn{f, func(string) (string, error) { return text, nil }}
}

// make makes the change, all of it or nothing.
func (c Change) make() error {
	defer changing.Lock(c.folder)()
	return c.write()
}

// write is [Change.make] for a caller that holds [changing].
func (c Change) write() error {
	if err := moveFiles(c.folder, c.moved); err != nil {
		return err
	}
	texts, err := c.texts()
	if err == nil {
		texts, err = c.in(texts)
	}
	if err == nil {
		err = writeTexts(c.folder, texts)
	}
	if err != nil {
		return errors.Join(err, moveFiles(c.folder, inverse(c.moved)))
	}
	return nil
}

// back returns the change that gives the specs the text again that they have now.
func (c Change) back() (Change, error) {
	back := Change{folder: c.folder}
	for _, t := range c.turns {
		text, err := wholefile.Read(t.Abs)
		if err != nil {
			return Change{}, fmt.Errorf("read %s: %w", t.Path, err)
		}
		back.turns = append(back.turns, t.as(string(text)))
	}
	return back, nil
}

// each makes the turns one by one, so that one that fails holds up no other. That one is logged
// and is not in the change. The caller holds [changing].
func each(folder string, turns []turn) Change {
	made := Change{folder: folder}
	for _, t := range turns {
		c := Change{folder: folder, turns: []turn{t}}
		if err := c.write(); err != nil {
			slog.Warn("spec: change one of several specs", "folder", folder, "path", t.Path, "err", err)
			continue
		}
		made = made.And(c)
	}
	return made
}

// And joins two changes of a folder that move nothing. One without a spec changes nothing.
func (c Change) And(other Change) Change {
	c.folder = cmp.Or(c.folder, other.folder)
	c.turns = slices.Concat(c.turns, other.turns)
	return c
}

// commit records the change in git. A failure is logged, because the specs already say what was
// asked for.
func (c Change) commit(ctx context.Context, subject string) {
	if _, err := gitcommit.FilesAndEdit(ctx, c.folder, workcopy.PersonOf(ctx, c.folder), subject, nil, c.Edit()); err != nil {
		slog.Warn("commit spec change", "workspace", c.folder, "subject", subject, "err", err)
	}
}

// Edit returns the change for a commit. A spec that is not in the last commit, or has no header
// there, is not changed in the next one.
func (c Change) Edit() gitcommit.Edit {
	if len(c.turns) == 0 {
		return gitcommit.Edit{}
	}
	paths := []string{"specs"} // for the links in all of them
	if len(c.moved) == 0 {
		paths = append(c.Specs(), roadmap)
	}
	return gitcommit.Edit{Paths: paths, Moved: c.moved, Texts: func(texts map[string]string) map[string]string {
		after, err := c.in(texts)
		if err != nil {
			slog.Debug("spec: not every spec of the change is committed", "workspace", c.folder, "err", err)
		}
		return after
	}}
}

// Specs returns where the changed specs were before the change, relative to the folder.
func (c Change) Specs() []string {
	paths := make([]string, len(c.turns))
	for i, t := range c.turns {
		paths[i] = t.Rel()
	}
	return paths
}

// CommitAll commits changes that moved nothing, in one commit for each folder. verb says what
// was done to the specs.
func CommitAll(ctx context.Context, changes []Change, verb string) {
	byFolder := map[string]Change{}
	for _, c := range changes {
		if before, ok := byFolder[c.folder]; ok {
			c = before.And(c)
		}
		byFolder[c.folder] = c
	}
	for _, c := range byFolder {
		subject := fmt.Sprintf("specs: %s %d specs", verb, len(c.turns))
		if len(c.turns) == 1 {
			subject = c.turns[0].Path + ": " + verb
		}
		c.commit(ctx, subject)
	}
}

// texts reads what the change can write, after the files have moved: the specs that it changes
// and the roadmap, and every text below specs/ when links have to follow. The keys are the paths
// that the files had before.
func (c Change) texts() (map[string]string, error) {
	var files []string
	if len(c.moved) > 0 {
		all, err := textsBelowSpecs(c.folder)
		if err != nil {
			return nil, fmt.Errorf("list the texts below specs: %w", err)
		}
		files = all
	} else {
		files = c.Specs()
		if info, err := os.Lstat(filepath.Join(c.folder, filepath.FromSlash(roadmap))); err == nil && info.Mode().IsRegular() {
			files = append(files, roadmap)
		}
	}
	before := inverse(c.moved)
	texts := make(map[string]string, len(files))
	for _, file := range files {
		text, err := wholefile.Read(filepath.Join(c.folder, filepath.FromSlash(file)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		texts[cmp.Or(before[file], file)] = string(text)
	}
	return texts, nil
}

// textsBelowSpecs lists the Markdown files below specs/. A symbolic link is none: written, it
// would become a file of its own.
func textsBelowSpecs(folder string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(filepath.Join(folder, "specs"), func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file := (File{Folder: folder, Abs: abs}).Rel(); d.Type().IsRegular() && Is(file) {
			files = append(files, file)
		}
		return nil
	})
	return files, err
}

// in makes the change to texts, which are named by the path before it. It returns those that are
// different, named by the path after it. The error names every spec that cannot be changed; the
// others are.
func (c Change) in(texts map[string]string) (map[string]string, error) {
	var errs []error
	next := maps.Clone(texts)
	statuses := map[string]Status{}
	for _, t := range c.turns {
		text, ok := next[t.Rel()]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: %w", t.Path, fs.ErrNotExist))
			continue
		}
		changed, err := t.text(text)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Path, err))
			continue
		}
		next[t.Rel()] = changed
		if status := statusIn(changed); status != statusIn(texts[t.Rel()]) {
			statuses[t.Path] = status
		}
	}
	if len(c.moved) > 0 {
		l := links{folder: c.folder, moved: c.moved}
		for file, text := range next {
			if Is(file) {
				next[file] = l.in(text, file)
			}
		}
	}
	if text, ok := next[roadmap]; ok {
		next[roadmap] = restateRows(text, statuses)
	}
	different := map[string]string{}
	for file, text := range next {
		if text != texts[file] {
			different[cmp.Or(c.moved[file], file)] = text
		}
	}
	return different, errors.Join(errs...)
}

// statusIn returns the status that the text of a spec says, or "" for one without a header.
func statusIn(text string) Status {
	s, err := ParseBytes([]byte(text), "")
	if err != nil {
		return ""
	}
	return s.Status
}

// writeTexts writes every file or none: when one fails, those written before it get their old
// content back.
func writeTexts(folder string, texts map[string]string) error {
	type original struct {
		path string
		data []byte
		mode fs.FileMode
	}
	var written []original
	write := func(path, text string) error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		data, err := wholefile.Read(path)
		if err != nil {
			return err
		}
		if err := wholefile.Write(path, []byte(text), info.Mode()); err != nil {
			return err
		}
		written = append(written, original{path, data, info.Mode()})
		return nil
	}
	for file, text := range texts {
		err := write(filepath.Join(folder, filepath.FromSlash(file)), text)
		if err == nil {
			continue
		}
		err = fmt.Errorf("write %s: %w", file, err)
		for _, o := range written {
			if back := wholefile.Write(o.path, o.data, o.mode); back != nil {
				err = errors.Join(err, fmt.Errorf("restore %s: %w", o.path, back))
			}
		}
		return err
	}
	return nil
}
