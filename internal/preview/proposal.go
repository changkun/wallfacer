// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/hooks"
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
	found := hooks.Look(folders, func(p hooks.Place) []Found { return in(ctx, p) })
	found = found[:min(len(found), MostPrograms)]
	nameEach(found)
	return found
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

// in returns the programs of one folder, by the first rule that finds one.
func in(ctx context.Context, l hooks.Place) []Found {
	for _, rule := range []func(hooks.Place) (file string, programs []Program){
		procfile, packageJSON, makefile, django, rails, page,
	} {
		file, programs := rule(l)
		if len(programs) == 0 {
			continue
		}
		variables := ignoredVariables(ctx, l)
		found := make([]Found, 0, len(programs))
		for _, p := range programs {
			p.Folder, p.Within, p.Variables = l.Folder, l.Within, variables
			found = append(found, Found{Program: p, File: path.Join(l.Within, file)})
		}
		return found
	}
	return nil
}

// ignoredVariables returns the file with variables that a copy of the folder does not have,
// because git ignores it.
func ignoredVariables(ctx context.Context, l hooks.Place) string {
	for _, name := range []string{".env.local", ".env.development", ".env"} {
		if !l.Has(name) {
			continue
		}
		if _, err := cmdexec.Git(filepath.Join(l.Folder, l.Within), "check-ignore", "-q", name).WithContext(ctx).Output(); err == nil {
			return name
		}
	}
	return ""
}

var process = regexp.MustCompile(`(?m)^([A-Za-z][A-Za-z0-9_-]*):[ \t]*(\S.*?)\s*$`)

func procfile(l hooks.Place) (string, []Program) {
	for _, name := range []string{"Procfile.dev", "Procfile"} {
		var programs []Program
		for _, m := range process.FindAllStringSubmatch(string(l.Read(name)), -1) {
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

func packageJSON(l hooks.Place) (string, []Program) {
	pkg, _ := l.Package()
	script := first(func(name string) bool { return strings.TrimSpace(pkg.Scripts[name]) != "" }, "dev", "start", "serve")
	if script == "" {
		return "", nil
	}
	manager := l.Manager()
	return "package.json", []Program{{Start: manager.Run + script + withPort(manager, pkg.Scripts[script])}}
}

var serves = regexp.MustCompile(`^\s*(?:vite(?:\s+(?:dev|serve))?(?:\s+-.*)?|(?:astro dev|(?:ng|webpack|vue-cli-service) serve)(?:\s.*)?)\s*$`)

// withPort returns the option that gives the port to a server that does not read PORT.
func withPort(m hooks.Manager, script string) string {
	if !serves.MatchString(script) || strings.ContainsAny(script, "&|;") || strings.Contains(script, "--port") {
		return ""
	}
	return m.BeforeOptions + "--port " + PortWord
}

func makefile(l hooks.Place) (string, []Program) {
	const file = "Makefile"
	text := l.Read(file)
	target := first(func(name string) bool {
		return regexp.MustCompile(`(?m)^` + name + `[ \t]*:([^=]|$)`).Match(text)
	}, "dev", "serve", "run", "start")
	if target == "" {
		return "", nil
	}
	return file, []Program{{Start: "make " + target}}
}

func django(l hooks.Place) (string, []Program) {
	if !strings.Contains(string(l.Read("manage.py")), "django") {
		return "", nil
	}
	return "manage.py", []Program{{Start: "python3 manage.py runserver " + PortWord}}
}

func rails(l hooks.Place) (string, []Program) {
	const file = "bin/rails"
	if !l.Has(file) {
		return "", nil
	}
	return file, []Program{{Start: "bin/rails server -p " + PortWord}}
}

func page(l hooks.Place) (string, []Program) {
	const file = "index.html"
	if !l.Has(file) {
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
