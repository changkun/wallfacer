// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package product_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
		"the present one after a restore":         {there: []string{now + "/server.lock", old + "/.env"}, inUse: now, beside: old},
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

// Something has to be in the place of the folder, or an earlier version begins there anew.
func TestTheNoteInThePlaceOfTheOldFolder(t *testing.T) {
	for name, c := range map[string]struct {
		there string // instead of the note
		days  int
		stays bool
	}{
		"new":                       {days: 1, stays: true},
		"of no use any more":        {days: 91},
		"a file of somebody else":   {there: "mine", days: 91, stays: true},
		"a folder of somebody else": {there: "/", days: 91, stays: true},
	} {
		t.Run(name, func(t *testing.T) {
			homeWith(t, ".neutron/.env")
			f, err := product.UsualFolders()
			if err != nil {
				t.Fatal(err)
			}
			switch c.there {
			case "":
			case "/":
				err = os.Mkdir(f.Old, 0o755)
			default:
				err = os.WriteFile(f.Old, []byte(c.there), 0o600)
			}
			then := time.Now().AddDate(0, 0, -c.days)
			if err := errors.Join(err, f.LeaveNote(), os.Chtimes(f.Old, then, then)); err != nil {
				t.Fatal(err)
			}
			if is, err := os.ReadFile(f.Old); c.there != "/" && (err != nil || c.there == "" && !strings.Contains(string(is), f.Now) || c.there != "" && string(is) != c.there) {
				t.Errorf("the file is %q, %v", is, err)
			}
			if err := f.DropNote(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(f.Old); (err == nil) != c.stays {
				t.Errorf("after %d days it is there: %v", c.days, err == nil)
			}
			if err := f.DropNote(); err != nil {
				t.Errorf("without one: %v", err)
			}
		})
	}
}
