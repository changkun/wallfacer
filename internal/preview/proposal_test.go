// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/preview"
)

// folder returns a folder of this name with these files.
func folder(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const devDependencies = `"devDependencies": {"vite": "7"}`

func TestFindReadsWhatARepositorySays(t *testing.T) {
	const install = "--frozen-lockfile"
	type p = preview.Program
	for name, c := range map[string]struct {
		files map[string]string
		file  string
		want  []preview.Program
	}{
		"nothing": {map[string]string{"main.go": "package main"}, "", nil},
		"processes": {
			map[string]string{"Procfile.dev": "web: bin/server -p $PORT\n# no\njobs:  bin/jobs \n", "Procfile": "web: production", "package.json": `{"scripts": {"dev": "x"}}`},
			"Procfile.dev", []p{{Name: "web", Start: "bin/server -p $PORT"}, {Name: "jobs", Start: "bin/jobs"}},
		},
		"processes of a deployment": {
			map[string]string{"Procfile": "release: migrate\r\nweb: node server.js\r\n"},
			"Procfile", []p{{Name: "web", Start: "node server.js"}},
		},
		"npm": {
			map[string]string{"package.json": `{"scripts": {"build": "x", "start": "next start", "dev": "next dev"}, "dependencies": {"next": "16"}}`, "package-lock.json": "{}"},
			"package.json", []p{{Prepare: "npm ci", Start: "npm run dev"}},
		},
		"npm with a server that takes its port as an option": {
			map[string]string{"package.json": `{"scripts": {"dev": "vite --host"}, ` + devDependencies + `}`, "package-lock.json": "{}"},
			"package.json", []p{{Prepare: "npm ci", Start: "npm run dev -- --port {port}"}},
		},
		"pnpm": {
			map[string]string{"package.json": `{"scripts": {"dev": "vite"}, ` + devDependencies + `}`, "pnpm-lock.yaml": ""},
			"package.json", []p{{Prepare: "pnpm install " + install, Start: "pnpm run dev --port {port}"}},
		},
		"yarn": {
			map[string]string{"package.json": `{"scripts": {"serve": "webpack serve"}, ` + devDependencies + `}`, "yarn.lock": ""},
			"package.json", []p{{Prepare: "yarn install " + install, Start: "yarn run serve --port {port}"}},
		},
		"bun": {
			map[string]string{"package.json": `{"scripts": {"start": "vite build --watch"}, ` + devDependencies + `}`, "bun.lock": ""},
			"package.json", []p{{Prepare: "bun install " + install, Start: "bun run start"}},
		},
		"no lock file": {
			map[string]string{"package.json": `{"scripts": {"dev": "vite --port 4000"}, ` + devDependencies + `}`},
			"package.json", []p{{Prepare: "npm install --no-package-lock", Start: "npm run dev"}},
		},
		"no packages": {
			map[string]string{"package.json": `{"scripts": {"dev": "node server.js"}}`},
			"package.json", []p{{Start: "npm run dev"}},
		},
		"a library": {map[string]string{"package.json": `{"scripts": {"test": "x"}}`}, "", nil},
		"a broken package.json beside a Makefile": {
			map[string]string{"package.json": `{"scripts": `, "Makefile": "run := 1\nserve: build\n\t./x\nstart:\n"},
			"Makefile", []p{{Start: "make serve"}},
		},
		"django": {map[string]string{"manage.py": "from django.core import x"}, "manage.py", []p{{Start: "python3 manage.py runserver {port}"}}},
		"rails":  {map[string]string{"bin/rails": ""}, "bin/rails", []p{{Prepare: "bundle install", Start: "bin/rails server -p {port}"}}},
		"a page": {map[string]string{"index.html": ""}, "index.html", []p{{Start: "python3 -m http.server {port}"}}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, "tally", c.files)
			found := preview.Find(t.Context(), []string{dir})
			if len(found) != len(c.want) {
				t.Fatalf("found %+v, want %+v", found, c.want)
			}
			for i, want := range c.want {
				want.Folder = dir
				if want.Name == "" {
					want.Name = "tally"
				}
				if found[i] != (preview.Found{Program: want, File: c.file}) {
					t.Errorf("found %+v, want %+v of %s", found[i], want, c.file)
				}
			}
			programs := make([]preview.Program, 0, len(found))
			for _, f := range found {
				programs = append(programs, f.Program)
			}
			if _, err := preview.Tidy(programs); err != nil {
				t.Errorf("a proposal that cannot be taken: %v", err)
			}
		})
	}
}

// An app can be in several repositories, and in several folders of one.
func TestFindLooksBelowARepositoryThatNamesNothing(t *testing.T) {
	const dev = `{"scripts": {"dev": "x"}}`
	one := folder(t, "tally", map[string]string{
		"web/package.json": dev, "api/Makefile": "run:\n", "node_modules/x/package.json": dev, ".hidden/package.json": dev, "a/b/package.json": dev,
	})
	two := folder(t, "2 pages", map[string]string{"package.json": dev, "web/package.json": dev})
	three := folder(t, "web", map[string]string{"index.html": ""})
	found := preview.Find(t.Context(), []string{one, two, three, filepath.Join(three, "gone")})
	var got []string
	for _, f := range found {
		got = append(got, f.Program.Name+": "+f.Program.Within+" "+f.File)
	}
	want := []string{"api: api api/Makefile", "web: web web/package.json", "app:  package.json", "web 2:  index.html"}
	if len(got) != len(want) {
		t.Fatalf("found %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("found %q, want %q", got[i], want[i])
		}
	}
}

func TestFindNamesTheVariablesThatACopyLacks(t *testing.T) {
	dir := folder(t, "tally", map[string]string{
		"web/package.json": `{"scripts": {"dev": "x"}}`, "web/.env": "", "web/.env.development": "", ".gitignore": ".env\n",
	})
	variables := func() string { return preview.Find(t.Context(), []string{dir})[0].Program.Variables }
	if got := variables(); got != "" {
		t.Errorf("a folder without git: %q, and its copy has all files", got)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if got := variables(); got != ".env" {
		t.Errorf("variables = %q, want .env, which git ignores", got)
	}
}
