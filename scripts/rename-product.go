// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build ignore

// rename-product puts Neutron in the place of Wallfacer in all files that git tracks, except for
// what internal/product/stays.txt lists, and then makes the generated files again. Running it
// again changes nothing. See specs/shared/neutron.md.
//
// Usage:
//
//	go run scripts/rename-product.go
//
//	# another working tree, by the list of this one: a branch that is about to be merged
//	go run scripts/rename-product.go -C ../another
package main

import (
	"context"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"latere.ai/x/wallfacer/internal/product/oldname"
)

func main() {
	log.SetFlags(0)
	_, script, _, _ := runtime.Caller(0)
	home := filepath.Dir(filepath.Dir(script))
	root := flag.String("C", home, "`folder` of the working tree to change")
	flag.Parse()

	changed, err := rename(home, *root)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d files changed\n", changed)
	generate(*root, "go", "run", "scripts/gen-api-contract.go")
	generate(*root, "node", "frontend/scripts/gen-docs-index.mjs")
}

// rename changes the files of a working tree by the list of another, and returns how many.
func rename(home, root string) (int, error) {
	text, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(oldname.ListFile)))
	if err != nil {
		return 0, err
	}
	list, err := oldname.Read(string(text))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", oldname.ListFile, err)
	}
	files, err := oldname.Files(context.Background(), root)
	if err != nil {
		return 0, err
	}
	changed := 0
	for path, was := range files {
		is := list.Replace(path, was)
		if is == was {
			continue
		}
		if strings.HasSuffix(path, ".go") {
			// The new name is shorter, and gofmt aligns what follows it.
			if formatted, err := format.Source([]byte(is)); err == nil {
				is = string(formatted)
			}
		}
		// The file is there, so it keeps its mode.
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(is), 0o644); err != nil {
			return changed, err
		}
		changed++
	}
	return changed, nil
}

func generate(root string, command ...string) {
	run := exec.Command(command[0], command[1:]...)
	run.Dir, run.Stdout, run.Stderr = root, os.Stdout, os.Stderr
	if err := run.Run(); err != nil {
		log.Fatalf("%s: %v", strings.Join(command, " "), err)
	}
}
