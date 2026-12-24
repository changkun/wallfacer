// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package jsonopt

import (
	"encoding/json/v2"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestWriteKeepsWhatEncodingJSONWrote pins each v1 behaviour Write restores to
// the bytes encoding/json produced for the same value.
func TestWriteKeepsWhatEncodingJSONWrote(t *testing.T) {
	type record struct {
		Tags  []string       `json:"tags"`
		Meta  map[string]int `json:"meta"`
		Empty []string       `json:"empty"`
	}
	tests := []struct {
		name string
		in   any
		want string
	}{
		{"a nil slice and a nil map are null, an empty slice is []", record{Empty: []string{}}, `{"tags":null,"meta":null,"empty":[]}`},
		{"map keys are sorted", map[string]int{"b": 1, "a": 2, "B": 3}, `{"B":3,"a":2,"b":1}`},
		{"a bad byte becomes U+FFFD", "a\xffb", "\"a\uFFFDb\""},
		{"markup and line separators are escaped", "<a>&\u2028\u2029", `"\u003ca\u003e\u0026\u2028\u2029"`},
		{"nil values inside an interface are null", map[string]any{"s": []string(nil), "m": map[string]int(nil)}, `{"m":null,"s":null}`},
	}
	for _, tc := range tests {
		got, err := json.Marshal(tc.in, Write)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if string(got) != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

// TestIndentIsTwoSpaces pins the layout json.MarshalIndent(v, "", "  ") wrote,
// an empty array and an empty object on one line included.
func TestIndentIsTwoSpaces(t *testing.T) {
	got, err := json.Marshal(map[string]any{"a": []int{}, "b": map[string]any{}, "c": []any{1, map[string]any{"x": nil}}}, Write, Indent)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": [],\n  \"b\": {},\n  \"c\": [\n    1,\n    {\n      \"x\": null\n    }\n  ]\n}"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestReadAcceptsWhatEncodingJSONAccepted feeds Read the three inputs v2
// rejects or ignores by default.
func TestReadAcceptsWhatEncodingJSONAccepted(t *testing.T) {
	type record struct {
		Name string `json:"name"`
	}
	tests := []struct {
		name, in, want string
	}{
		{"a name in another letter case", `{"NAME":"x"}`, "x"},
		{"a repeated name, the last value winning", `{"name":"x","name":"y"}`, "y"},
		{"a string with a bad byte", "{\"name\":\"a\xffb\"}", "a\uFFFDb"},
	}
	for _, tc := range tests {
		var got record
		if err := json.Unmarshal([]byte(tc.in), &got, Read); err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Name != tc.want {
			t.Errorf("%s: name = %q, want %q", tc.name, got.Name, tc.want)
		}
		// The same input under the v2 defaults is what the option is there for.
		var strict record
		if err := json.Unmarshal([]byte(tc.in), &strict, json.DefaultOptionsV2()); err == nil && strict.Name == tc.want {
			t.Errorf("%s: the v2 defaults read it the same way, so Read no longer changes anything here", tc.name)
		}
	}
}

// minArgs is the number of arguments each encoding/json/v2 function takes
// before its options.
var minArgs = map[string]int{
	"Marshal":         1,
	"MarshalWrite":    2,
	"MarshalEncode":   2,
	"Unmarshal":       2,
	"UnmarshalRead":   2,
	"UnmarshalDecode": 2,
}

// goFiles parses every Go file of the module, test files included. Hidden
// directories, node_modules and testdata are left out: the first two hold
// other trees, and a program under testdata stands in for a foreign tool.
func goFiles(t *testing.T) (*token.FileSet, []*ast.File) {
	t.Helper()
	_, source, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(source), "..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("the module root is not three directories above this file: %v", err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 100 {
		t.Fatalf("parsed %d Go files; the walk no longer reaches the tree", len(files))
	}
	return fset, files
}

// importName returns the name file refers to the package at path by, or ""
// when file does not import it.
func importName(file *ast.File, path, defaultName string) string {
	for _, spec := range file.Imports {
		if p, _ := strconv.Unquote(spec.Path.Value); p != path {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return defaultName
	}
	return ""
}

// TestEveryJSONCallPassesAnOption reads the tree for calls into
// encoding/json/v2 that pass no option. Such a call compiles and looks
// ordinary, and takes the v2 defaults: [] where a stored file holds null, map
// keys in no fixed order, names matched by exact case. The package comment
// says why the tree does not write or read that way.
func TestEveryJSONCallPassesAnOption(t *testing.T) {
	fset, files := goFiles(t)
	calls := 0
	for _, file := range files {
		pkg := importName(file, "encoding/json/v2", "json")
		if pkg == "" {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != pkg {
				return true
			}
			fixed, ok := minArgs[sel.Sel.Name]
			if !ok {
				return true
			}
			calls++
			if len(call.Args) <= fixed {
				t.Errorf("%s: %s.%s passes no option and takes the v2 defaults; pass jsonopt.Write to a marshal and jsonopt.Read to an unmarshal",
					fset.Position(call.Pos()), pkg, sel.Sel.Name)
			}
			return true
		})
	}
	if calls < 100 {
		t.Fatalf("found %d calls into encoding/json/v2; the scan no longer recognizes them", calls)
	}
}

// omitzeroKind names the kind of a field type for which omitempty means
// something else under v2 than it did under v1, or "" for any other type. It
// reads the type as written, so a named type whose underlying type is one of
// these is not recognized; the round-trip records under each package's
// testdata hold those.
func omitzeroKind(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		if isTime(e.X) {
			return ""
		}
		return "pointer"
	case *ast.InterfaceType:
		return "interface"
	case *ast.Ident:
		switch e.Name {
		case "bool":
			return "bool"
		case "any":
			return "interface"
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "float32", "float64":
			return "number"
		}
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && id.Name == "jsontext" && e.Sel.Name == "Value" {
			return "raw JSON value"
		}
	}
	return ""
}

// isTime reports whether e is time.Time.
func isTime(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "time" && sel.Sel.Name == "Time"
}

// TestOmitemptyIsNotOnATypeV2ReadsDifferently reads every json tag in the
// tree. Under v2, omitempty omits a field whose encoding is null, "", {} or
// [], so on a bool or a number it omits nothing, and on a pointer, an
// interface or a raw value it also drops a value that encodes as empty.
// omitzero omits the Go zero value, which is what omitempty did for these
// under encoding/json. A *time.Time is the one pointer that goes the other
// way: omitzero asks the time's IsZero and drops a pointer to the zero time,
// which encoding/json wrote.
func TestOmitemptyIsNotOnATypeV2ReadsDifferently(t *testing.T) {
	fset, files := goFiles(t)
	tags := 0
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				if field.Tag == nil {
					continue
				}
				raw, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					continue
				}
				tag, ok := reflect.StructTag(raw).Lookup("json")
				if !ok {
					continue
				}
				tags++
				_, opts, _ := strings.Cut(tag, ",")
				if ptr, ok := field.Type.(*ast.StarExpr); ok && isTime(ptr.X) && strings.Contains(","+opts+",", ",omitzero,") {
					t.Errorf("%s: omitzero on a *time.Time (json:%q) drops a pointer to the zero time; use omitempty", fset.Position(field.Pos()), tag)
				}
				if !strings.Contains(","+opts+",", ",omitempty,") {
					continue
				}
				if kind := omitzeroKind(field.Type); kind != "" {
					t.Errorf("%s: omitempty on a %s (json:%q); use omitzero, which omits the zero value as omitempty did under encoding/json",
						fset.Position(field.Pos()), kind, tag)
				}
			}
			return true
		})
	}
	if tags < 100 {
		t.Fatalf("found %d json tags; the scan no longer recognizes them", tags)
	}
}

// TestOmitzeroKind checks the classifier the tag scan relies on, so a field
// type it should catch is not passed by a gap in the switch.
func TestOmitzeroKind(t *testing.T) {
	tests := map[string]string{
		"bool":           "bool",
		"int":            "number",
		"float64":        "number",
		"*string":        "pointer",
		"any":            "interface",
		"interface{}":    "interface",
		"jsontext.Value": "raw JSON value",
		"string":         "",
		"[]string":       "",
		"map[string]int": "",
		"time.Time":      "",
		"*time.Time":     "",
	}
	for src, want := range tests {
		expr, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := omitzeroKind(expr); got != want {
			t.Errorf("omitzeroKind(%s) = %q, want %q", src, got, want)
		}
	}
}
