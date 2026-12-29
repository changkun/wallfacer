// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
)

// with returns a folder with files of these names. A package.json has a package, and one that
// is called "package.json without packages" has none.
func with(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range files {
		text := `{"devDependencies": {"vite": "7"}}`
		if short, empty := strings.CutSuffix(name, " without packages"); empty {
			name, text = short, `{"scripts": {"test": "x"}}`
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// What installs the packages does not change the lock file, and does so again when that changes.
func TestFind(t *testing.T) {
	const pkg = "package.json"
	for name, c := range map[string]struct {
		files []string
		want  []string // command, folder, files whose change runs it again
	}{
		"nothing":                          {[]string{"main.go", "Makefile"}, nil},
		"npm":                              {[]string{pkg, "package-lock.json"}, []string{"npm ci||package-lock.json"}},
		"npm, an older name":               {[]string{pkg, "npm-shrinkwrap.json"}, []string{"npm ci||npm-shrinkwrap.json"}},
		"pnpm":                             {[]string{pkg, "pnpm-lock.yaml"}, []string{"pnpm install --frozen-lockfile||pnpm-lock.yaml"}},
		"yarn":                             {[]string{pkg, "yarn.lock"}, []string{"yarn install --frozen-lockfile||yarn.lock"}},
		"bun":                              {[]string{pkg, "bun.lock"}, []string{"bun install --frozen-lockfile||bun.lock"}},
		"bun, a binary":                    {[]string{pkg, "bun.lockb"}, []string{"bun install --frozen-lockfile||bun.lockb"}},
		"no lock file":                     {[]string{pkg}, []string{"npm install --no-package-lock||package.json"}},
		"no lock file and no packages":     {[]string{pkg + " without packages"}, nil},
		"the lock file of several folders": {[]string{pkg + " without packages", "package-lock.json", "web/" + pkg}, []string{"npm ci||package-lock.json"}},
		"a lock file of something else":    {[]string{"yarn.lock"}, nil},
		"rails":                            {[]string{"bin/rails", "Gemfile.lock"}, []string{"bundle install||Gemfile.lock"}},
		"rails without a lock file":        {[]string{"bin/rails"}, []string{"bundle install||Gemfile"}},
		"below": {
			[]string{"go.mod", "api/bin/rails", "api/Gemfile.lock", "web/" + pkg, "web/yarn.lock", "node_modules/x/" + pkg, "a/b/" + pkg},
			[]string{"bundle install|api|api/Gemfile.lock", "yarn install --frozen-lockfile|web|web/yarn.lock"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := with(t, c.files...)
			found := hooks.Find([]string{dir, filepath.Join(dir, "gone")})
			var got []string
			list := hooks.Hooks{}
			for _, f := range found {
				if f.Moment != hooks.Made {
					continue // see TestFind_Checks
				}
				got = append(got, f.Hook.Run+"|"+f.Hook.Within+"|"+strings.Join(f.Hook.Again, ","))
				list[f.Moment] = append(list[f.Moment], f.Hook)
				if f.Folder != dir {
					t.Errorf("found for %s", f.Folder)
				}
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f.File))); err != nil {
					t.Errorf("%s does not call for it: %v", f.File, err)
				}
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("found %q, want %q", got, c.want)
			}
			if _, err := list.Tidy(); err != nil {
				t.Errorf("a proposal that cannot be taken: %v", err)
			}
		})
	}
}

// What tests the work is suggested from what the repository has for it.
func TestFind_Checks(t *testing.T) {
	type files map[string]string
	for name, c := range map[string]struct {
		files files
		want  []string // moment, command, folder, file
	}{
		"targets":            {files{"Makefile": "check: lint test\nlint:\n\tgo vet ./...\ntest: build\n\tgo test ./...\n", "go.mod": "module x"}, []string{"done|make lint||Makefile", "done|make test||Makefile", "landing|make check||Makefile"}},
		"no such targets":    {files{"Makefile": "test := 1\ntests:\nlatest:\n", "go.mod": "module x"}, []string{"done|go vet ./...||go.mod", "done|go test ./...||go.mod"}},
		"scripts":            {files{"package.json": `{"scripts": {"dev": "vite", "test": "vitest run", "lint": "eslint .", "typecheck": "tsc"}}`, "pnpm-lock.yaml": ""}, []string{"done|pnpm run lint||package.json", "done|pnpm run typecheck||package.json", "done|pnpm run test||package.json"}},
		"the test of npm":    {files{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`}, nil},
		"rust":               {files{"Cargo.toml": "[package]"}, []string{"done|cargo test||Cargo.toml"}},
		"pytest":             {files{"pyproject.toml": "[tool.pytest.ini_options]"}, []string{"done|python3 -m pytest||pyproject.toml"}},
		"pytest, by uv":      {files{"pyproject.toml": "dev = ['pytest>=8']", "uv.lock": ""}, []string{"done|uv run pytest||pyproject.toml"}},
		"pytest, by poetry":  {files{"conftest.py": "", "poetry.lock": ""}, []string{"done|poetry run pytest||conftest.py"}},
		"pytest, its file":   {files{"pytest.ini": "[pytest]", "pyproject.toml": "[project]"}, []string{"done|python3 -m pytest||pytest.ini"}},
		"python without one": {files{"pyproject.toml": "[project]", "app.py": ""}, nil},
		"below":              {files{"README.md": "", "api/go.mod": "module x", "web/package.json": `{"scripts": {"test": "vitest run"}}`}, []string{"done|go vet ./...|api|api/go.mod", "done|go test ./...|api|api/go.mod", "done|npm run test|web|web/package.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for name, text := range c.files {
				path := filepath.Join(dir, filepath.FromSlash(name))
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o600)); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			list := hooks.Hooks{}
			for _, f := range hooks.Find([]string{dir}) {
				if f.Moment == hooks.Made {
					continue // see TestFind
				}
				got = append(got, strings.Join([]string{string(f.Moment), f.Hook.Run, f.Hook.Within, f.File}, "|"))
				list[f.Moment] = append(list[f.Moment], f.Hook)
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("found %q, want %q", got, c.want)
			}
			if _, err := list.Tidy(); err != nil {
				t.Errorf("a proposal that cannot be taken: %v", err)
			}
		})
	}
}
