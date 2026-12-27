// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/look"
)

func TestPaths_NameFilesAsInAGitignoreFile(t *testing.T) {
	t.Parallel()
	files := []string{
		"go.mod", "migrations/1.sql", "migrations/old/0.sql", "service/migrations/2.sql", "service/go.mod", "service/deploy/prod/a.yml",
		"deploy/prod/b.yml", "deploy/test/c.yml", "migrations.go", "a+b/c.txt", "service/migrations", "deploy/prod",
	}
	for path, want := range map[string]string{
		"go.mod":            "go.mod service/go.mod",
		"/go.mod":           "go.mod",
		"migrations/":       "migrations/1.sql migrations/old/0.sql service/migrations/2.sql service/migrations",
		"migrations/**":     "migrations/1.sql migrations/old/0.sql",
		"migrations/*.sql":  "migrations/1.sql",
		"**/migrations/*":   "migrations/1.sql migrations/old/0.sql service/migrations/2.sql",
		"*.sql":             "migrations/1.sql migrations/old/0.sql service/migrations/2.sql",
		"deploy/prod":       "deploy/prod/b.yml deploy/prod",
		"service/**/prod":   "service/deploy/prod/a.yml",
		"migrations/?.sql":  "migrations/1.sql",
		"a+b":               "a+b/c.txt",
		"migrations/o*d/**": "migrations/old/0.sql",
		"nothing/like/this": "",
	} {
		if got := strings.Join(look.Paths{path}.Of(files), " "); got != want {
			t.Errorf("%s names %q, want %q", path, got, want)
		}
	}
	if got := (look.Paths{"go.mod", "*.yml"}).Of(files); len(got) != 5 {
		t.Errorf("two paths name %q", got)
	}
}

func TestPaths_Tidy(t *testing.T) {
	t.Parallel()
	got, err := look.Paths{" migrations/ ", "", "*.sql", "migrations/"}.Tidy()
	if err != nil || !slices.Equal(got, look.Paths{"migrations/", "*.sql"}) {
		t.Errorf("tidy is %q, %v", got, err)
	}
	many := make(look.Paths, 101)
	for i := range many {
		many[i] = strings.Repeat("a", i+1)
	}
	for name, p := range map[string]look.Paths{
		"a way up": {"../other"}, "one taken out": {"!a.sql"}, "the top": {"/"}, "a path of Windows": {`db\a`}, "two lines": {"a\nb"}, "a long one": {strings.Repeat("a", 201)}, "many": many,
	} {
		if _, err := p.Tidy(); !errors.Is(err, look.ErrPath) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
