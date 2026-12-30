// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package jsonlines reads and writes files with a JSON value on each line, of which one bad line
// does not take the others along.
package jsonlines

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// ErrTooLong is why a line is left out that is longer than the reader wants to hold.
var ErrTooLong = errors.New("the line is too long")

// Read returns the values in a file, and none when there is no file. A line that is no T, or
// that has more than most bytes, is left out, and skipped is told its number and the reason.
func Read[T any](file string, most int, skipped func(line int, why error)) ([]T, error) {
	f, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // it was only read

	var values []T
	r := bufio.NewReaderSize(f, 64<<10) // most lines fit, so they are read in one piece
	for n := 1; ; n++ {
		line, err := next(r, most)
		switch {
		case errors.Is(err, io.EOF):
			return values, nil
		case errors.Is(err, ErrTooLong):
			skipped(n, fmt.Errorf("%w: more than %d bytes", ErrTooLong, most))
			continue
		case err != nil:
			return values, err
		case len(line) == 0:
			continue
		}
		var v T
		if err := json.Unmarshal(line, &v, jsonopt.Read); err != nil {
			skipped(n, err)
			continue
		}
		values = append(values, v)
	}
}

// next reads one line. Of one that is too long it holds nothing, but reads to its end, so
// that the line after it can be read, which a bufio.Scanner cannot.
func next(r *bufio.Reader, most int) (line []byte, err error) {
	begun, long := false, false
	for more := true; more; begun = true {
		var part []byte
		part, more, err = r.ReadLine()
		if errors.Is(err, io.EOF) && begun {
			break // the last line has as many bytes as are read at once, and no end
		}
		if err != nil {
			return nil, err
		}
		if long = long || len(line)+len(part) > most; long {
			line = nil
		} else {
			line = append(line, part...)
		}
	}
	if long {
		return nil, ErrTooLong
	}
	return line, nil
}

// Append writes a value on a line of its own at the end of a file, which it makes when there is
// none. The line is written in one piece, so those of several writers do not mix.
func Append(file string, value any) error {
	line, err := json.Marshal(value, jsonopt.Write)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}
