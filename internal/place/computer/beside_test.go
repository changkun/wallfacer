// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
)

// besideOf returns the folder of the task t1 that has these files, and its path.
func besideOf(t *testing.T, texts map[string]string) (place.TaskFolder, string) {
	t.Helper()
	here, root := rooms(t)
	folder := here.Beside("t1")
	for name, text := range texts {
		must(t, folder.Write(place.TaskFile{Name: name, Content: []byte(text)}))
	}
	return folder, filepath.Join(root, "t1", ".task")
}

func namesOf(files []place.Found) (names []string) {
	for _, f := range files {
		names = append(names, f.Name)
	}
	return names
}

func TestTaskFolder_Path(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, nil)
	if got := folder.Path("."); got != at {
		t.Errorf("the folder is %s, want %s", got, at)
	}
	if got, want := folder.Path("parts/a/answer.md"), filepath.Join(at, "parts", "a", "answer.md"); got != want {
		t.Errorf("the file is %s, want %s", got, want)
	}
	if exists(filepath.Dir(at)) {
		t.Error("to ask for a path makes a folder")
	}
}

// Before anybody has written something there is nothing, which is no error for who lists or removes.
func TestTaskFolder_ThatIsNotThere(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, nil)
	if files, err := folder.List("outbox"); err != nil || len(files) != 0 {
		t.Errorf("the files are %v, %v", files, err)
	}
	must(t, folder.Remove("budget.md"))
	if _, err := folder.Look("board.json"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("to look at a file: %v", err)
	}
	if _, err := folder.Read("board.json", 10); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("to read a file: %v", err)
	}
	if exists(filepath.Dir(at)) {
		t.Error("there is a room")
	}
}

func TestTaskFolder_Make(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"inbox/a.md": "a"})
	must(t, folder.Make("inbox", "parts/one"))
	wantTexts(t, at, map[string]string{"inbox/a.md": "a", "parts/one/": ""})
	if err := folder.Make("inbox/a.md"); err == nil {
		t.Error("a file is taken for a folder")
	}
}

func TestTaskFolder_Write(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"board.json": "old"})
	must(t, folder.Write(place.TaskFile{Name: "board.json", Content: []byte("new")}, place.TaskFile{Name: "parts/one/answer.md", Content: []byte("yes")}))
	wantTexts(t, at, map[string]string{"board.json": "new", "parts/one/answer.md": "yes"})
	if info, err := os.Stat(filepath.Join(at, "board.json")); err != nil || runtime.GOOS != "windows" && info.Mode() != 0o644 {
		t.Errorf("the file is %v, %v", info, err)
	}

	// The second has the name of a folder with something in it.
	err := folder.Write(place.TaskFile{Name: "a", Content: []byte("a")}, place.TaskFile{Name: "parts"}, place.TaskFile{Name: "state.json"})
	if err == nil {
		t.Error("a file is in the place of a folder")
	}
	wantTexts(t, at, map[string]string{"board.json": "new", "parts/one/answer.md": "yes", "a": "a"})
	if err := folder.Write(place.TaskFile{Name: "a/b"}); err == nil {
		t.Error("a file is in a file")
	}
}

func TestTaskFolder_LookAndList(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"outbox/b.md": "two", "outbox/a.md": "1", "outbox/more/c.md": "c"})
	linked(t, "a.md", filepath.Join(at, "outbox", "link.md"))
	when := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	must(t, os.Chtimes(filepath.Join(at, "outbox", "a.md"), when, when))
	files, err := folder.List("outbox")
	if names := namesOf(files); err != nil || !slices.Equal(names, []string{"a.md", "b.md"}) {
		t.Fatalf("the files are %v, %v", names, err)
	}
	if a := files[0]; a.Size != 1 || !a.At.Equal(when) {
		t.Errorf("the first is %+v", a)
	}
	if again, err := folder.List("outbox"); err != nil || !slices.Equal(again, files) {
		t.Errorf("the same files are %+v and then %+v (%v)", files, again, err)
	}
	if a, err := folder.Look("outbox/a.md"); err != nil || a.Name != "outbox/a.md" || a.Size != 1 || !a.At.Equal(when) {
		t.Errorf("the first is %+v, %v", a, err)
	}
	if _, err := folder.List("outbox/a.md"); err == nil || !strings.Contains(err.Error(), "is no folder") {
		t.Errorf("a file that is listed: %v", err)
	}
}

func TestTaskFolder_Read(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"evidence/a.json": "12345"})
	for most, want := range map[int]string{3: "123", 5: "12345", 9: "12345"} {
		if text, err := folder.Read("evidence/a.json", most); err != nil || string(text) != want {
			t.Errorf("of at most %d bytes it has %q, %v", most, text, err)
		}
	}
	if _, err := folder.Read("evidence", 9); err == nil || err.Error() != "evidence is no file" {
		t.Errorf("a folder that is read: %v", err)
	}
	linked(t, "a.json", filepath.Join(at, "evidence", "b.json"))
	if _, err := folder.Read("evidence/b.json", 9); err == nil || err.Error() != "b.json is no file" {
		t.Errorf("a link that is read: %v", err)
	}
}

func TestTaskFolder_Remove(t *testing.T) {
	t.Parallel()
	folder, at := besideOf(t, map[string]string{"inbox/a.md": "a", "inbox/b.md/c": "c"})
	must(t, folder.Remove("inbox/a.md"))
	must(t, folder.Remove("inbox/a.md"))
	if err := folder.Remove("inbox/b.md"); err == nil {
		t.Error("a folder with something in it is gone")
	}
	must(t, folder.Remove("inbox/b.md/c"))
	must(t, folder.Remove("inbox/b.md"))
	wantTexts(t, at, map[string]string{"inbox/": ""})
}

func TestTaskFolder_TakeFrom(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	folder, room := here.Beside("t1"), filepath.Join(root, "t1")
	copied := filepath.Join(room, "app")
	write(t, copied, "main.go", "package main")
	must(t, folder.TakeFrom(copied, "pictures", "evidence")) // there are none
	wantTexts(t, room, map[string]string{"app/main.go": "package main"})

	write(t, copied, "pictures/a.png", "new")
	write(t, copied, "pictures/tries/b.png", "b")
	must(t, folder.Write(place.TaskFile{Name: "evidence/a.png", Content: []byte("old")}))
	when := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	must(t, os.Chtimes(filepath.Join(copied, "pictures", "a.png"), when, when))
	must(t, folder.TakeFrom(copied, "pictures", "evidence"))
	wantTexts(t, room, map[string]string{"app/main.go": "package main", ".task/evidence/a.png": "new"})
	if a, err := folder.Look("evidence/a.png"); err != nil || !a.At.Equal(when) {
		t.Errorf("the picture is %+v, %v, want it with its time", a, err)
	}

	// The rooms have moved since the copy was made, and a link leads there.
	linked(t, root, root+"-before")
	write(t, copied, "pictures/c.png", "c")
	must(t, folder.TakeFrom(filepath.Join(root+"-before", "t1", "app"), "pictures", "evidence"))
	wantTexts(t, room, map[string]string{"app/main.go": "package main", ".task/evidence/a.png": "new", ".task/evidence/c.png": "c"})
	must(t, folder.TakeFrom(filepath.Join(root, "gone", "app"), "pictures", "evidence"))

	write(t, copied, "pictures/a.png", "a")
	must(t, folder.Remove("evidence/a.png"))
	must(t, folder.Write(place.TaskFile{Name: "evidence/a.png/in the way"}))
	if err := folder.TakeFrom(copied, "pictures", "evidence"); err == nil || !exists(filepath.Join(copied, "pictures", "a.png")) {
		t.Errorf("a picture that cannot be moved: %v, want that it stays", err)
	}
	if err := folder.TakeFrom(t.TempDir(), "pictures", "evidence"); err == nil || !strings.Contains(err.Error(), "is no working copy of t1") {
		t.Errorf("a folder elsewhere: %v", err)
	}
}

// Agents can put a link in the place of any file and folder, and of the folder itself and its room.
func TestTaskFolder_NoLinkLeadsOut(t *testing.T) {
	t.Parallel()
	for _, link := range []string{".task/outbox", ".task/evidence", ".task", "."} {
		t.Run(link, func(t *testing.T) {
			t.Parallel()
			here, root := rooms(t)
			// The names are there by whichever link somebody goes.
			out, theirs := t.TempDir(), map[string]string{}
			for _, in := range []string{"", "outbox/", "evidence/", ".task/outbox/", ".task/evidence/"} {
				theirs[in+"a.md"] = "theirs"
				write(t, out, in+"a.md", "theirs")
			}
			folder, room := here.Beside("t1"), filepath.Join(root, "t1")
			at := filepath.Join(room, filepath.FromSlash(link))
			must(t, os.MkdirAll(filepath.Dir(at), 0o755))
			linked(t, out, at)
			copied := filepath.Join(room, "app")
			if link != "." {
				write(t, copied, "pictures/a.md", "a picture")
			}

			for _, in := range []string{"outbox", "evidence"} {
				if !strings.HasPrefix(".task/"+in, link) && link != "." {
					continue
				}
				name := in + "/a.md"
				if files, err := folder.List(in); err == nil {
					t.Errorf("%s has %v", in, files)
				}
				if text, err := folder.Read(name, 9); err == nil {
					t.Errorf("%s has %q", name, text)
				}
				if found, err := folder.Look(name); err == nil {
					t.Errorf("%s is %+v", name, found)
				}
				for what, err := range map[string]error{
					"Make": folder.Make(in), "Remove": folder.Remove(name),
					"Write":    folder.Write(place.TaskFile{Name: name, Content: []byte("new")}),
					"TakeFrom": folder.TakeFrom(copied, "pictures", in),
				} {
					if err == nil {
						t.Errorf("%s has done something at %s", what, name)
					}
				}
			}
			wantTexts(t, out, theirs)
		})
	}
}

// A file that is a link itself is replaced or removed, and what it leads to stays.
func TestTaskFolder_AFileThatIsALink(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	write(t, out, "a.md", "theirs")
	here, root := rooms(t)
	folder, room := here.Beside("t1"), filepath.Join(root, "t1")
	must(t, folder.Make("."))
	for _, name := range []string{"written", "removed"} {
		linked(t, filepath.Join(out, "a.md"), filepath.Join(room, ".task", name))
	}
	must(t, folder.Write(place.TaskFile{Name: "written", Content: []byte("new")}))
	must(t, folder.Remove("removed"))
	write(t, room, "app/a.txt", "a")
	linked(t, out, filepath.Join(room, "app", "pictures"))
	must(t, folder.TakeFrom(filepath.Join(room, "app"), "pictures", "evidence"))
	wantTexts(t, room, map[string]string{".task/written": "new", "app/a.txt": "a"})
	wantTexts(t, out, map[string]string{"a.md": "theirs"})
}

// A name comes from the caller, and can be none of a file in the folder.
func TestTaskFolder_NamesThatLeadOut(t *testing.T) {
	t.Parallel()
	folder, _ := besideOf(t, nil)
	const name = "../a"
	_, listed := folder.List(name)
	_, looked := folder.Look(name)
	_, read := folder.Read(name, 1)
	copied := filepath.Dir(folder.Path("."))
	for what, err := range map[string]error{
		"List": listed, "Look": looked, "Read": read, "Make": folder.Make(name), "Write": folder.Write(place.TaskFile{Name: name}),
		"Remove": folder.Remove(name), "TakeFrom": folder.TakeFrom(copied, name, "evidence"),
	} {
		if err == nil || !strings.Contains(err.Error(), "invalid") {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// A computer without working copies has no such folders, and makes none where the program runs.
func TestTaskFolder_WithoutRooms(t *testing.T) {
	t.Parallel()
	folder := computer.New().Beside("t1")
	_, read := folder.Read("a", 1)
	for what, err := range map[string]error{"Read": read, "Make": folder.Make("a"), "Write": folder.Write(place.TaskFile{Name: "a"})} {
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// What cannot be made or written is an error, whatever is in the way.
func TestTaskFolder_SomethingIsInTheWay(t *testing.T) {
	t.Parallel()
	here, root := rooms(t)
	write(t, root, "t1/.task", "a file")
	write(t, root, "t2", "a file")
	write(t, root, "file", "a file")
	for what, folder := range map[string]place.TaskFolder{
		"the folder": here.Beside("t1"), "the room": here.Beside("t2"), "the folder of all rooms": computer.With(nil, filepath.Join(root, "file"), "").Beside("t1"),
	} {
		if err := folder.Make("inbox"); err == nil {
			t.Errorf("%s is a file, and there is an inbox", what)
		}
		if _, err := folder.List("inbox"); err == nil {
			t.Errorf("%s is a file, and the inbox has a list", what)
		}
	}
}
