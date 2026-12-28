// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build ignore

// gen-api-contract writes the files that say to others what the HTTP API is, from the list of
// routes in internal/apicontract/routes.go and the code of their handlers:
//   - docs/internals/api-contract.json, the list for programs
//   - frontend/src/api/types.gen.ts, the Go types that the console uses
//   - frontend/src/api/routes.gen.ts, what each route takes and gives in these types
//
// Usage (from the repository root):
//
//	go run scripts/gen-api-contract.go
//	# or
//	make api-contract
package main

import (
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"latere.ai/x/wallfacer/internal/apicontract/generated"
)

func main() {
	root := repoRoot()
	files, err := generated.Files(root)
	if err != nil {
		log.Fatal(err)
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), files[path], 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("wrote %s (%d bytes)\n", path, len(files[path]))
	}
}

// repoRoot walks up from this source file to find the repository root
// (the directory that contains go.mod).
func repoRoot() string {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		log.Fatal("runtime.Caller failed")
	}
	// thisFile = .../scripts/gen-api-contract.go → go up one level
	return filepath.Dir(filepath.Dir(thisFile))
}
