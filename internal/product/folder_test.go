// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/product"
)

// homeWith makes a home folder with files, or with folders where a name ends in a slash.
func homeWith(t *testing.T, names ...string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range names {
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestFolders(t *testing.T) {
	const now, old = product.Folder, product.OldFolder
	for name, c := range map[string]struct {
		there         []string
		inUse, beside string
		taken         bool
	}{
		"neither":                                 {inUse: now},
		"only the present one":                    {there: []string{now + "/.env"}, inUse: now},
		"only the old one":                        {there: []string{old + "/.env"}, inUse: old},
		"an empty one beside the old one":         {there: []string{now + "/", old + "/.env"}, inUse: old},
		"an empty one":                            {there: []string{now + "/"}, inUse: now},
		"both":                                    {there: []string{now + "/worktrees/", old + "/.env"}, inUse: now, beside: old},
		"the present one before its first start":  {there: []string{now + "/server.json", old + "/.env"}, inUse: now, beside: old},
		"one of another program":                  {there: []string{now + "/neutron.conf"}, inUse: now, taken: true},
		"one of another program, and the old one": {there: []string{now + "/neutron.conf", old + "/data/"}, inUse: old, taken: true},
		"a file of another program":               {there: []string{now}, inUse: now, taken: true},
		"a file in the place of the old one":      {there: []string{now + "/.env", old}, inUse: now},
		"only that file":                          {there: []string{old}, inUse: now},
	} {
		t.Run(name, func(t *testing.T) {
			home := homeWith(t, c.there...)
			f, err := product.UsualFolders()
			if err != nil {
				t.Fatal(err)
			}
			beside := ""
			if c.beside != "" {
				beside = filepath.Join(home, c.beside)
			}
			if f.InUse() != filepath.Join(home, c.inUse) || f.Beside() != beside || f.IsTaken() != c.taken {
				t.Errorf("in use %s, beside it %q, taken %v, want %s, %q, %v", f.InUse(), f.Beside(), f.IsTaken(), c.inUse, c.beside, c.taken)
			}
		})
	}
}

func TestMoved(t *testing.T) {
	for name, c := range map[string]struct {
		there []string
		moves bool
	}{
		"while the old one is there": {there: []string{".wallfacer/.env"}},
		"after it has moved":         {there: []string{".neutron/.env", ".wallfacer"}, moves: true},
		"when nothing is left of it": {there: []string{".neutron/.env"}, moves: true},
	} {
		t.Run(name, func(t *testing.T) {
			home := homeWith(t, c.there...)
			for path, want := range map[string]string{
				filepath.Join(home, ".wallfacer"):              filepath.Join(home, ".neutron"),
				filepath.Join(home, ".wallfacer", "data", "k"): filepath.Join(home, ".neutron", "data", "k"),
				filepath.Join(home, ".wallfacer-of-mine", "k"): filepath.Join(home, ".wallfacer-of-mine", "k"),
				filepath.Join(home, "code", ".wallfacer", "k"): filepath.Join(home, "code", ".wallfacer", "k"),
				filepath.Join("data", "relative"):              filepath.Join("data", "relative"),
				"":                                             "",
			} {
				if !c.moves {
					want = path
				}
				if got := product.Moved(path); got != want {
					t.Errorf("%s is at %s, want %s", path, got, want)
				}
			}
		})
	}
}

// Git writes the path of a worktree without the links in it.
func TestMoved_InAHomeBehindALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link needs a right there")
	}
	home := homeWith(t, ".neutron/.env")
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", link)
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, home := range []string{link, resolved} {
		if got, want := product.Moved(filepath.Join(home, ".wallfacer", "k")), filepath.Join(home, ".neutron", "k"); got != want {
			t.Errorf("it is at %s, want %s", got, want)
		}
	}
}

func TestLasting(t *testing.T) {
	home := homeWith(t)
	for path, want := range map[string]string{
		filepath.Join(home, ".neutron", "github.secret"):   filepath.Join(home, ".wallfacer", "github.secret"),
		filepath.Join(home, ".wallfacer", "github.secret"): filepath.Join(home, ".wallfacer", "github.secret"),
		filepath.Join(home, "try", "github.secret"):        filepath.Join(home, "try", "github.secret"),
	} {
		if got := product.Lasting(path); got != want {
			t.Errorf("%s is named by %s, want %s", path, got, want)
		}
	}
}
