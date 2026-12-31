// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package homefolder_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/synctest"

	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/running"
)

// person is the home folder of somebody.
type person struct {
	*testing.T
	home, now, was string
}

// somebody has these files in their home folder. A name that ends in a slash is a folder.
func somebody(t *testing.T, files ...string) person {
	t.Helper()
	home := t.TempDir()
	p := person{t, home, filepath.Join(home, ".latere"), filepath.Join(home, ".wallfacer")}
	for _, name := range files {
		path := filepath.Join(home, filepath.FromSlash(name))
		if name[len(name)-1] == '/' {
			p.must(os.MkdirAll(path, 0o755))
			continue
		}
		p.must(os.MkdirAll(filepath.Dir(path), 0o755))
		p.must(os.WriteFile(path, []byte(name), 0o600))
	}
	return p
}

// earlier is somebody who has worked with version 0.8.
func earlier(t *testing.T, more ...string) person {
	t.Helper()
	return somebody(t, append(more, ".wallfacer/.env", ".wallfacer/worktrees/", ".wallfacer/data/w/task.json")...)
}

func (p person) must(err error) {
	p.Helper()
	if err != nil {
		p.Fatal(err)
	}
}

// link makes a link from one path to another.
func (p person) link(target, at string) {
	p.Helper()
	if err := os.Symlink(target, at); err != nil {
		p.Skipf("this system makes no links here: %v", err)
	}
}

// needsLinks skips a test on a system that makes none for this user.
func (p person) needsLinks() person {
	p.Helper()
	at := filepath.Join(p.home, "a-link")
	p.link(p.home, at)
	p.must(os.Remove(at))
	return p
}

// settles has a server start, and returns its folder.
func (p person) settles() string {
	return homefolder.Settle(p.home, homefolder.Move{IsServed: func(string) bool { return false }, Before: func(string) {}})
}

// starts is settles without the time that a start waits.
func (p person) starts() (dir string) {
	p.Helper()
	synctest.Test(p.T, func(*testing.T) { dir = p.settles() })
	return dir
}

func (p person) wantUsed(what, got, want string) {
	p.Helper()
	if got != want {
		p.Errorf("%s: the folder is %s, want %s", what, got, want)
	}
}

// wantMoved checks that everything is in the present folder and the earlier path leads there.
func (p person) wantMoved() {
	p.Helper()
	if to, err := os.Readlink(p.was); err != nil || to != ".latere" {
		p.Errorf("the earlier path leads to %q, %v", to, err)
	}
	for _, dir := range []string{p.now, p.was} {
		if is, err := os.ReadFile(filepath.Join(dir, "data", "w", "task.json")); err != nil || string(is) != ".wallfacer/data/w/task.json" {
			p.Errorf("a task in %s is %q, %v", dir, is, err)
		}
	}
	p.wantUsed("after the move", homefolder.In(p.home), p.now)
}

// wantStayed checks that the earlier folder is there as before, and that nothing was left behind.
func (p person) wantStayed(others ...string) {
	p.Helper()
	info, err := os.Lstat(p.was)
	if err != nil || !info.IsDir() {
		p.Fatalf("the earlier folder is %v, %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(p.was, homefolder.MovedFile)); err == nil {
		p.Error("the folder that stayed says that it was moved")
	}
	entries, err := os.ReadDir(p.home)
	p.must(err)
	if len(entries) != 1+len(others) {
		p.Errorf("in the home folder are %v, want the earlier folder and %v", entries, others)
	}
	p.wantUsed("after the start", homefolder.In(p.home), p.was)
}

func TestTheFolderThatIsUsed(t *testing.T) {
	for name, tt := range map[string]struct {
		files []string
		want  string
	}{
		"nothing":                                {nil, ".latere"},
		"an earlier one":                         {[]string{".wallfacer/.env"}, ".wallfacer"},
		"an earlier one without anything":        {[]string{".wallfacer/"}, ".latere"},
		"another program of Latere":              {[]string{".latere/other.json"}, ".latere"},
		"another program and an earlier one":     {[]string{".latere/other.json", ".wallfacer/.env"}, ".wallfacer"},
		"the present one":                        {[]string{".latere/format.json"}, ".latere"},
		"the present one and an earlier one":     {[]string{".latere/format.json", ".wallfacer/.env"}, ".latere"},
		"one that an earlier version was led to": {[]string{".latere/worktrees/", ".wallfacer/.env"}, ".latere"},
	} {
		p := somebody(t, tt.files...)
		p.wantUsed(name, homefolder.In(p.home), filepath.Join(p.home, tt.want))
		if entries, err := os.ReadDir(p.home); err != nil || len(entries) > len(tt.files) {
			t.Errorf("%s: looking has made %v, %v", name, entries, err)
		}
	}
}

func TestAStartMovesTheFolder(t *testing.T) {
	p := earlier(t).needsLinks()
	var ended string
	got := homefolder.Settle(p.home, homefolder.Move{
		IsServed: func(string) bool { return false },
		Before:   func(dir string) { ended = dir },
	})
	p.wantUsed("the start", got, p.now)
	p.wantMoved()
	if ended != p.was {
		t.Errorf("what still worked was ended in %q, want %s before the move", ended, p.was)
	}
	if got := homefolder.Known(p.now); got != p.was {
		t.Errorf("the folder is known as %s, want %s", got, p.was)
	}
	p.wantUsed("the next start", p.starts(), p.now)
	p.wantMoved()
	// Nothing keeps the server from taking it.
	lock, err := folderlock.Replace(p.now)
	p.must(err)
	lock.Close()
}

func TestAnEmptyFolderIsNotInTheWay(t *testing.T) {
	p := earlier(t, ".latere/").needsLinks()
	p.wantUsed("the start", p.starts(), p.now)
	p.wantMoved()
}

// Some keep the folder on another disk, with a link of their own to it.
func TestALinkOfThePersonGoesAlong(t *testing.T) {
	p := somebody(t, "disk/data/w/task.json", "disk/.env")
	p.link("disk", p.was)
	p.must(os.WriteFile(filepath.Join(p.home, "disk", "data", "w", "task.json"), []byte(".wallfacer/data/w/task.json"), 0o600))
	p.wantUsed("the start", p.starts(), p.now)
	p.wantMoved()

	p = somebody(t, ".wallfacer/.env")
	p.link(".wallfacer", p.now) // the person was faster
	p.wantUsed("a link to the earlier folder", p.starts(), p.now)
	if info, err := os.Lstat(p.was); err != nil || !info.IsDir() {
		t.Errorf("the folder itself is %v, %v", info, err)
	}
}

// A start that was cut off between the move and the link has left no way to the earlier path.
func TestAMissingLinkIsMadeAgain(t *testing.T) {
	p := earlier(t).needsLinks()
	p.starts()
	for range 2 {
		p.must(os.Remove(p.was))
		p.wantUsed("a command", homefolder.In(p.home), p.now)
		if got := homefolder.Known(p.now); got != p.was {
			t.Errorf("the folder is known as %s, want %s", got, p.was)
		}
		p.wantUsed("the start", p.starts(), p.now)
		p.wantMoved()
		p.must(os.Remove(p.was))
		p.must(os.Mkdir(p.was, 0o755)) // empty, as a program leaves it that found none
		p.starts()
		p.wantMoved()
	}

	// One that has something is of another Wallfacer, and not touched.
	p.must(os.Remove(p.was))
	p.must(os.Mkdir(p.was, 0o755))
	p.must(os.WriteFile(filepath.Join(p.was, ".env"), nil, 0o600))
	p.wantUsed("the start", p.starts(), p.now)
	if info, err := os.Lstat(p.was); err != nil || !info.IsDir() {
		t.Errorf("the folder of another one is %v, %v", info, err)
	}
}

func TestAFolderThatWasNeverMovedGetsNoLink(t *testing.T) {
	for name, files := range map[string][]string{"nothing": nil, "a Wallfacer": {".latere/format.json"}, "another program": {".latere/other.json"}} {
		p := somebody(t, files...)
		p.wantUsed(name, p.starts(), p.now)
		if _, err := os.Lstat(p.was); err == nil {
			t.Errorf("%s: there is an earlier path now", name)
		}
		if got := homefolder.Known(p.now); got != p.now {
			t.Errorf("%s: the folder is known as %s", name, got)
		}
	}
}

func TestAFolderThatIsUsedStays(t *testing.T) {
	t.Run("by a server", func(t *testing.T) {
		p := earlier(t).needsLinks()
		lock, err := folderlock.Use(p.was)
		p.must(err)
		p.wantUsed("the start", p.starts(), p.was)
		p.wantStayed()
		lock.Close()
		p.wantUsed("the start after it", p.starts(), p.now)
	})
	t.Run("by a server that has only the tasks", func(t *testing.T) {
		p := earlier(t).needsLinks()
		server, err := running.Take(filepath.Join(p.was, "data"))
		p.must(err)
		p.wantUsed("the start", p.starts(), p.was)
		p.wantStayed()
		server.Close()
		p.wantUsed("the start after it", p.starts(), p.now)
	})
	t.Run("by a server without a lock", func(t *testing.T) {
		p := earlier(t).needsLinks()
		p.wantUsed("the start", homefolder.Settle(p.home, homefolder.Move{
			IsServed: func(dir string) bool { return dir == p.was },
			Before:   func(string) { t.Error("the agents of a server that runs are ended") },
		}), p.was)
		p.wantStayed()
	})
}

// A restore and the move of another start have the folder for a moment.
func TestAStartWaitsForWhoChangesTheFolder(t *testing.T) {
	p := earlier(t).needsLinks()
	synctest.Test(t, func(*testing.T) {
		lock, err := folderlock.Replace(p.was)
		p.must(err)
		used := make(chan string)
		go func() { used <- p.settles() }()
		synctest.Wait()
		lock.Close()
		p.wantUsed("the start", <-used, p.now)
	})
	p.wantMoved()
}

func TestStartsAtTheSameTimeUseOneFolder(t *testing.T) {
	p := earlier(t).needsLinks()
	const starts = 8
	used := make(chan string)
	for range starts {
		go func() { used <- p.settles() }()
	}
	for range starts {
		p.wantUsed("a start", <-used, p.now)
	}
	p.wantMoved()
}

func TestAFolderOfAnotherProgramIsNotTouched(t *testing.T) {
	p := earlier(t, ".latere/other.json").needsLinks()
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed(".latere")
	if entries, err := os.ReadDir(p.now); err != nil || len(entries) != 1 {
		t.Errorf("the folder of the other program has %v, %v", entries, err)
	}
}

func TestAFolderStaysWhereNoLinkCanBeMade(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("everybody here can write into a folder that is only to be read")
	}
	p := earlier(t)
	p.must(os.Chmod(p.home, 0o555))
	t.Cleanup(func() { _ = os.Chmod(p.home, 0o755) }) // so that it can be deleted
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed()
}

// The person can have the new folder on a disk that is not connected at the moment.
func TestALinkToNowhereIsNotReplaced(t *testing.T) {
	p := earlier(t)
	p.link("disk", p.now)
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed(".latere")

	p = earlier(t).needsLinks()
	p.starts()
	p.must(os.Remove(p.was))
	p.link("disk", p.was)
	p.wantUsed("the start", p.starts(), p.now)
	if to, err := os.Readlink(p.was); err != nil || to != "disk" {
		t.Errorf("the link of the person leads to %q, %v", to, err)
	}
}

func TestAFolderStaysWithoutLocks(t *testing.T) {
	p := earlier(t, ".wallfacer/server.lock/") // which cannot be opened as a file
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed()
}

func TestAFolderStaysThatCannotBeWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("everybody here can write into a folder that is only to be read")
	}
	p := earlier(t, ".wallfacer/server.lock")
	p.must(os.Chmod(p.was, 0o555))
	t.Cleanup(func() { _ = os.Chmod(p.was, 0o755) }) // so that it can be deleted
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed()
}

// A start that was cut off can have left the link that it tried.
func TestATriedLinkThatIsLeftIsNoObstacle(t *testing.T) {
	p := earlier(t)
	p.link(".wallfacer", p.was+".link")
	p.wantUsed("the start", p.starts(), p.now)
	p.wantMoved()
	if _, err := os.Lstat(p.was + ".link"); err == nil {
		t.Error("the link that was tried is still there")
	}
}

// On Windows another start can come in between, because the locks are let go of there.
func TestAStartThatWasOvertakenUsesTheFolderOfTheOther(t *testing.T) {
	p := earlier(t).needsLinks()
	used := homefolder.Settle(p.home, homefolder.Move{
		IsServed: func(string) bool { return false },
		Before: func(string) {
			p.must(os.MkdirAll(filepath.Join(p.now, "worktrees"), 0o755))
		},
	})
	p.wantUsed("the start", used, p.now)
	if _, err := os.Stat(filepath.Join(p.was, "data", "w", "task.json")); err != nil {
		t.Errorf("the earlier folder was touched: %v", err)
	}
}

// The folder itself could be renamed here, so it stays only when a link was tried before.
func TestALinkIsTriedBeforeTheMove(t *testing.T) {
	p := earlier(t, ".wallfacer.link/of-the-person")
	p.wantUsed("the start", p.starts(), p.was)
	p.wantStayed(".wallfacer.link")
}

// A copy of a folder that was moved is a folder of its own.
func TestACopyIsKnownByItsOwnPath(t *testing.T) {
	p := earlier(t).needsLinks()
	p.starts()
	other := filepath.Join(p.home, "copy")
	p.must(os.CopyFS(other, os.DirFS(p.now)))
	if got := homefolder.Known(other); got != other {
		t.Errorf("the copy is known as %s", got)
	}
}
