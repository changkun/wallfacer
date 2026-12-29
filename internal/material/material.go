// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package material hands an agent what it has to read. What is short stands in its prompt. What
// is long is a file that the prompt names: an agent pays for all of its prompt and seldom needs
// all of a long text, and a prompt has an end, behind which the rest of the text would be lost.
package material

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Limit is how many characters may stand in a prompt.
const Limit = 4000

// Piece is a text to read.
type Piece struct {
	Name string // of its file, should it become one
	Text string
	At   time.Time // when it began; zero for a text that has no time
}

// Folder has the files of one prompt. It is made with the first of them.
type Folder struct {
	parent string
	path   string
}

// In returns a folder that will be made in parent, or for "" where the system has its
// temporary files.
func In(parent string) *Folder { return &Folder{parent: parent} }

// Path is where the files are. It is empty as long as everything stands in the prompt, and an
// agent then needs no tool to read it.
func (f *Folder) Path() string { return f.path }

// Tell returns what the prompt says in the place of the pieces: their texts one after the
// other when these are short together, and otherwise the names of the files that it has made
// of them. Names must be different within a folder.
func (f *Folder) Tell(pieces ...Piece) (string, error) {
	var all []string
	length := 0
	for _, p := range pieces {
		text := strings.TrimRight(p.Text, "\n")
		all = append(all, text)
		length += utf8.RuneCountInString(text)
	}
	if length <= Limit {
		return strings.Join(all, "\n\n"), nil
	}
	if err := f.make(); err != nil {
		return "", err
	}
	var said strings.Builder
	fmt.Fprintf(&said, "(Too long to stand here. It is in the folder %s, which has it in full. Read what you need of it:", f.path)
	for _, p := range pieces {
		if err := os.WriteFile(filepath.Join(f.path, p.Name), []byte(p.Text), 0o600); err != nil {
			return "", fmt.Errorf("write what an agent has to read: %w", err)
		}
		said.WriteString("\n- " + p.Name + ", " + size(len(p.Text)))
		if !p.At.IsZero() {
			said.WriteString(", began " + p.At.Format(time.RFC3339))
		}
	}
	said.WriteString(")")
	return said.String(), nil
}

func (f *Folder) make() error {
	if f.path != "" {
		return nil
	}
	path, err := os.MkdirTemp(f.parent, "wallfacer-material-*")
	if err != nil {
		return fmt.Errorf("make a folder for what an agent has to read: %w", err)
	}
	// An agent may only read what lies in its folder, and compares the real paths.
	if f.path, err = filepath.EvalSymlinks(path); err != nil {
		f.path = path
	}
	return nil
}

// Remove takes the files away, when there are any.
func (f *Folder) Remove() error {
	if f.path == "" {
		return nil
	}
	return os.RemoveAll(f.path)
}

// size returns a number of bytes for a reader who decides whether to read all of them.
func size(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%d KB", (n+500)/1000)
}
