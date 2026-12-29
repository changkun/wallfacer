// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks

import (
	"regexp"
	"strings"
)

// checks returns what tests the work in one folder, by the first rule that finds something. What
// people of the repository have named themselves comes before what is usual for its language.
func checks(p Place) []Found {
	for _, rule := range []func(Place) (file string, at Hooks){targets, scripts, golang, rust, python} {
		file, at := rule(p)
		var found []Found
		for _, moment := range []Moment{Done, Landing} {
			for _, hook := range at[moment] {
				found = append(found, p.found(moment, hook, file))
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

// targets are those of a Makefile. "check" is by habit everything that has to hold before others
// get the work, and often slow; the others are for each time that an agent is done.
func targets(p Place) (string, Hooks) {
	at := Hooks{}
	for _, t := range []struct {
		name   string
		moment Moment
	}{{"lint", Done}, {"test", Done}, {"check", Landing}} {
		if p.HasTarget(t.name) {
			at[t.moment] = append(at[t.moment], Hook{Run: "make " + t.name})
		}
	}
	return Makefile, at
}

func scripts(p Place) (string, Hooks) {
	pkg, _ := p.Package()
	var run []Hook
	for _, name := range []string{"lint", "typecheck", "type-check", "test"} {
		script := strings.TrimSpace(pkg.Scripts[name])
		// "npm init" writes a test that always fails.
		if script != "" && !strings.Contains(script, "no test specified") {
			run = append(run, Hook{Run: p.Manager().Run + name})
		}
	}
	return packageFile, Hooks{Done: run}
}

func golang(p Place) (string, Hooks) {
	return p.where("go.mod", Hook{Run: "go vet ./..."}, Hook{Run: "go test ./..."})
}

func rust(p Place) (string, Hooks) {
	return p.where("Cargo.toml", Hook{Run: "cargo test"})
}

// python runs the tests of a project that says that it uses pytest. Nothing says that of others.
func python(p Place) (string, Hooks) {
	const project = "pyproject.toml"
	test := Hook{Run: "python3 -m pytest", Windows: "python -m pytest"}
	switch {
	case p.Has("uv.lock"):
		test = Hook{Run: "uv run pytest"}
	case p.Has("poetry.lock"):
		test = Hook{Run: "poetry run pytest"}
	}
	if strings.Contains(string(p.Read(project)), "pytest") {
		return project, Hooks{Done: {test}}
	}
	if file, at := p.where("pytest.ini", test); at != nil {
		return file, at
	}
	return p.where("conftest.py", test)
}

// where returns the hooks for each time that an agent is done, if there is a file.
func (p Place) where(file string, run ...Hook) (string, Hooks) {
	if !p.Has(file) {
		return "", nil
	}
	return file, Hooks{Done: run}
}

// Makefile is the file with the targets of make.
const Makefile = "Makefile"

// HasTarget reports whether the Makefile has a target.
func (p Place) HasTarget(name string) bool {
	return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `[ \t]*:([^=]|$)`).Match(p.Read(Makefile))
}
