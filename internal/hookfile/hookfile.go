// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package hookfile is the file with which a repository brings its own hooks, and what the
// person of this computer has answered to it. Whoever can write to a repository can change the
// file, so nothing of it runs before the person has read it and allowed it as it is.
package hookfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/pkg/unseen"
)

// Name is what the file is called. It is at the root of the repository.
const Name = "wallfacer.yaml"

// largest is how large the file can be, in bytes. A person has to read it.
const largest = 64 << 10

// A File is one version of the file of a repository.
type File struct {
	Folder string // of the workspace, which is in the repository or is a folder without one
	// Hooks are those of the file. A moment that it does not name is up to the workspace, and
	// one with an empty list has nothing that runs.
	Hooks hooks.Hooks
	// Fault says in a sentence why the file cannot be used. It has no hooks then.
	Fault string
	// Sum tells the version from every other one, and from the same file of another folder.
	Sum string

	content []byte
}

func newFile(folder string, content []byte) *File {
	f := &File{Folder: folder, Sum: sum(folder, content), content: content}
	var err error
	if f.Hooks, err = parse(content); err != nil {
		f.Fault = err.Error()
	}
	return f
}

// In returns the file as a version of another folder: that of a working copy is one of the
// repository once the work is there.
func (f *File) In(folder string) *File {
	other := *f
	other.Folder, other.Sum = folder, sum(folder, f.content)
	return &other
}

func sum(folder string, content []byte) string {
	all := sha256.Sum256(slices.Concat([]byte(folder), []byte("\n"), content))
	return hex.EncodeToString(all[:])
}

// fault is why a file cannot be used, in a sentence for the person.
type fault string

func (f fault) Error() string { return string(f) }

func faultf(format string, args ...any) error { return fault(fmt.Sprintf(format, args...)) }

var (
	errNoFile  = faultf("%s has to be a file, not a folder or a link.", Name)
	errTooLong = faultf("%s is larger than %d KB.", Name, largest>>10)
)

// parse returns the hooks of a file. Its error is a [fault].
func parse(content []byte) (hooks.Hooks, error) {
	content = bytes.TrimPrefix(content, []byte("\uFEFF")) // which some editors on Windows write
	switch {
	case len(content) > largest:
		return nil, errTooLong
	case !utf8.Valid(content):
		return nil, faultf("%s is not a text in UTF-8.", Name)
	}
	at := 0
	for line := range bytes.Lines(content) {
		at++
		if r, found := unseen.In(strings.TrimRight(string(line), "\r\n")); found {
			return nil, faultf("Line %d of %s has an invisible character (%U).", at, Name, r)
		}
	}
	if err := checkValues(content); err != nil {
		return nil, err
	}
	var file struct {
		Hooks hooks.Hooks
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		return nil, whyNot(err)
	}
	return tidy(file.Hooks)
}

// checkValues looks at what is written in the file with an escape: there the characters of a
// value are others than those of its line.
func checkValues(content []byte) error {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var first, next yaml.Node
	if err := decoder.Decode(&first); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return whyNot(err)
	}
	if err := decoder.Decode(&next); !errors.Is(err, io.EOF) {
		return faultf("%s has more than one document.", Name)
	}
	return checkNode(&first)
}

func checkNode(n *yaml.Node) error {
	if n.ShortTag() == "!!binary" { // its value is another one than what is looked at here
		return wrongValue(n.Line)
	}
	for line := range strings.Lines(n.Value) {
		if r, found := unseen.In(strings.TrimSuffix(line, "\n")); found {
			return faultf("The value in line %d of %s has an invisible character (%U).", n.Line, Name, r)
		}
	}
	for _, part := range n.Content {
		if err := checkNode(part); err != nil {
			return err
		}
	}
	return nil
}

func wrongValue(line int) error {
	return faultf("Line %d of %s has a value that does not belong there.", line, Name)
}

var (
	unknownKey = regexp.MustCompile(`^line (\d+): field (.+) not found in type `)
	twice      = regexp.MustCompile(`^line (\d+): mapping key "(.+)" already defined`)
	atLine     = regexp.MustCompile(`\bline (\d+): `)
)

// whyNot puts into a sentence what the reader of YAML has found.
func whyNot(err error) error {
	if types, ok := errors.AsType[*yaml.TypeError](err); ok {
		if at := unknownKey.FindStringSubmatch(types.Errors[0]); at != nil {
			return faultf("Line %s of %s has the unknown key “%s”.", at[1], Name, at[2])
		}
		if at := twice.FindStringSubmatch(types.Errors[0]); at != nil {
			return faultf("Line %s of %s has the key “%s” a second time.", at[1], Name, at[2])
		}
		if at := atLine.FindStringSubmatch(types.Errors[0]); at != nil {
			return faultf("Line %s of %s has a value that does not belong there.", at[1], Name)
		}
	}
	if at := atLine.FindStringSubmatch(err.Error()); at != nil {
		return faultf("%s is not valid YAML, see line %s.", Name, at[1])
	}
	return faultf("%s is not valid YAML.", Name)
}

// tidy returns the hooks as they run. A key without a value has nothing to say, while an empty
// list says that nothing runs.
func tidy(all hooks.Hooks) (hooks.Hooks, error) {
	maps.DeleteFunc(all, func(_ hooks.Moment, list []hooks.Hook) bool { return list == nil })
	for _, moment := range slices.Sorted(maps.Keys(all)) {
		for at, hook := range all[moment] {
			// The shell of Windows runs only the first line, and the others go on after one
			// that has failed.
			if strings.ContainsAny(strings.TrimSpace(hook.Run)+strings.TrimSpace(hook.Windows), "\n\r") {
				return nil, faultAt(moment, at+1, "A command has to be on one line.")
			}
		}
	}
	tidy, err := all.Tidy()
	if err == nil {
		return tidy, nil
	}
	refused, isPlaced := errors.AsType[*hooks.NotTaken](err)
	answer, isKnown := hooks.Failure(err)
	switch {
	case !isPlaced || !isKnown:
		return nil, faultf("%s cannot be used.", Name)
	case errors.Is(err, hooks.ErrMoment):
		return nil, faultf("%s has the unknown key “%s” in its hooks.", Name, refused.Moment)
	}
	return nil, faultAt(refused.Moment, refused.At, answer.Message())
}

func faultAt(moment hooks.Moment, at int, why string) error {
	where := fmt.Sprintf("Hook %d of “%s” in %s is not valid.", at, moment, Name)
	if at == 0 {
		where = fmt.Sprintf("The list “%s” in %s is not valid.", moment, Name)
	}
	return fault(sentence.All(where, why))
}
