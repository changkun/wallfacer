// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A Found is a program that a repository says it has. It runs only after a person has
// taken it.
//
//ts:export FoundProgram
type Found struct {
	Program Program `json:"program"`
	File    string  `json:"file"` // that says it, below the folder, with slashes
}

// Find returns the programs that the files of the folders name. It looks into each folder,
// and one level below it where the folder itself names none.
func Find(ctx context.Context, folders []string) []Found {
	found := []Found{}
	for _, folder := range folders {
		here := in(ctx, folder, "")
		if len(here) == 0 {
			for _, below := range foldersIn(folder) {
				here = append(here, in(ctx, folder, below)...)
			}
		}
		found = append(found, here...)
	}
	found = found[:min(len(found), MostPrograms)]
	nameEach(found)
	return found
}

// foldersIn returns the names of the folders where a program of the repository can be.
func foldersIn(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil // a folder that is gone has no programs
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" && e.Name() != "vendor" {
			names = append(names, e.Name())
		}
	}
	return names
}

// nameEach gives a name to those that their file does not name, and makes all differ.
func nameEach(found []Found) {
	taken := map[string]bool{}
	for i := range found {
		p := &found[i].Program
		if p.Name == "" {
			p.Name = nameFrom(p.Within, filepath.Base(p.Folder))
		}
		base := p.Name
		for n := 2; taken[p.prefix()]; n++ {
			p.Name = fmt.Sprintf("%s %d", base, n)
		}
		taken[p.prefix()] = true
	}
}

// nameFrom returns the first of the names of folders that a program can have.
func nameFrom(folders ...string) string {
	for _, name := range folders {
		if names.MatchString(name) {
			return name
		}
	}
	return "app"
}

// place is a folder in which programs are looked for.
type place struct {
	folder, within string
}

func (l place) read(name string) []byte {
	raw, err := os.ReadFile(filepath.Join(l.folder, l.within, name))
	if err != nil {
		return nil // most of the files are in no repository
	}
	return raw
}

func (l place) has(name string) bool {
	info, err := os.Stat(filepath.Join(l.folder, l.within, name))
	return err == nil && !info.IsDir()
}

// in returns the programs of one folder, by the first rule that finds one.
func in(ctx context.Context, folder, within string) []Found {
	l := place{folder, within}
	for _, rule := range []func(place) (file string, programs []Program){
		procfile, packageJSON, makefile, django, rails, page,
	} {
		file, programs := rule(l)
		if len(programs) == 0 {
			continue
		}
		variables := l.ignoredVariables(ctx)
		found := make([]Found, 0, len(programs))
		for _, p := range programs {
			p.Folder, p.Within, p.Variables = folder, within, variables
			found = append(found, Found{Program: p, File: path.Join(within, file)})
		}
		return found
	}
	return nil
}

// ignoredVariables returns the file with variables that a copy of the folder does not have,
// because git ignores it.
func (l place) ignoredVariables(ctx context.Context) string {
	for _, name := range []string{".env.local", ".env.development", ".env"} {
		if !l.has(name) {
			continue
		}
		if _, err := cmdexec.Git(filepath.Join(l.folder, l.within), "check-ignore", "-q", name).WithContext(ctx).Output(); err == nil {
			return name
		}
	}
	return ""
}

var process = regexp.MustCompile(`(?m)^([A-Za-z][A-Za-z0-9_-]*):[ \t]*(\S.*?)\s*$`)

func procfile(l place) (string, []Program) {
	for _, name := range []string{"Procfile.dev", "Procfile"} {
		var programs []Program
		for _, m := range process.FindAllStringSubmatch(string(l.read(name)), -1) {
			if m[1] != "release" { // runs once, when a version is deployed
				programs = append(programs, Program{Name: m[1], Start: m[2]})
			}
		}
		if len(programs) > 0 {
			return name, programs
		}
	}
	return "", nil
}

func packageJSON(l place) (string, []Program) {
	const file = "package.json"
	var pkg struct {
		Scripts      map[string]string `json:"scripts"`
		Dependencies map[string]any    `json:"dependencies"`
		ForWork      map[string]any    `json:"devDependencies"`
	}
	if err := json.Unmarshal(l.read(file), &pkg, jsonopt.Read); err != nil {
		return "", nil // missing, or not one that a package manager can read either
	}
	script := first(func(name string) bool { return strings.TrimSpace(pkg.Scripts[name]) != "" }, "dev", "start", "serve")
	if script == "" {
		return "", nil
	}
	manager := l.manager()
	p := Program{Start: manager.run + script + manager.withPort(pkg.Scripts[script])}
	if len(pkg.Dependencies)+len(pkg.ForWork) > 0 {
		p.Prepare = manager.install
	}
	return file, []Program{p}
}

// packageManager is how packages are installed as the lock file says, without changing it,
// since the change would become part of the task, and how a script is run.
type packageManager struct {
	locks         []string
	install, run  string
	beforeOptions string // of the script
}

var packageManagers = []packageManager{
	{[]string{"bun.lock", "bun.lockb"}, "bun install --frozen-lockfile", "bun run ", " "},
	{[]string{"pnpm-lock.yaml"}, "pnpm install --frozen-lockfile", "pnpm run ", " "},
	{[]string{"yarn.lock"}, "yarn install --frozen-lockfile", "yarn run ", " "},
	{[]string{"package-lock.json", "npm-shrinkwrap.json"}, "npm ci", "npm run ", " -- "},
}

func (l place) manager() packageManager {
	for _, m := range packageManagers {
		if slices.ContainsFunc(m.locks, l.has) {
			return m
		}
	}
	return packageManager{install: "npm install --no-package-lock", run: "npm run ", beforeOptions: " -- "}
}

var serves = regexp.MustCompile(`^\s*(?:vite(?:\s+(?:dev|serve))?(?:\s+-.*)?|(?:astro dev|(?:ng|webpack|vue-cli-service) serve)(?:\s.*)?)\s*$`)

// withPort returns the option that gives the port to a server that does not read PORT.
func (m packageManager) withPort(script string) string {
	if !serves.MatchString(script) || strings.ContainsAny(script, "&|;") || strings.Contains(script, "--port") {
		return ""
	}
	return m.beforeOptions + "--port " + PortWord
}

func makefile(l place) (string, []Program) {
	const file = "Makefile"
	text := l.read(file)
	target := first(func(name string) bool {
		return regexp.MustCompile(`(?m)^` + name + `[ \t]*:([^=]|$)`).Match(text)
	}, "dev", "serve", "run", "start")
	if target == "" {
		return "", nil
	}
	return file, []Program{{Start: "make " + target}}
}

func django(l place) (string, []Program) {
	if !strings.Contains(string(l.read("manage.py")), "django") {
		return "", nil
	}
	return "manage.py", []Program{{Start: "python3 manage.py runserver " + PortWord}}
}

func rails(l place) (string, []Program) {
	const file = "bin/rails"
	if !l.has(file) {
		return "", nil
	}
	return file, []Program{{Prepare: "bundle install", Start: "bin/rails server -p " + PortWord}}
}

func page(l place) (string, []Program) {
	const file = "index.html"
	if !l.has(file) {
		return "", nil
	}
	return file, []Program{{Start: "python3 -m http.server " + PortWord}}
}

func first(fits func(string) bool, names ...string) string {
	if i := slices.IndexFunc(names, fits); i >= 0 {
		return names[i]
	}
	return ""
}
