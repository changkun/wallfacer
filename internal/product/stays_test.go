// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/product/oldname"
)

// The name that the program had before is only where stays.txt says so. What a merge brings in
// is found here, and `go run scripts/rename-product.go` changes it.
func TestOldNameStaysOnlyWhereItIsListed(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(source), "..", "..")
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Skip("this is no working tree of the repository")
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(oldname.ListFile)))
	if err != nil {
		t.Fatal(err)
	}
	list, err := oldname.Read(string(text))
	if err != nil {
		t.Fatalf("%s: %v", oldname.ListFile, err)
	}
	files, err := oldname.Files(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		text := files[path]
		for _, at := range list.Left(path, text) {
			line := 1 + strings.Count(text[:at], "\n")
			near := strings.ToValidUTF8(text[max(0, at-30):min(len(text), at+40)], "")
			t.Errorf("%s:%d has the old name: %q; `go run scripts/rename-product.go` changes it", path, line, near)
		}
	}
	for _, line := range list.Unused() {
		t.Errorf("%s:%d: nothing stays by this line any more; delete it", oldname.ListFile, line)
	}
}
