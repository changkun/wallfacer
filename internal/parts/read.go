// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package parts

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"latere.ai/x/pkg/llmjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// written is the file as the lead has written it.
type written struct {
	Why     string                    `json:"why"`
	Parts   []entry                   `json:"parts"`
	Cancel  []string                  `json:"cancel"`
	Unknown map[string]jsontext.Value `json:",embed"`
}

// entry is a part as the lead has written it. A field that it has left out is nil.
type entry struct {
	Name    string                    `json:"name"`
	Do      *string                   `json:"do"`
	Done    []string                  `json:"done"`
	After   []string                  `json:"after"`
	Reads   *bool                     `json:"reads"`
	Size    *string                   `json:"size"`
	Review  *string                   `json:"review"`
	Agent   *string                   `json:"agent"`
	Unknown map[string]jsontext.Value `json:",embed"`
}

// fieldsOf returns what the fields of written or of entry are called in the file.
func fieldsOf(is any) (names []string) {
	for field := range reflect.TypeOf(is).Fields() {
		if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// over returns the part that p becomes with this entry. What the entry leaves out stays.
func (e entry) over(p Part) Part {
	p.Name = strings.TrimSpace(e.Name)
	set(&p.Do, e.Do)
	set(&p.Size, e.Size)
	set(&p.Review, e.Review)
	set(&p.Agent, e.Agent)
	if e.Done != nil {
		p.Done = each(e.Done, oneLine)
	}
	if e.After != nil {
		p.After = each(e.After, strings.TrimSpace)
	}
	if e.Reads != nil {
		p.Reads = *e.Reads
	}
	return p
}

func set(field, to *string) {
	if to != nil {
		*field = strings.TrimSpace(*to)
	}
}

// read reads a file, or says why it cannot be read. A fence around the JSON and broken lines in its
// texts are no mistakes: models write both often, and what they mean is clear.
func read(content string) (is written, wrong string) {
	text := llmjson.Unfence(content)
	if text == "" {
		return written{}, ""
	}
	err := json.Unmarshal([]byte(llmjson.EscapeControls(text)), &is, jsonopt.Read)
	if err == nil {
		return is, ""
	}
	at, says := problemOf(err)
	fence, _, _ := strings.Cut(content, text)
	return written{}, fmt.Sprintf("line %d: %s", strings.Count(fence, "\n")+lineOf(text, at), says)
}

// lineOf returns the line of a text on which its byte at is, counted after the text was escaped.
func lineOf(text string, at int64) int {
	var ends []int // of the lines
	for i := range len(text) {
		if text[i] == '\n' {
			ends = append(ends, i+1)
		}
	}
	return 1 + sort.Search(len(ends), func(i int) bool { return int64(len(llmjson.EscapeControls(text[:ends[i]]))) > at })
}

// problemOf returns where JSON cannot be read, and why.
func problemOf(err error) (at int64, says string) {
	if e, ok := errors.AsType[*json.SemanticError](err); ok {
		return e.ByteOffset, whatItHasToBe(e.JSONPointer, e.GoType)
	}
	e, ok := errors.AsType[*jsontext.SyntacticError](err)
	switch {
	case !ok:
		return 0, err.Error()
	case errors.Is(e, io.ErrUnexpectedEOF):
		return e.ByteOffset, "the JSON ends too early"
	}
	return e.ByteOffset, e.Err.Error()
}

func whatItHasToBe(where jsontext.Pointer, is reflect.Type) string {
	what := "the plan"
	if name := where.LastToken(); name != "" {
		what = strconv.Quote(name)
		if _, err := strconv.Atoi(name); err == nil {
			what = "each entry of " + strconv.Quote(where.Parent().LastToken())
		}
	}
	kind := "an object"
	switch is.Kind() {
	case reflect.String:
		kind = "a text"
	case reflect.Bool:
		kind = "true or false"
	case reflect.Slice:
		kind = "a list"
	}
	return what + " has to be " + kind
}
