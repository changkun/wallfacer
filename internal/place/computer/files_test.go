// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testdisk"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// folderWith returns a folder with these files, and asks this computer for it.
func folderWith(t *testing.T, texts map[string]string) (string, place.Files) {
	t.Helper()
	folder := t.TempDir()
	for name, text := range texts {
		path := filepath.Join(folder, filepath.FromSlash(name))
		must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, os.WriteFile(path, []byte(text), 0o600))
	}
	return folder, computer.New().Files(folder)
}

// linked makes a link, where the system has any.
func linked(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skipf("no links here: %v", err)
	}
}

// wantTexts fails unless a folder has exactly these files and empty folders, which end with a slash.
func wantTexts(t *testing.T, folder string, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	must(t, filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == folder {
			return err
		}
		name, err := filepath.Rel(folder, path)
		must(t, err)
		name = filepath.ToSlash(name)
		if d.IsDir() {
			in, err := os.ReadDir(path)
			if len(in) == 0 {
				got[name+"/"] = ""
			}
			return err
		}
		text, err := os.ReadFile(path)
		got[name] = string(text)
		return err
	}))
	if !maps.Equal(got, want) {
		t.Errorf("the folder has %q, want %q", got, want)
	}
}

func TestFiles_Read(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"b.txt": "b", "docs/a.md": "text"})
	text, err := in.ReadFile("docs/a.md")
	must(t, err)
	if string(text) != "text" {
		t.Errorf("docs/a.md = %q", text)
	}
	file, err := in.Open("b.txt")
	must(t, err)
	must(t, file.Close())
	if is, err := in.Stat("."); err != nil || !is.IsDir() {
		t.Errorf("the folder itself is %v, %v", is, err)
	}
	for _, read := range []func(string) ([]fs.DirEntry, error){in.ReadDir, in.Entries} {
		if list, err := read("."); err != nil || len(list) != 2 || list[0].Name() != "b.txt" || list[1].Name() != "docs" {
			t.Errorf("the folder has %v, %v", list, err)
		}
	}
	if found, err := fs.Glob(in, "*/*.md"); err != nil || !slices.Equal(found, []string{"docs/a.md"}) {
		t.Errorf("fs.Glob = %q, %v", found, err)
	}
	// What fails is named by its whole path, as a person knows it.
	_, err = in.ReadFile("docs/none.md")
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), filepath.Join(folder, "docs", "none.md")) {
		t.Errorf("a file that is not there = %v", err)
	}
}

// TestFiles_NamesThatAreNone refuses names that lead out of the folder or are no names here.
func TestFiles_NamesThatAreNone(t *testing.T) {
	t.Parallel()
	folder, _ := folderWith(t, map[string]string{"in/a.txt": "a"})
	in := computer.New().Files(filepath.Join(folder, "in"))
	ctx := t.Context()
	for _, name := range []string{"", "..", "../in/a.txt", "/a.txt", "a.txt/", "x/../a.txt", "a\x00"} {
		for what, try := range map[string]func() error{
			"Open":       func() error { _, err := in.Open(name); return err },
			"Stat":       func() error { _, err := in.Stat(name); return err },
			"Lstat":      func() error { _, err := in.Lstat(name); return err },
			"ReadDir":    func() error { _, err := in.ReadDir(name); return err },
			"Entries":    func() error { _, err := in.Entries(name); return err },
			"ReadFile":   func() error { _, err := in.ReadFile(name); return err },
			"Watch":      func() error { _, err := in.Watch(ctx, name); return err },
			"MakeFile":   func() error { return in.MakeFile(ctx, name) },
			"MakeFolder": func() error { return in.MakeFolder(ctx, name) },
			"Rename":     func() error { return in.Rename(ctx, name, "b") },
			"Rename to":  func() error { return in.Rename(ctx, "a.txt", name) },
			"Delete":     func() error { return in.Delete(ctx, name, true) },
			"Write":      func() error { return in.Write(name, nil) },
			"WriteSync":  func() error { return in.WriteSync(name, nil) },
			"Replace":    func() error { return in.Replace(map[string][]byte{name: nil}) },
			"Add":        func() error { _, err := in.Add(map[string][]byte{name: nil}); return err },
			"Move":       func() error { return in.Move(map[string]string{name: "b"}) },
			"Move to":    func() error { return in.Move(map[string]string{"a.txt": name}) },
			"Remove":     func() error { return in.Remove(name) },
		} {
			if err := try(); err == nil {
				t.Errorf("%s takes %q", what, name)
			}
		}
	}
	wantTexts(t, folder, map[string]string{"in/a.txt": "a"})
}

// TestFiles_Entries tells a folder that is not there from one that cannot be.
func TestFiles_Entries(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"file": "x"})
	if list, err := in.Entries("specs"); err != nil || list != nil {
		t.Errorf("a folder that is not there has %v, %v", list, err)
	}
	for _, name := range []string{"file", "file/specs"} {
		if _, err := in.Entries(name); err == nil || err.Error() != filepath.Join(folder, "file")+" is not a folder" {
			t.Errorf("Entries(%q) = %v", name, err)
		}
	}
}

func TestFiles_Lstat(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a"})
	linked(t, "a.txt", filepath.Join(folder, "link"))
	if is, err := in.Lstat("link"); err != nil || is.Mode().IsRegular() {
		t.Errorf("Lstat of a link = %v, %v", is, err)
	}
	if is, err := in.Stat("link"); err != nil || !is.Mode().IsRegular() {
		t.Errorf("Stat of a link = %v, %v", is, err)
	}
}

// --- Locate ---

func TestFiles_Locate(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"docs/a.md": "a"})
	whole, err := filepath.EvalSymlinks(folder)
	must(t, err)
	for path, want := range map[string]string{
		folder:                                   ".",
		filepath.Join(folder, "docs", "a.md"):    "docs/a.md",
		filepath.Join(folder, "docs", "new.md"):  "docs/new.md",
		filepath.Join(folder, "no", "x", "y.md"): "no/x/y.md", // whose folder is not there either
		filepath.Join(whole, "docs", "a.md"):     "docs/a.md",
	} {
		if at, err := in.Locate(path); err != nil || at != (place.Located{Folder: whole, Name: want}) {
			t.Errorf("Locate(%q) = %+v, %v, want %s in %s", path, at, err, want, whole)
		}
	}
}

func TestFiles_LocateOutside(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a"})
	other := t.TempDir()
	// Construct a path that tries to escape via ..
	for _, path := range []string{other, filepath.Join(folder, "..", filepath.Base(other)), filepath.Join(other, "no", "x"), filepath.Dir(folder)} {
		if at, err := in.Locate(path); err == nil || at != (place.Located{}) {
			t.Errorf("Locate(%q) = %+v, %v", path, at, err)
		}
	}
	if _, err := computer.New().Files(filepath.Join(folder, "none")).Locate(folder); err == nil {
		t.Error("something is in a folder that is not there")
	}
}

func TestFiles_LocateLinkThatLeadsOut(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, nil)
	outside, _ := folderWith(t, map[string]string{"sub/a.txt": "a"})
	linked(t, outside, filepath.Join(folder, "escape"))
	linked(t, filepath.Join(outside, "sub"), filepath.Join(folder, "deep"))
	for _, path := range []string{"/escape", "/escape/sub/a.txt", "/escape/new.txt", "/deep/../sub/a.txt"} {
		if at, err := in.Locate(folder + filepath.FromSlash(path)); err == nil {
			t.Errorf("Locate(%q) = %+v", path, at)
		}
	}
}

func TestFiles_LocateInALinkedFolder(t *testing.T) {
	t.Parallel()
	target, direct := folderWith(t, map[string]string{"sub/a.txt": "a"})
	link := filepath.Join(t.TempDir(), "ws") // as macOS gives every t.TempDir below /tmp
	linked(t, target, link)
	through := computer.New().Files(link)
	// The workspace is configured through the link; the request names the
	// real path, and vice versa. Both are the same directory.
	for _, c := range []struct {
		in         place.Files
		path, want string
	}{
		{through, filepath.Join(target, "sub"), "sub"},
		{direct, filepath.Join(link, "sub"), "sub"},
		{through, filepath.Join(target, "missing.txt"), "missing.txt"},
		{through, filepath.Join(link, "no", "missing.txt"), "no/missing.txt"},
	} {
		if at, err := c.in.Locate(c.path); err != nil || at.Name != c.want {
			t.Errorf("Locate(%q) = %+v, %v, want %s", c.path, at, err, c.want)
		}
	}
	// A link that stays inside is followed.
	linked(t, filepath.Join(target, "sub"), filepath.Join(target, "pages"))
	if at, err := direct.Locate(filepath.Join(target, "pages", "a.txt")); err != nil || at.Name != "sub/a.txt" {
		t.Errorf("a file behind a link = %+v, %v", at, err)
	}
}

func TestFiles_LocateLinkThatLeadsNowhere(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, nil)
	linked(t, "loop", filepath.Join(folder, "loop"))
	linked(t, filepath.Join(t.TempDir(), "none"), filepath.Join(folder, "gone"))
	for _, name := range []string{"loop", "gone"} {
		if at, err := in.Locate(filepath.Join(folder, name)); err == nil || at != (place.Located{}) {
			t.Errorf("Locate(%s) = %+v, %v", name, at, err)
		}
	}
}

// --- Watch ---

func TestFiles_Watch(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "b.txt": "b"})
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	changed, err := in.Watch(ctx, "a.txt")
	must(t, err)
	must(t, in.Write("a.txt", []byte("new")))
	testwait.For(t, func() bool { return len(changed) == 1 })
	if _, err := computer.New().Files(filepath.Join(folder, "none")).Watch(ctx, "a.txt"); err == nil {
		t.Error("a file in a folder that is not there is watched")
	}
}

// --- What a person changes in a list ---

func TestFiles_Make(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a"})
	ctx := t.Context()
	must(t, in.MakeFolder(ctx, "docs"))
	must(t, in.MakeFile(ctx, "docs/new.md"))
	for _, taken := range []string{"a.txt", "docs"} {
		if err := in.MakeFile(ctx, taken); !errors.Is(err, fs.ErrExist) {
			t.Errorf("MakeFile(%s) = %v", taken, err)
		}
		if err := in.MakeFolder(ctx, taken); !errors.Is(err, fs.ErrExist) {
			t.Errorf("MakeFolder(%s) = %v", taken, err)
		}
	}
	if err := in.MakeFile(ctx, "none/a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file in a folder that is not there = %v", err)
	}
	if err := computer.New().Files(filepath.Join(folder, "none")).MakeFile(ctx, "a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file of a folder that is not there = %v", err)
	}
	wantTexts(t, folder, map[string]string{"a.txt": "a", "docs/new.md": ""})
}

func TestFiles_NameIsTooLong(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not say what is wrong with a name")
	}
	folder, in := folderWith(t, map[string]string{"a.txt": "a"})
	long := strings.Repeat("n", 300)
	for _, err := range []error{in.MakeFile(t.Context(), long), in.MakeFolder(t.Context(), long), in.Rename(t.Context(), "a.txt", long)} {
		if tooLong, ok := errors.AsType[*place.NameTooLong](err); !ok || !strings.Contains(tooLong.Error(), "name too long") || tooLong.Unwrap() == nil {
			t.Errorf("a name of 300 letters = %v", err)
		}
	}
	wantTexts(t, folder, map[string]string{"a.txt": "a"})
}

func TestFiles_Rename(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "b.txt": "b", "docs/c.txt": "c"})
	ctx := t.Context()
	for _, taken := range []string{"b.txt", "docs"} {
		if err := in.Rename(ctx, "a.txt", taken); !errors.Is(err, fs.ErrExist) {
			t.Errorf("Rename to %s = %v", taken, err)
		}
	}
	if err := in.Rename(ctx, "none", "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Rename of nothing = %v", err)
	}
	must(t, in.Rename(ctx, "docs", "pages"))
	must(t, in.Rename(ctx, "a.txt", "A.txt"))
	if list, err := in.ReadDir("."); err != nil || list[0].Name() != "A.txt" {
		t.Errorf("the folder has %v, %v", list, err)
	}
	wantTexts(t, folder, map[string]string{"A.txt": "a", "b.txt": "b", "pages/c.txt": "c"})
}

func TestFiles_Delete(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "docs/deep/b.txt": "b", "lib/one/.Git": "gitdir: elsewhere"})
	ctx := t.Context()
	must(t, in.Delete(ctx, "a.txt", false))
	if err := in.Delete(ctx, "a.txt", true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Delete of nothing = %v", err)
	}
	if err := in.Delete(ctx, "docs", false); !errors.Is(err, place.ErrNotEmpty) {
		t.Errorf("Delete of a folder with something in it = %v", err)
	}
	must(t, in.Delete(ctx, "docs", true))
	if err := in.Delete(ctx, "lib", true); !errors.Is(err, place.ErrHasRepository) {
		t.Errorf("Delete of a folder with a working copy = %v", err)
	}
	ended, end := context.WithCancel(ctx)
	end()
	if err := in.Delete(ended, "lib/one", true); err == nil {
		t.Error("nobody waits for the search any more, and the folder is deleted")
	}
	wantTexts(t, folder, map[string]string{"lib/one/.Git": "gitdir: elsewhere"})
}

func TestFiles_DeleteAPart(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"docs/kept/a.txt": "a"})
	testenv.MakeReadOnly(t, filepath.Join(folder, "docs", "kept"))
	err := in.Delete(t.Context(), "docs", true)
	if half, ok := errors.AsType[*place.HalfDeleted](err); !ok || !errors.Is(half, fs.ErrPermission) || half.Error() != half.Err.Error() {
		t.Errorf("Delete = %v", err)
	}
}

// TestFiles_ChangesStayInside reaches nothing outside of the folder, whatever a link leads to.
func TestFiles_ChangesStayInside(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a"})
	outside, _ := folderWith(t, map[string]string{"theirs.txt": "keep"})
	linked(t, outside, filepath.Join(folder, "out"))
	ctx := t.Context()
	for what, err := range map[string]error{
		"MakeFile":   in.MakeFile(ctx, "out/new.txt"),
		"MakeFolder": in.MakeFolder(ctx, "out/new"),
		"Rename":     in.Rename(ctx, "out/theirs.txt", "mine.txt"),
		"Rename to":  in.Rename(ctx, "a.txt", "out/a.txt"),
		"Delete":     in.Delete(ctx, "out/theirs.txt", true),
	} {
		if err == nil {
			t.Errorf("%s goes through a link that leads out", what)
		}
	}
	must(t, in.Delete(ctx, "out", true)) // the link itself
	wantTexts(t, outside, map[string]string{"theirs.txt": "keep"})
	wantTexts(t, folder, map[string]string{"a.txt": "a"})
}

// --- What Wallfacer writes ---

func wantMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	is, err := os.Stat(path)
	must(t, err)
	if got := is.Mode().Perm(); got != want && runtime.GOOS != "windows" {
		t.Errorf("%s has the permissions %o, want %o", path, got, want)
	}
}

func TestFiles_Write(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "b.txt": "b"})
	must(t, in.Write("a.txt", []byte("new")))
	must(t, in.Write("new.txt", []byte("n")))
	must(t, in.WriteSync("b.txt", []byte("synced")))
	wantMode(t, filepath.Join(folder, "a.txt"), 0o600)
	wantMode(t, filepath.Join(folder, "new.txt"), 0o644)
	wantMode(t, filepath.Join(folder, "b.txt"), 0o600)
	testdisk.WantSynced(t, filepath.Join(folder, "b.txt"))
	if err := in.Write("none/a.txt", nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Write into a folder that is not there = %v", err)
	}
	wantTexts(t, folder, map[string]string{"a.txt": "new", "b.txt": "synced", "new.txt": "n"})
}

func TestFiles_Replace(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "docs/b.txt": "b"})
	must(t, in.Replace(map[string][]byte{"a.txt": []byte("1"), "docs/b.txt": []byte("2")}))
	wantMode(t, filepath.Join(folder, "a.txt"), 0o600)
	wantTexts(t, folder, map[string]string{"a.txt": "1", "docs/b.txt": "2"})

	err := in.Replace(map[string][]byte{"a.txt": []byte("x"), "docs/b.txt": []byte("x"), "none.txt": []byte("x")})
	not, ok := errors.AsType[*place.NotWritten](err)
	if !ok || not.Name != "none.txt" || !errors.Is(err, fs.ErrNotExist) || not.Error() != not.Err.Error() {
		t.Errorf("Replace of a file that is not there = %v", err)
	}
	if err := in.Replace(map[string][]byte{"docs": nil}); err == nil {
		t.Error("a folder was replaced by a file")
	}
	wantTexts(t, folder, map[string]string{"a.txt": "1", "docs/b.txt": "2"})
}

func TestFiles_Add(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"docs/a.txt": "a"})
	made, err := in.Add(map[string][]byte{"docs/b.txt": []byte("b"), "specs/one/c.md": []byte("c"), "specs/d.md": []byte("d")})
	must(t, err)
	all := map[string]string{"docs/a.txt": "a", "docs/b.txt": "b", "specs/one/c.md": "c", "specs/d.md": "d"}
	wantTexts(t, folder, all)
	if want := []string{"docs/b.txt", "specs", "specs/d.md", "specs/one", "specs/one/c.md"}; !slices.Equal(slices.Sorted(slices.Values(made)), want) {
		t.Errorf("Add has made %q, want %q", made, want)
	}
	// One that is taken keeps all others away, with their folders.
	_, err = in.Add(map[string][]byte{"docs/a.txt": nil, "new/deep/x.md": nil, "new/y.md": nil})
	if not, ok := errors.AsType[*place.NotWritten](err); !ok || not.Name != "docs/a.txt" || !errors.Is(err, fs.ErrExist) {
		t.Errorf("Add over a file = %v", err)
	}
	if _, err := in.Add(map[string][]byte{"docs/a.txt/x.md": nil}); err == nil {
		t.Error("a file was made in a file")
	}
	wantTexts(t, folder, all)
	must(t, in.Remove(made...))
	wantTexts(t, folder, map[string]string{"docs/a.txt": "a"})
}

// TestFiles_AddWithoutPermission leaves nothing of the folders that were made for the file.
func TestFiles_AddWithoutPermission(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"docs/a.txt": "a"})
	testenv.MakeReadOnly(t, filepath.Join(folder, "docs"))
	for _, name := range []string{"docs/b.txt", "docs/new/b.txt"} {
		if _, err := in.Add(map[string][]byte{name: nil}); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("Add(%s) = %v", name, err)
		}
	}
	wantTexts(t, folder, map[string]string{"docs/a.txt": "a"})
}

func TestFiles_Move(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "docs/b.txt": "b", "c.txt": "c"})
	must(t, in.Move(map[string]string{"a.txt": "old/a.txt", "docs/b.txt": "old/deep/b.txt"}))
	moved := map[string]string{"old/a.txt": "a", "docs/": "", "old/deep/b.txt": "b", "c.txt": "c"}
	wantTexts(t, folder, moved)

	err := in.Move(map[string]string{"c.txt": "old/a.txt"})
	if taken, ok := errors.AsType[*place.Taken](err); !ok || *taken != (place.Taken{From: "c.txt", To: "old/a.txt"}) || taken.Error() != "a file is already there" {
		t.Errorf("Move over a file = %v", err)
	}
	// One that cannot be moved brings the others back.
	if err := in.Move(map[string]string{"c.txt": "d.txt", "old/a.txt": "a.txt", "none": "e.txt"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Move of nothing = %v", err)
	}
	if err := in.Move(map[string]string{"old/a.txt": "c.txt/a.txt"}); err == nil {
		t.Error("a file was moved into a file")
	}
	wantTexts(t, folder, moved)
}

func TestFiles_Remove(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"a.txt": "a", "docs/b.txt": "b", "full/c.txt": "c", "full/d.txt": "d"})
	err := in.Remove("none.txt", "a.txt", "docs/b.txt", "docs", "full/c.txt", "full")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove of a file that is not there = %v", err)
	}
	wantTexts(t, folder, map[string]string{"full/d.txt": "d"})
}

// --- Walk ---

func TestWalk(t *testing.T) {
	t.Parallel()
	folder, in := folderWith(t, map[string]string{"docs/a.md": "a", "docs/skip/b.md": "b", "docs/z.md": "z"})
	linked(t, "docs", filepath.Join(folder, "link"))
	walk := func(root string, until error) (seen []string, err error) {
		err = place.Walk(in, root, func(path string, d fs.DirEntry, err error) error {
			seen = append(seen, path)
			if err != nil {
				return err
			}
			if d.Name() == "skip" {
				return fs.SkipDir
			}
			return until
		})
		return seen, err
	}
	for _, c := range []struct {
		root  string
		until error
		want  []string
	}{
		{"docs", nil, []string{"docs", "docs/a.md", "docs/skip", "docs/z.md"}},
		{"docs/a.md", nil, []string{"docs/a.md"}},
		{"link", nil, []string{"link"}}, // alone
		{"link", fs.SkipDir, []string{"link"}},
		{"link", fs.SkipAll, []string{"link"}},
	} {
		if seen, err := walk(c.root, c.until); err != nil || !slices.Equal(seen, c.want) {
			t.Errorf("Walk(%s) has seen %q, %v, want %q", c.root, seen, err, c.want)
		}
	}
	if seen, err := walk("none", nil); !errors.Is(err, fs.ErrNotExist) || len(seen) != 1 {
		t.Errorf("Walk of nothing has seen %q, %v", seen, err)
	}
}

func TestIsGitPath(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{".git": true, "a/.GIT/config": true, `C:\x\.git\hooks`: true, ".gitignore": false, "a/git": false, "": false} {
		if got := place.IsGitPath(path); got != want {
			t.Errorf("IsGitPath(%q) = %v", path, got)
		}
	}
}
