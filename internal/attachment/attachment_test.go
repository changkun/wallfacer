// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package attachment_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
)

func keep(t *testing.T, w attachment.Waiting, name, content string) attachment.Source {
	t.Helper()
	file, err := w.Keep(name, strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	source, err := w.Find(file.ID)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func read(t *testing.T, s attachment.Source) string {
	t.Helper()
	f, err := s.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func names(files []attachment.File) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Name)
	}
	return out
}

func TestKeep_NamesEveryFileSoThatItCanBeStored(t *testing.T) {
	w := attachment.WaitingIn(t.TempDir())
	long := strings.Repeat("ä", 200)
	for name, want := range map[string]string{
		"error.png":                        "error.png",
		"../../etc/passwd":                 "passwd",
		`C:\Users\me\shot.png`:             "shot.png",
		"a\x00b\nc\u202egnp.exe":           "abcgnp.exe",
		"what? <now>.txt":                  "what_ _now_.txt",
		"Screenshot 14.03\u202fPM.png":     "Screenshot 14.03 PM.png",
		"..":                               "file",
		"":                                 "file",
		"con.txt":                          "_con.txt",
		"notes. ":                          "notes",
		".gitignore":                       ".gitignore",
		"\xff\xfea.log":                    "a.log",
		long + ".png":                      strings.Repeat("ä", 60) + ".png",
		"One. " + strings.Repeat("b", 200): "One. " + strings.Repeat("b", 115),
	} {
		if got := keep(t, w, name, "x"); got.Name != want {
			t.Errorf("%q is kept as %q, want %q", name, got.Name, want)
		}
	}
}

func TestKeep_KnowsWhatAFileIsByItsContent(t *testing.T) {
	w := attachment.WaitingIn(t.TempDir())
	for _, c := range []struct {
		name, content, kind string
		shown               bool
	}{
		{"a.txt", "\x89PNG\r\n\x1a\n", "image/png", true},
		{"b.png", "<html><script>alert(1)</script>", "text/plain; charset=utf-8", true},
		{"c.svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml", true},
		{"d.svg", `<?xml version="1.0"?><svg/>`, "image/svg+xml", true},
		{"e.avif", "\x00\x00\x00\x20ftypavif\x00\x00", "image/avif", true},
		{"f.pdf", "%PDF-1.7", "application/pdf", false},
		{"g.png", "\x00\x01\x02", "application/octet-stream", false},
		{"empty", "", "text/plain; charset=utf-8", true},
	} {
		got := keep(t, w, c.name, c.content)
		if got.Type != c.kind || got.Shown() != c.shown || got.Size != int64(len(c.content)) {
			t.Errorf("%s is %+v, shown %v", c.name, got.File, got.Shown())
		}
	}
}

func TestKeep_LeavesNothingOfAFileThatBreaksOff(t *testing.T) {
	dir := t.TempDir()
	w := attachment.WaitingIn(dir)
	gone := errors.New("the browser has left")
	_, err := w.Keep("a.png", io.MultiReader(strings.NewReader("half"), iotest.ErrReader(gone)))
	if !errors.Is(err, gone) {
		t.Fatalf("error = %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "files", "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestAdd_GivesEachOwnerTheFileAndEachFileAName(t *testing.T) {
	dir := t.TempDir()
	w := attachment.WaitingIn(dir)
	first, second := keep(t, w, "image.png", "one"), keep(t, w, "image.png", "two")

	task := attachment.FolderIn(filepath.Join(dir, "task"))
	added, err := task.Add([]attachment.Source{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(added); !slices.Equal(got, []string{"image.png", "image-2.png"}) {
		t.Fatalf("they are called %v", got)
	}
	more, err := task.Add([]attachment.Source{second})
	if err != nil || more[0].Name != "image-3.png" || more[0].ID != second.ID {
		t.Fatalf("added later: %+v, %v", more, err)
	}

	// A task that a routine makes gets them from the routine.
	other := attachment.FolderIn(filepath.Join(dir, "other"))
	copied, err := other.Add([]attachment.Source{task.Source(added[1])})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "task")); err != nil {
		t.Fatal(err)
	}
	if got := read(t, other.Source(copied[0])); got != "two" {
		t.Errorf("the other one has %q", got)
	}
	if err := other.Remove(copied); err != nil {
		t.Fatal(err)
	}
	if err := other.Remove(copied); err != nil {
		t.Errorf("removed twice: %v", err)
	}
	if got := read(t, second); got != "two" {
		t.Errorf("the one that waits has %q", got)
	}
}

func TestAdd_TakesAllOrNone(t *testing.T) {
	dir := t.TempDir()
	w := attachment.WaitingIn(dir)
	here, gone := keep(t, w, "a.txt", "a"), keep(t, w, "b.txt", "b")
	if err := os.RemoveAll(filepath.Join(dir, "files", gone.ID.String())); err != nil {
		t.Fatal(err)
	}
	if _, err := attachment.FolderIn(filepath.Join(dir, "task")).Add([]attachment.Source{here, gone}); err == nil {
		t.Fatal("a file that is not there was taken")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "task", "files", "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSweep_RemovesWhatNobodyHasSent(t *testing.T) {
	dir := t.TempDir()
	w := attachment.WaitingIn(dir)
	if err := w.Sweep(time.Now()); err != nil {
		t.Fatalf("without a folder: %v", err)
	}
	file := keep(t, w, "a.txt", "a")
	added, err := attachment.FolderIn(filepath.Join(dir, "task")).Add([]attachment.Source{file})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Sweep(time.Now().Add(6 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Find(file.ID); err != nil {
		t.Errorf("gone after six days: %v", err)
	}
	if err := w.Sweep(time.Now().Add(8 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Find(file.ID); !errors.Is(err, attachment.ErrGone) {
		t.Errorf("after eight days: %v", err)
	}
	if got := read(t, attachment.FolderIn(filepath.Join(dir, "task")).Source(added[0])); got != "a" {
		t.Errorf("the task has %q", got)
	}
}

func TestFind_KnowsOnlyWhatWaits(t *testing.T) {
	if _, err := attachment.WaitingIn(t.TempDir()).Find(uuid.New()); !errors.Is(err, attachment.ErrGone) {
		t.Errorf("error = %v", err)
	}
}

func TestFolderFind_LeavesTheFolderForNoName(t *testing.T) {
	dir := t.TempDir()
	folder := attachment.FolderIn(filepath.Join(dir, "task"))
	if _, err := folder.Add([]attachment.Source{keep(t, attachment.WaitingIn(dir), "a.txt", "a")}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task", "task.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := folder.Find("a.txt")
	if err != nil || read(t, found) != "a" || found.Type != "text/plain; charset=utf-8" {
		t.Errorf("found %+v, %v", found, err)
	}
	for _, name := range []string{"b.txt", "../task.json", "..", ".", "", "/etc/passwd", filepath.Join(dir, "task", "task.json")} {
		if _, err := folder.Find(name); !errors.Is(err, attachment.ErrGone) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestTell_NamesTheWholePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	told := attachment.FolderIn("task").Tell("Fix it.\n", []attachment.File{{Name: "a b.png"}, {Name: "c.pdf"}})
	if !strings.HasPrefix(told, "Fix it.\n\nThese files") {
		t.Errorf("told: %q", told)
	}
	for _, name := range []string{"a b.png", "c.pdf"} {
		if want := "\n- " + filepath.Join(dir, "task", "files", name); !strings.Contains(told, want) {
			t.Errorf("%q does not name %s", told, want)
		}
	}
	if told := attachment.FolderIn("task").Tell(" Fix it.\n", nil); told != " Fix it.\n" {
		t.Errorf("without files it says %q", told)
	}
	if told := attachment.FolderIn("task").Tell("", []attachment.File{{Name: "a"}}); !strings.HasPrefix(told, "These files") {
		t.Errorf("without a text it says %q", told)
	}
}

// No link leads from /proc to another file system, as from one disk to another.
func TestAdd_CopiesWhatItCannotLink(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs a file that is on another file system")
	}
	want, err := os.ReadFile("/proc/version")
	if err != nil {
		t.Fatal(err)
	}
	there := attachment.Folder("/proc").Source(attachment.File{Name: "version"})
	task := attachment.FolderIn(t.TempDir())
	added, err := task.Add([]attachment.Source{there, there})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(added); !slices.Equal(got, []string{"version", "version-2"}) {
		t.Fatalf("they are called %v", got)
	}
	for _, file := range added {
		if got := read(t, task.Source(file)); got != string(want) {
			t.Errorf("%s has %q, want %q", file.Name, got, want)
		}
	}
}

// A folder can be neither linked nor read as a file.
func TestAdd_LeavesNothingOfACopyThatFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "a.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := attachment.Folder(dir).Source(attachment.File{Name: "a.png"})
	if _, err := attachment.FolderIn(filepath.Join(dir, "task")).Add([]attachment.Source{broken}); err == nil {
		t.Fatal("it was taken")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "task", "files", "*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestADiskThatFailsIsNotAFileThatIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows says that there is nothing below a file, as below a folder that is gone")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "files"), nil, 0o600); err != nil { // where the folder has to be
		t.Fatal(err)
	}
	waiting, folder := attachment.WaitingIn(dir), attachment.FolderIn(dir)
	_, kept := waiting.Keep("a.txt", strings.NewReader("a"))
	_, waits := waiting.Find(uuid.New())
	_, taken := folder.Add([]attachment.Source{keep(t, attachment.WaitingIn(t.TempDir()), "a.txt", "a")})
	_, found := folder.Find("a.txt")
	for what, err := range map[string]error{"keep": kept, "find what waits": waits, "take": taken, "find": found} {
		if err == nil || errors.Is(err, attachment.ErrGone) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// A file that comes from another computer has the same ID here, whoever fetches it first.
func TestTake(t *testing.T) {
	w, id := attachment.WaitingIn(t.TempDir()), uuid.New()
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if got, err := w.Take(id, "../a.txt", strings.NewReader("a")); err != nil || got.ID != id || got.Name != "a.txt" || got.Size != 1 {
				t.Errorf("it is %+v, %v", got, err)
			}
		})
	}
	all.Wait()
	if again, err := w.Take(id, "b.txt", strings.NewReader("b")); err != nil || again.Name != "a.txt" || read(t, again) != "a" {
		t.Errorf("taken again, it is %+v, %v", again, err)
	}
	if left, err := os.ReadDir(string(w)); err != nil || len(left) != 1 {
		t.Errorf("there are %v, %v", left, err)
	}
	broken := errors.New("the line is down")
	if _, err := w.Take(uuid.New(), "a", iotest.ErrReader(broken)); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
	// No system moves a folder over one that has something in it.
	for _, name := range []string{"one", "two"} {
		if err := os.MkdirAll(filepath.Join(string(w), uuid.UUID{1}.String(), name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Take(uuid.UUID{1}, "a", strings.NewReader("a")); err == nil {
		t.Error("it cannot be there, and it is no error")
	}
	if left, err := os.ReadDir(string(w)); err != nil || len(left) != 2 {
		t.Errorf("there are %v, %v", left, err)
	}
}
