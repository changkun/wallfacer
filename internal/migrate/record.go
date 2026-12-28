// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io/fs"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A record is an object of JSON that is changed field by field. All others stay as they are,
// also those that this package does not know.
type record struct {
	fields  map[string]jsontext.Value
	changed bool
	fault   error // of a value that could not be written
}

// parse reads a record, and into known the fields that somebody wants to look at.
func parse(raw []byte, known any) (*record, error) {
	r := &record{}
	if err := json.Unmarshal(raw, &r.fields, jsonopt.Read); err != nil {
		return nil, err
	}
	if r.fields == nil {
		return nil, errors.New("null is no record")
	}
	return r, json.Unmarshal(raw, known, jsonopt.Read)
}

func (r *record) set(name string, value any) {
	raw, err := json.Marshal(value, jsonopt.Write)
	r.fields[name], r.changed, r.fault = raw, true, errors.Join(r.fault, err)
}

func (r *record) drop(names ...string) {
	for _, name := range names {
		if _, there := r.fields[name]; there {
			delete(r.fields, name)
			r.changed = true
		}
	}
}

// line returns the record without a line break in it, and file as a file holds it.
func (r *record) line() ([]byte, error) { return r.text() }

func (r *record) file() ([]byte, error) { return r.text(jsontext.WithIndent("  ")) }

func (r *record) text(form ...json.Options) ([]byte, error) {
	raw, err := json.Marshal(r.fields, append(form, jsonopt.Write)...)
	return raw, errors.Join(r.fault, err)
}

// replaceLines gives a file of records, one on a line, those that convert returns. It returns
// nil for one that stays. A line that cannot be read stays too, as those who read the file
// pass over it. A file that is not there has none.
func (a *aside) replaceLines(file string, convert func(line []byte) (*record, error)) error {
	was, err := wholefile.Read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var is bytes.Buffer
	changed := false
	for line := range bytes.Lines(was) {
		r, err := convert(line)
		if err != nil {
			logger.Main.Warn("a line that cannot be read stays as it is", "file", file, "error", err)
		}
		if err != nil || r == nil || !r.changed {
			is.Write(line)
			continue
		}
		text, err := r.line()
		if err != nil {
			return err
		}
		is.Write(append(text, '\n'))
		changed = true
	}
	if !changed {
		return nil
	}
	return a.replace(file, is.Bytes())
}
