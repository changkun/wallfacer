// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitblame reads which commits wrote the lines of a file.
package gitblame

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"
)

// NotCommitted takes the place of a commit for lines that are in no commit yet.
const NotCommitted = -1

// A Commit is one that wrote a line.
type Commit struct {
	Hash    string
	Author  string
	Email   string // of the author
	At      time.Time
	Subject string
}

// Lines are some that follow each other and have one commit. The first line of a file is 1.
type Lines struct {
	From, To int
	Commit   int // the place in [Blame.Commits], or NotCommitted
}

// A Blame says who wrote the lines of a file, from the first line to the last one.
type Blame struct {
	Commits []Commit
	Lines   []Lines
}

// Of asks git about a file in the folder dir. more are options of git blame, and a commit when the
// file is to be read as it was there. Without one it is read as it is now. git fails for a file
// that it does not track.
func Of(ctx context.Context, dir, file string, more ...string) (Blame, error) {
	// A program that turns a file into text for a comparison can change the number of its lines.
	args := append([]string{"--no-optional-locks", "blame", "--porcelain", "--no-textconv"}, more...)
	out, err := cmdexec.Git(dir, append(args, "--", file)...).WithContext(ctx).OutputBytes()
	if err != nil {
		return Blame{}, fmt.Errorf("ask who wrote %s in %s: %w", file, dir, err)
	}
	return read(string(out))
}

// read takes the porcelain format apart: for each line of the file one with the commit and the
// number, then what is known of the commit when it is there for the first time, and the text after
// a tab.
func read(out string) (b Blame, err error) {
	places := map[string]int{}
	var now *Commit // whose facts come next
	isHead := true
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case strings.HasPrefix(line, "\t"):
			isHead = true
		case isHead:
			isHead = false
			hash, number, err := head(line)
			if err != nil {
				return Blame{}, err
			}
			at, known := places[hash]
			now = nil
			if !known {
				at = NotCommitted
				if strings.Trim(hash, "0") != "" {
					at = len(b.Commits)
					b.Commits = append(b.Commits, Commit{Hash: hash})
					now = &b.Commits[at]
				}
				places[hash] = at
			}
			b.add(number, at)
		case now != nil:
			now.learn(line)
		}
	}
	return b, nil
}

// head reads "<hash> <number in the commit> <number now> <how many follow>".
func head(line string) (hash string, number int, err error) {
	if parts := strings.Fields(line); len(parts) >= 3 {
		if number, err = strconv.Atoi(parts[2]); err == nil {
			return parts[0], number, nil
		}
	}
	return "", 0, fmt.Errorf("git blame has an unknown line: %.80q", line)
}

func (b *Blame) add(number, commit int) {
	if n := len(b.Lines); n > 0 && b.Lines[n-1].Commit == commit && b.Lines[n-1].To == number-1 {
		b.Lines[n-1].To = number
		return
	}
	b.Lines = append(b.Lines, Lines{From: number, To: number, Commit: commit})
}

func (c *Commit) learn(line string) {
	name, value, _ := strings.Cut(line, " ")
	switch name {
	case "author":
		c.Author = value
	case "author-mail":
		c.Email = strings.TrimSuffix(strings.TrimPrefix(value, "<"), ">")
	case "author-time":
		if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
			c.At = time.Unix(seconds, 0).UTC()
		}
	case "summary":
		c.Subject = value
	}
}
