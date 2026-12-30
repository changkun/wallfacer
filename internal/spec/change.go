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
)

// changing keeps two changes to the specs of one workspace folder apart. All of them write the roadmap,
// and some move files. The key is the folder.
var changing keylock.Locks[string]

// A Change is what an action does to the specs of a place. Every change that Wallfacer makes to
// the status of a spec is one, because the rest follows from it: a row of the roadmap says the
// status of its spec, and a link between specs leads to where the file is.
//
// It works on the texts of any version of the specs. First it is made to the files, and then its commit makes it to the last commit. What the user has edited and not committed is
// in the first and not in the second.
type Change struct {
	place  Place
	turns  []turn
	moved  map[string]string // where files go, by where they are, both as addresses
	beside []string          // what else has links to those, as paths in [Place.Versioned]
	rows   []string          // that the roadmap gets, of new specs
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
	defer changing.Lock(c.place.Folder)()
	return c.write()
}

// write is [Change.make] for a caller that holds [changing].
func (c Change) write() error {
	if err := moveFiles(c.place, c.moved); err != nil {
		return err
	}
	texts, err := c.texts()
	if err == nil {
		texts, err = c.in(texts)
	}
	if err == nil {
		err = writeTexts(c.place.Versioned(), texts)
	}
	if err != nil {
		return errors.Join(err, moveFiles(c.place, inverse(c.moved)))
	}
	return nil
}

// back returns the change that gives the specs the text again that they have now.
func (c Change) back() (Change, error) {
	back := Change{place: c.place}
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
func each(place Place, turns []turn) Change {
	made := Change{place: place}
	for _, t := range turns {
		c := Change{place: place, turns: []turn{t}}
		if err := c.write(); err != nil {
			slog.Warn("spec: change one of several specs", "folder", place.Folder, "path", t.Path, "err", err)
			continue
		}
		made = made.And(c)
	}
	return made
}

// And joins two changes of a place that move nothing. One without a spec changes nothing.
func (c Change) And(other Change) Change {
	c.place = cmp.Or(c.place, other.place)
	c.turns = slices.Concat(c.turns, other.turns)
	c.rows = slices.Concat(c.rows, other.rows)
	return c
}

// commit records the change in git. A failure is logged, because the specs already say what was
// asked for.
func (c Change) commit(ctx context.Context, subject string) {
	if _, err := c.place.Commit(ctx, c.place.Person(ctx), subject, nil, c); err != nil {
		slog.Warn("commit spec change", "workspace", c.place.Folder, "subject", subject, "err", err)
	}
}

// edit returns the change for a commit. A spec that is not in the last commit, or has no header
// there, is not changed in the next one.
func (c Change) edit() gitcommit.Edit {
	if len(c.turns)+len(c.rows) == 0 {
		return gitcommit.Edit{}
	}
	paths := append(c.place.inGit([]string{Usual}), c.beside...) // for the links in all of them
	if len(c.moved) == 0 {
		paths = c.place.inGit(c.Files())
	}
	return gitcommit.Edit{Paths: paths, Moved: c.movedInGit(), Texts: func(texts map[string]string) map[string]string {
		after, err := c.in(texts)
		if err != nil {
			slog.Debug("spec: not every spec of the change is committed", "workspace", c.place.Folder, "err", err)
		}
		return after
	}}
}

// movedInGit is where files go, by where they are, both as paths in [Place.Versioned].
func (c Change) movedInGit() map[string]string {
	moved := make(map[string]string, len(c.moved))
	for from, to := range c.moved {
		moved[c.place.InGit(from)] = c.place.InGit(to)
	}
	return moved
}

// Specs returns where the changed specs were before the change.
func (c Change) Specs() []string {
	paths := make([]string, len(c.turns))
	for i, t := range c.turns {
		paths[i] = t.at()
	}
	return paths
}

// Files returns the files that a change writes which moves nothing: its specs, and the roadmap with
// their rows.
func (c Change) Files() []string {
	if len(c.turns)+len(c.rows) == 0 {
		return nil
	}
	return append(c.Specs(), roadmap)
}

// CommitAll commits changes that moved nothing, in one commit for each place. verb says what
// was done to the specs.
func CommitAll(ctx context.Context, changes []Change, verb string) {
	byPlace := map[Place]Change{}
	for _, c := range changes {
		if before, ok := byPlace[c.place]; ok {
			c = before.And(c)
		}
		byPlace[c.place] = c
	}
	for _, c := range byPlace {
		subject := fmt.Sprintf("specs: %s %d specs", verb, len(c.turns))
		if len(c.turns) == 1 {
			subject = c.turns[0].Path + ": " + verb
		}
		c.commit(ctx, subject)
	}
}

// texts reads what the change can write, after the files have moved: the specs that it changes
// and the roadmap, and every text that can have a link to it when links have to follow. The keys
// are the paths that the files had before, in [Place.Versioned].
func (c Change) texts() (map[string]string, error) {
	var files []string
	if len(c.moved) > 0 {
		all, err := textsOf(c.place)
		if err != nil {
			return nil, fmt.Errorf("list the texts below specs: %w", err)
		}
		files = all
	} else {
		files = c.Specs()
		if info, err := os.Lstat(c.place.File(roadmap)); err == nil && info.Mode().IsRegular() {
			files = append(files, roadmap)
		}
	}
	before := inverse(c.movedInGit())
	texts := make(map[string]string, len(files))
	for _, file := range append(c.place.inGit(files), c.beside...) {
		text, err := wholefile.Read(filepath.Join(c.place.Versioned(), filepath.FromSlash(file)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		texts[cmp.Or(before[file], file)] = string(text)
	}
	return texts, nil
}

// textsOf lists the Markdown files of a place. A symbolic link is none: written, it would become
// a file of its own.
func textsOf(place Place) ([]string, error) {
	var files []string
	err := filepath.WalkDir(place.Dir, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file := place.Address(abs); d.Type().IsRegular() && Is(file) {
			files = append(files, file)
		}
		return nil
	})
	return files, err
}

// in makes the change to texts, which are named by the path before it, in [Place.Versioned]. It
// returns those that are different, named by the path after it. The error names every spec that
// cannot be changed; the others are.
func (c Change) in(texts map[string]string) (map[string]string, error) {
	var errs []error
	next := maps.Clone(texts)
	statuses := map[string]Status{}
	for _, t := range c.turns {
		file := c.place.InGit(t.at())
		text, ok := next[file]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: %w", t.Path, fs.ErrNotExist))
			continue
		}
		changed, err := t.text(text)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", t.Path, err))
			continue
		}
		next[file] = changed
		if status := statusIn(changed); status != statusIn(texts[file]) {
			statuses[t.Path] = status
		}
	}
	l := links{dir: c.place.Versioned(), moved: c.movedInGit()}
	if len(l.moved) > 0 {
		for file, text := range next {
			if isMarkdown(file) {
				next[file] = l.in(text, file)
			}
		}
	}
	if text, ok := next[c.place.InGit(roadmap)]; ok {
		next[c.place.InGit(roadmap)] = restateRows(withRows(text, c.rows), statuses)
	}
	different := map[string]string{}
	for file, text := range next {
		if text != texts[file] {
			different[cmp.Or(l.moved[file], file)] = text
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

// writeTexts writes every file, by its path in dir, or none: when one fails, those written before
// it get their old content back.
func writeTexts(dir string, texts map[string]string) error {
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
		err := write(filepath.Join(dir, filepath.FromSlash(file)), text)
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
