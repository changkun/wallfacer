// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package routetypes_test

import (
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/apicontract/routetypes"
)

// module writes a small server whose package is made of the given code, and returns its folder.
func module(t *testing.T, server string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module example.test/server\n\ngo 1.27\n",
		"internal/reply/reply.go": `package reply

import "net/http"

func JSON(w http.ResponseWriter, status int, v any) {}
`,
		"internal/failure/failure.go": `package failure

import "net/http"

type Failure struct{}

func (Failure) Answer(w http.ResponseWriter, r *http.Request, cause error) {}

func Decode[T any](w http.ResponseWriter, r *http.Request) (*T, bool) { return new(T), true }

func DecodeOptional[T any](w http.ResponseWriter, r *http.Request) (*T, bool) { return new(T), true }
`,
		"internal/notes/notes.go": "package notes\n\ntype Note struct{ Text string }\n",
		"internal/web/web.go":     "package web\n\n" + server,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// said returns a route in one line.
func said(r routetypes.Route) string {
	var parts []string
	if r.Body != nil {
		reads := "takes "
		if r.Body.Optional {
			reads = "may take "
		}
		parts = append(parts, reads+types.ExprString(r.Body.Type)+" of "+r.Body.Dir)
	}
	for _, t := range r.Answers {
		parts = append(parts, "gives "+types.TypeString(t, (*types.Package).Name))
	}
	if r.Empty {
		parts = append(parts, "gives nothing")
	}
	if r.Other {
		parts = append(parts, "gives something else")
	}
	return strings.Join(parts, ", ")
}

const imports = `import (
	"io"
	"net/http"

	"example.test/server/internal/failure"
	"example.test/server/internal/notes"
	"example.test/server/internal/reply"
)

`

func TestRead(t *testing.T) {
	all, err := routetypes.Read(module(t, imports+`
type server struct{ kept []notes.Note }

type change struct{ Text string }

type endpoint struct {
	on     string
	handle http.HandlerFunc
}

func (s *server) table() map[string]endpoint {
	return map[string]endpoint{
		"Show":  {on: "/note", handle: s.show},
		"Write": {on: "/note", handle: signedIn(s.write)},
	}
}

func (s *server) others() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"List":    s.list,
		"Changed": signedIn(withNote(s.changed)),
		"Search":  func(w http.ResponseWriter, r *http.Request) { page(w, 200, s.kept) },
		"Count":   func(w http.ResponseWriter, r *http.Request) { page(w, 200, map[string]int{}) },
		"Remove":  s.remove,
		"Sound":   s.sound,
		"Again":   s.again,
	}
}

// signedIn takes a handler and makes one.
func signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Key") == "" {
			failure.Failure{}.Answer(w, r, nil)
			return
		}
		next(w, r)
	}
}

func withNote(next func(http.ResponseWriter, *http.Request, notes.Note)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, notes.Note{}) }
}

// give and page answer for others, with a value that says nothing here.
func give(w http.ResponseWriter, v any, err error) {
	if err != nil {
		reply.JSON(w, http.StatusBadGateway, err.Error())
		return
	}
	reply.JSON(w, http.StatusOK, v)
}

func page[T any](w http.ResponseWriter, status int, v T) { reply.JSON(w, status, v) }

func (s *server) show(w http.ResponseWriter, r *http.Request) { give(w, &s.kept[0], nil) }

func (s *server) write(w http.ResponseWriter, r *http.Request) {
	if _, ok := failure.Decode[change](w, r); ok {
		give(w, s.kept[0], nil)
	}
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("one") {
		s.show(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, s.kept)
}

func (s *server) changed(w http.ResponseWriter, r *http.Request, n notes.Note) {
	if _, ok := failure.DecodeOptional[struct{ To string }](w, r); ok {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) remove(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func (s *server) sound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "audio/wav")
	io.WriteString(w, "sound")
}

func (s *server) again(w http.ResponseWriter, r *http.Request) {
	if r.Method == "" {
		s.again(w, r)
	}
	reply.JSON(w, http.StatusOK, change{})
}
`), "internal/web")
	if err != nil {
		t.Fatal(err)
	}
	got := all[0]
	for name, want := range map[string]string{
		"Show":    "gives *notes.Note",
		"Write":   "takes change of internal/web, gives notes.Note",
		"List":    "gives *notes.Note, gives []notes.Note",
		"Changed": "may take struct{To string} of internal/web, gives nothing",
		"Search":  "gives []notes.Note",
		"Count":   "gives map[string]int",
		"Remove":  "gives nothing",
		"Sound":   "gives something else",
		"Again":   "gives web.change",
	} {
		if is := said(got[name]); is != want {
			t.Errorf("%s %s; want: %s", name, is, want)
		}
		delete(got, name)
	}
	if len(got) > 0 {
		t.Errorf("there are other routes: %v", got)
	}
}

// What the console cannot be told is reported with its place, all of it at once.
func TestRead_WhatCannotBeRead(t *testing.T) {
	_, err := routetypes.Read(module(t, imports+`
var routes = map[string]http.HandlerFunc{
	"Open":     func(w http.ResponseWriter, r *http.Request) { reply.JSON(w, 200, map[string]any{}) },
	"Elsewhere": http.NotFound,
	"Copies":   func(w http.ResponseWriter, r *http.Request) { io.Copy(w, r.Body) },
	"Stored":   func(w http.ResponseWriter, r *http.Request) { stored(w, r) },
	"Twice":    func(w http.ResponseWriter, r *http.Request) { failure.Decode[int](w, r); failure.Decode[string](w, r) },
	"Guessed":  func(w http.ResponseWriter, r *http.Request) { read[int](w, r) },
	"Inferred": func(w http.ResponseWriter, r *http.Request) { how := failure.Decode[int]; how(w, r) },
	"Fine":     func(w http.ResponseWriter, r *http.Request) { reply.JSON(w, 200, []notes.Note{}) },
}

var stored http.HandlerFunc

func read[T any](w http.ResponseWriter, r *http.Request) { failure.Decode[T](w, r) }
`), "internal/web")
	for _, want := range []string{
		"route Open: ", "web.go:14:", "the answer is of the type map[string]any",
		"route Elsewhere: ", "the handler net/http.NotFound is not in this module",
		"route Copies: ", "whether io.Copy writes the answer is not known here",
		"route Stored: ", "the function stored is not known here",
		"route Twice: ", "the body is read in two places",
		"route Guessed: ", "the type of the body is a type parameter",
		"route Inferred: ", "the function how is not known here",
	} {
		if !strings.Contains(fmt.Sprint(err), want) {
			t.Errorf("%q is not in: %v", want, err)
		}
	}
	if strings.Contains(fmt.Sprint(err), "Fine") {
		t.Errorf("a route that can be read is in: %v", err)
	}
}

func TestRead_CodeThatDoesNotCompile(t *testing.T) {
	if _, err := routetypes.Read(module(t, "var a int = \"b\"\n"), "internal/web"); err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Errorf("the code was read: %v", err)
	}
	if _, err := routetypes.Read(filepath.Join(t.TempDir(), "gone"), "internal/web"); err == nil {
		t.Error("a folder that does not exist was read")
	}
}
