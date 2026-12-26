// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNames checks that no other package names a harness. What a harness can do is asked of
// this package, so that one more needs a change nowhere else.
func TestNames(t *testing.T) {
	t.Parallel()
	names := map[string]ID{"Claude": Claude, "Codex": Codex, "Cursor": Cursor, "OpenCode": OpenCode, "Pi": Pi, "Topos": Topos}
	if len(names) != len(All()) {
		t.Fatalf("the test knows %v, and there are %v", names, All())
	}
	read := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "harness" || d.Name() == "testenv") { // testenv stands in for the programs
			return fs.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		read++
		ast.Inspect(file, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && names[s.Sel.Name] != "" {
				if of, ok := s.X.(*ast.Ident); ok && of.Name == "harness" {
					t.Errorf("%s names harness.%s", files.Position(s.Pos()), s.Sel.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read < 100 {
		t.Errorf("only %d files were read", read)
	}
}
