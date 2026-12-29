// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oldname_test

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/product/oldname"
)

const list = `# a comment

latere\.ai/x/wallfacer	**	the import path
refs/wallfacer	**	refs
"wallfacer"	internal/*.go		a value
'wallfacer-	frontend/** index.html	keys
(?s)\n## v\d.*	CHANGELOG.md	history
wallfacer	**/testdata/**	data
`

func read(t *testing.T, text string) *oldname.List {
	t.Helper()
	l, err := oldname.Read(text)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestReplace(t *testing.T) {
	for name, test := range map[string]struct{ path, was, is string }{
		"three spellings":           {"a.md", "Wallfacer's `wallfacer run` reads WALLFACER_URL.", "Neutron's `neutron run` reads NEUTRON_URL."},
		"identifiers":               {"a.go", "store.FromWallfacer(aWallfacer, wallfacerPath)", "store.FromNeutron(aNeutron, neutronPath)"},
		"the address of the server": {"a.go", `Getenv("WALLFACERD_ADDR")`, `Getenv("NEUTRON_WEB_ADDR")`},
		"what stays, beside what does not": {
			"a.go", `import "latere.ai/x/wallfacer/internal" // of Wallfacer, in refs/wallfacer/start`,
			`import "latere.ai/x/wallfacer/internal" // of Neutron, in refs/wallfacer/start`,
		},
		"a value in its folder":       {"internal/a.go", `"wallfacer"`, `"wallfacer"`},
		"the same in a folder below":  {"internal/b/a.go", `"wallfacer"`, `"neutron"`},
		"keys at any depth":           {"frontend/src/a/b.ts", `'wallfacer-theme' wallfacer-theme`, `'wallfacer-theme' neutron-theme`},
		"a file by its name":          {"index.html", `'wallfacer-theme'`, `'wallfacer-theme'`},
		"a file with that name below": {"site/index.html", `'wallfacer-theme'`, `'neutron-theme'`},
		"what is not released yet": {
			"CHANGELOG.md", "# Wallfacer\n## Unreleased\nWallfacer\n## v1\nWallfacer\n## v0\nWallfacer",
			"# Neutron\n## Unreleased\nNeutron\n## v1\nWallfacer\n## v0\nWallfacer",
		},
		"data":                {"internal/a/testdata/b/c.json", "wallfacer", "wallfacer"},
		"data at the top":     {"testdata/c.json", "wallfacer", "wallfacer"},
		"nothing of the name": {"a.md", "a wall\n", "a wall\n"},
	} {
		t.Run(name, func(t *testing.T) {
			l := read(t, list)
			is := l.Replace(test.path, test.was)
			if is != test.is {
				t.Errorf("replaced\n%s\nwant\n%s", is, test.is)
			}
			if left := l.Left(test.path, is); left != nil {
				t.Errorf("the old name is left at %v", left)
			}
			if again := l.Replace(test.path, is); again != is {
				t.Errorf("the second time it became\n%s", again)
			}
		})
	}
}

// A line that is of no use any more is found, so that nobody has to look for it.
func TestUnused(t *testing.T) {
	l := read(t, list)
	l.Left("internal/a.go", `"latere.ai/x/wallfacer/a" "wallfacer"`)
	l.Left("CHANGELOG.md", "\n## v1\nNothing of it\n")
	if unused := l.Unused(); !slices.Equal(unused, []int{4, 6, 7, 8}) {
		t.Errorf("unused are the lines %v", unused)
	}
}

func TestRead_RefusesALineItCannotUse(t *testing.T) {
	for text, want := range map[string]string{
		"\nwallfacer\t**":          "line 2: a pattern, files and a reason",
		"wallfacer ** all of it":   "line 1: a pattern, files and a reason",
		"wallfacer(\t**\ta reason": "line 1: error parsing regexp",
	} {
		if _, err := oldname.Read(text); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v, want %s", text, err, want)
		}
	}
}
