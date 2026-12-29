// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks

import (
	"encoding/json/v2"
	"os"
	"path"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A Found is a hook that the files of a repository call for. It runs only after a person has
// taken it.
//
//ts:export FoundHook
type Found struct {
	Moment Moment `json:"moment"`
	Folder string `json:"folder"` // the repository
	Hook   Hook   `json:"hook"`
	File   string `json:"file"` // that calls for it, below the repository, with slashes
}

// Find returns the hooks that the files of the folders call for: what installs the packages in a
// new working copy, and what checks the work.
func Find(folders []string) []Found {
	return append(Look(folders, installs), Look(folders, checks)...)
}

// installs returns what installs the packages of one folder.
func installs(p Place) []Found {
	for _, rule := range []func(Place) (file string, hook Hook){node, rails} {
		if file, hook := rule(p); file != "" {
			for at, name := range hook.Again {
				hook.Again[at] = path.Join(p.Within, name)
			}
			return []Found{p.found(Made, hook, file)}
		}
	}
	return nil
}

// found is a hook of the place that one of its files calls for.
func (p Place) found(moment Moment, hook Hook, file string) Found {
	hook.Within = p.Within
	return Found{Moment: moment, Folder: p.Folder, Hook: hook, File: path.Join(p.Within, file)}
}

// node installs the packages of Node, unless there are none.
func node(p Place) (string, Hook) {
	pkg, ok := p.Package()
	if !ok {
		return "", Hook{}
	}
	manager := p.Manager()
	file := manager.Lock
	if file == "" {
		if len(pkg.Dependencies)+len(pkg.ForWork) == 0 {
			return "", Hook{}
		}
		file = packageFile
	}
	return file, Hook{Run: manager.Install, Again: []string{file}}
}

func rails(p Place) (string, Hook) {
	const lock = "Gemfile.lock"
	switch {
	case !p.Has("bin/rails"):
		return "", Hook{}
	case p.Has(lock):
		return lock, Hook{Run: "bundle install", Again: []string{lock}}
	}
	return "bin/rails", Hook{Run: "bundle install", Again: []string{"Gemfile"}}
}

// A Place is a folder in which the files of a repository are read, to find out what it needs.
type Place struct {
	Folder string // the repository, or another folder of a workspace
	Within string // the folder below it, with slashes, or empty
}

// Look returns what in finds in each folder, and one level below it where the folder itself
// has nothing.
func Look[T any](folders []string, in func(Place) []T) []T {
	found := []T{}
	for _, folder := range folders {
		here := in(Place{Folder: folder})
		if len(here) == 0 {
			for _, below := range foldersIn(folder) {
				here = append(here, in(Place{Folder: folder, Within: below})...)
			}
		}
		found = append(found, here...)
	}
	return found
}

// foldersIn returns the names of the folders where a part of the repository can be.
func foldersIn(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil // a folder that is gone has none
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" && e.Name() != "vendor" {
			names = append(names, e.Name())
		}
	}
	return names
}

// Read returns the content of a file, or nothing.
func (p Place) Read(name string) []byte {
	raw, err := os.ReadFile(filepath.Join(p.Folder, p.Within, name))
	if err != nil {
		return nil // most of the files are in no repository
	}
	return raw
}

// Has reports whether there is a file with a name.
func (p Place) Has(name string) bool {
	info, err := os.Stat(filepath.Join(p.Folder, p.Within, name))
	return err == nil && !info.IsDir()
}

const packageFile = "package.json"

// Package is what a package.json says about the scripts and packages of a project of Node.
type Package struct {
	Scripts      map[string]string `json:"scripts"`
	Dependencies map[string]any    `json:"dependencies"`
	ForWork      map[string]any    `json:"devDependencies"`
}

// Package reads the package.json. ok is false when there is none, or one that a package
// manager cannot read either.
func (p Place) Package() (pkg Package, ok bool) {
	err := json.Unmarshal(p.Read(packageFile), &pkg, jsonopt.Read)
	return pkg, err == nil
}

// A Manager installs packages as the lock file says, without changing it, since the change
// would become part of a task, and runs scripts.
type Manager struct {
	Lock          string // the file, or empty
	Install, Run  string
	BeforeOptions string // of the script
}

// Manager returns the package manager of a project of Node.
func (p Place) Manager() Manager {
	for _, m := range []Manager{
		{"bun.lock", "bun install --frozen-lockfile", "bun run ", " "},
		{"bun.lockb", "bun install --frozen-lockfile", "bun run ", " "},
		{"pnpm-lock.yaml", "pnpm install --frozen-lockfile", "pnpm run ", " "},
		{"yarn.lock", "yarn install --frozen-lockfile", "yarn run ", " "},
		{"package-lock.json", "npm ci", "npm run ", " -- "},
		{"npm-shrinkwrap.json", "npm ci", "npm run ", " -- "},
	} {
		if p.Has(m.Lock) {
			return m
		}
	}
	return Manager{Install: "npm install --no-package-lock", Run: "npm run ", BeforeOptions: " -- "}
}
