// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup_test

import (
	"archive/zip"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/pkg/backupfile"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// kept are files that cannot be made again.
var kept = map[string]string{
	"workspaces.json":                                            `[{"name":"parser"}]`,
	"data/0123456789abcdef/t1/task.json":                         `{"title":"one"}`,
	"data/0123456789abcdef/t1/outputs/1.json":                    "output",
	"data/0123456789abcdef/notes/n1/me.pcm":                      strings.Repeat("sound", 1000),
	"data/0123456789abcdef/whiteboards/first/drawing.excalidraw": "{}",
	"agent-sessions/k/s1/messages.jsonl":                         "{}\n{}\n",
	"agents/mine.yaml":                                           "slug: mine",
	"flows/mine.yaml":                                            "slug: mine",
	"prompts/title.tmpl":                                         "Name it",
	"calendars/own.json":                                         "[]",
	"calendars/plans.json":                                       "{}",
	"specs/app-1a2b3c4d/specs/default/login.md":                  "# Login",
	"specs/app-1a2b3c4d/.git/HEAD":                               "ref: refs/heads/main",
	"recording.json":                                             `{"by":"nobody"}`,
	"something-a-later-version-adds.json":                        "new",
}

// madeAgain are files that no backup has.
var madeAgain = map[string]string{
	"worktrees/t1/parser/main.go":           "package main",
	"tmp/speech/x.wav":                      "x",
	"processes/4711.json":                   "{}",
	"instance-id":                           "this computer",
	"moved.json":                            `{"from":"/home/ada/.wallfacer"}`,
	"rules.json":                            "of the organization",
	"spent.json":                            "$5",
	"hook-trust.json":                       "allowed",
	"calendars/read-google-1.json":          "events",
	"data/0123456789abcdef/t1/.tmp-1234567": "half",
	"data/running/address":                  "http://localhost:8080",
	"before-restore-20260101-000000/a.json": "old",
	"restoring-123/a.json":                  "old",
}

// secrets are files with what opens accounts.
var secrets = map[string]string{
	"github.secret":     "secret-github",
	"calendar-1.secret": "secret-calendar",
	"server.secret":     "secret-server",
	"server.json":       `{"address":"secret-address"}`,
	"server-api-key":    "secret-api-key",
	"cookie-key":        "secret-cookie",
}

const envText = "# Mine\nANTHROPIC_API_KEY=secret-anthropic\nMY_PASSWORD=secret-password\nWALLFACER_MAX_PARALLEL=7\n"

func write(t *testing.T, dir string, files ...map[string]string) {
	t.Helper()
	for _, some := range files {
		for name, content := range some {
			file := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func placeIn(dir string) backup.Place {
	return backup.Place{Config: dir, Data: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}
}

// aPlace returns a folder with everything in it.
func aPlace(t *testing.T) backup.Place {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, kept, madeAgain, secrets, map[string]string{".env": envText, ".env.old": envText})
	return placeIn(dir)
}

func save(t *testing.T, p backup.Place, o backup.Options) backup.Made {
	t.Helper()
	made, err := backup.Write(t.Context(), p, filepath.Join(t.TempDir(), "b.zip"), o)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

// filesIn returns what is in each file below a folder, by its name.
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(name) == folderlock.Name {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		files[name] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// contentsOf returns what is in each file of a backup.
func contentsOf(t *testing.T, file string) map[string]string {
	t.Helper()
	archive, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	files := map[string]string{}
	for _, f := range archive.File {
		raw, err := fs.ReadFile(archive, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(raw)
	}
	return files
}

func same(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if value, ok := got[name]; !ok || value != want[name] {
			t.Errorf("%s: %s is %.200q (there: %v), want %.200q", what, name, value, ok, want[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			t.Errorf("%s: has %s", what, name)
		}
	}
}

func merged(files ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, some := range files {
		maps.Copy(all, some)
	}
	return all
}

func TestABackupHasWhatCannotBeMadeAgainAndNoSecret(t *testing.T) {
	made := save(t, aPlace(t), backup.Options{Version: "1.2.3"})
	got := contentsOf(t, made.File)
	if !strings.Contains(got["wallfacer-backup.json"], "1.2.3") {
		t.Errorf("the backup says of itself %q", got["wallfacer-backup.json"])
	}
	delete(got, "wallfacer-backup.json")
	same(t, "the backup", got, merged(kept, map[string]string{".env": "\nWALLFACER_MAX_PARALLEL=7\n"}))
	for name, content := range got {
		if strings.Contains(content, "secret-") {
			t.Errorf("there is a secret in %s", name)
		}
	}
	info, err := os.Stat(made.File)
	if err != nil {
		t.Fatal(err)
	}
	if made.Files != len(got) || made.Bytes != info.Size() || time.Since(made.At) > time.Minute {
		t.Errorf("it is said to be %+v, and has %d files and %d bytes", made, len(got), info.Size())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("others can read it: %v", info.Mode())
	}
}

// With its secrets, a backup has those of the keyring too, and another computer needs no
// keyring for them.
func TestABackupWithItsSecrets(t *testing.T) {
	p := aPlace(t)
	inRing := "keyring"
	if err := envconfig.Update(p.EnvFile, envconfig.Updates{SecretStore: &inRing}); err != nil {
		t.Fatal(err)
	}
	if err := (envconfig.Secret{EnvFile: p.EnvFile, Name: "speech-service"}).Save("secret-speech"); err != nil {
		t.Fatal(err)
	}
	made := save(t, p, backup.Options{Secrets: true, SecretNames: []string{"speech-service", "github", "never-saved"}})

	there := placeIn(t.TempDir())
	done, err := backup.Restore(t.Context(), there, made.File)
	if err != nil {
		t.Fatal(err)
	}
	if !done.Secrets || len(done.Aside) != 0 {
		t.Errorf("the restore says %+v", done)
	}
	keyring.MockInit()
	got := filesIn(t, there.Config)
	got[".env"] = strings.ReplaceAll(got[".env"], "\n\n", "\n")
	same(t, "the other computer", got, merged(kept, secrets, map[string]string{
		".env.old": envText, "speech-service.secret": "secret-speech",
		".env": "# Mine\nMY_PASSWORD=secret-password\nWALLFACER_MAX_PARALLEL=7\n\nANTHROPIC_API_KEY=secret-anthropic\n",
	}))
}

// The person has taken their data to another disk, and their agents to the folder in
// which they keep such files.
func TestABackupFollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link needs a right that not everybody has")
	}
	dir, elsewhere := t.TempDir(), t.TempDir()
	write(t, elsewhere, map[string]string{"disk/k/t/task.json": "{}", "agents/mine.yaml": "slug: mine"})
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(elsewhere, "disk"), "data")
	link(filepath.Join(elsewhere, "agents"), "agents")
	link(filepath.Join(elsewhere, "gone"), "to-nothing")
	link(".", "to-itself")

	got := contentsOf(t, save(t, placeIn(dir), backup.Options{}).File)
	for _, name := range []string{"data/k/t/task.json", "agents/mine.yaml"} {
		if got[name] == "" {
			t.Errorf("%s is missing", name)
		}
	}
}

func TestWhereABackupIsNotWritten(t *testing.T) {
	p := aPlace(t)
	there := filepath.Join(t.TempDir(), "b.zip")
	write(t, filepath.Dir(there), map[string]string{"b.zip": "mine"})
	for name, tt := range map[string]struct {
		file string
		want error
	}{
		"over another file":      {there, fs.ErrExist},
		"into a missing folder":  {filepath.Join(t.TempDir(), "none", "b.zip"), backupfile.ErrNoFolder},
		"into the folder itself": {filepath.Join(p.Config, "b.zip"), backup.ErrInside},
		"into its data":          {filepath.Join(p.Data, "b.zip"), backup.ErrInside},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := backup.Write(t.Context(), p, tt.file, backup.Options{}); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
	same(t, "the folder with the other file", filesIn(t, filepath.Dir(there)), map[string]string{"b.zip": "mine"})
	if _, err := backup.Write(t.Context(), placeIn(filepath.Join(t.TempDir(), "none")), filepath.Join(t.TempDir(), "b.zip"), backup.Options{}); !errors.Is(err, backup.ErrNothing) {
		t.Errorf("a computer without Wallfacer: %v", err)
	}
}

// A backup that fails leaves nothing that looks like one.
func TestABackupThatFailsIsNotThere(t *testing.T) {
	p := aPlace(t)
	// What the settings name in the keyring is not there.
	write(t, p.Config, map[string]string{".env": "WALLFACER_SECRET_STORE=keyring\nWALLFACER_SECRET_BUNDLE=0189b3a0-0000-7000-8000-000000000000\n"})
	dir := t.TempDir()
	if _, err := backup.Write(t.Context(), p, filepath.Join(dir, "b.zip"), backup.Options{Secrets: true}); err == nil {
		t.Error("a backup without its secrets is said to have them")
	}
	same(t, "the folder for the backup", filesIn(t, dir), map[string]string{})
}

// Where a file is expected there can be a folder, by the hand of a person.
func TestABackupSaysWhatCannotBeRead(t *testing.T) {
	for _, name := range []string{".env", "server.json", "github.secret"} {
		t.Run(name, func(t *testing.T) {
			p := aPlace(t)
			odd := filepath.Join(p.Config, name)
			if err := errors.Join(os.Remove(odd), os.Mkdir(odd, 0o755)); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if _, err := backup.Write(t.Context(), p, filepath.Join(dir, "b.zip"), backup.Options{Secrets: true}); err == nil || !strings.Contains(err.Error(), "save the") {
				t.Errorf("got %v", err)
			}
			same(t, "the folder for the backup", filesIn(t, dir), map[string]string{})
		})
	}
}

// A recording has a hundred megabytes and is not read at once.
func TestALargeFileIsSavedWhole(t *testing.T) {
	p := aPlace(t)
	const name = "data/0123456789abcdef/notes/n2/me.pcm"
	sound := strings.Repeat("0123456789abcdef", 1<<20) + "the end"
	write(t, p.Config, map[string]string{name: sound})
	made := save(t, p, backup.Options{})
	if err := os.Remove(filepath.Join(p.Config, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.Restore(t.Context(), p, made.File); err != nil {
		t.Fatal(err)
	}
	if filesIn(t, p.Config)[name] != sound {
		t.Error("the recording is not what it was")
	}
}

func TestARestoreThatCannotBegin(t *testing.T) {
	made := save(t, aPlace(t), backup.Options{})
	p := aPlace(t)
	before := filesIn(t, p.Config)
	if _, err := backup.Restore(t.Context(), p, filepath.Join(t.TempDir(), "none.zip")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without the file: %v", err)
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if _, err := backup.Restore(ended, p, made.File); !errors.Is(err, context.Canceled) {
		t.Errorf("when the person ends it: %v", err)
	}
	same(t, "the folder", filesIn(t, p.Config), before)

	dir := t.TempDir()
	write(t, dir, map[string]string{"file": "mine"})
	if _, err := backup.Restore(t.Context(), placeIn(filepath.Join(dir, "file")), made.File); err == nil {
		t.Error("a restore into a file is said to have worked")
	}
	same(t, "the folder with the file", filesIn(t, dir), map[string]string{"file": "mine"})

	// The keys that are here belong to the settings, so they have to be read.
	if err := errors.Join(os.Remove(p.EnvFile), os.Mkdir(p.EnvFile, 0o755)); err != nil {
		t.Fatal(err)
	}
	before = filesIn(t, p.Config)
	if _, err := backup.Restore(t.Context(), p, made.File); err == nil {
		t.Error("a restore over settings that cannot be read is said to have worked")
	}
	same(t, "the folder with other settings", filesIn(t, p.Config), before)
}

func TestARestoreOnTheSameComputer(t *testing.T) {
	p := aPlace(t)
	recorded, old := filepath.Join(p.Data, "0123456789abcdef", "notes", "n1", "me.pcm"), time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(recorded, old, old); err != nil {
		t.Fatal(err)
	}
	made := save(t, p, backup.Options{Version: "1.2.3"})
	later := map[string]string{
		"workspaces.json":                     "broken",
		"data/fedcba9876543210/t9/task.json":  "since then",
		"since-then.json":                     "x",
		".env":                                "ANTHROPIC_API_KEY=secret-new\nWALLFACER_MAX_PARALLEL=1\nMY_PASSWORD=secret-mine\n",
		"worktrees/t1/parser/main.go":         "package changed",
		"spent.json":                          "$9",
		"something-a-later-version-adds.json": "newer",
	}
	write(t, p.Config, later)
	if err := os.Remove(filepath.Join(p.Config, "prompts", "title.tmpl")); err != nil {
		t.Fatal(err)
	}

	done, err := backup.Restore(t.Context(), p, made.File)
	if err != nil {
		t.Fatal(err)
	}
	if done.Version != "1.2.3" || done.Secrets || !done.Made.Equal(made.At.Round(0)) || done.Files != made.Files || len(done.Aside) != 1 {
		t.Fatalf("the restore says %+v of %+v", done, made)
	}
	if info, err := os.Stat(recorded); err != nil || !info.ModTime().Equal(old) {
		t.Errorf("a sound is of %v, %v, and was of %v", info.ModTime(), err, old)
	}
	aside := filesIn(t, done.Aside[0])
	now := filesIn(t, p.Config)
	stamp := path.Base(filepath.ToSlash(done.Aside[0]))
	maps.DeleteFunc(now, func(name, _ string) bool { return strings.HasPrefix(name, stamp+"/") })

	want := merged(kept, madeAgain, secrets, map[string]string{
		".env.old": envText, ".env": "ANTHROPIC_API_KEY=secret-new\nWALLFACER_MAX_PARALLEL=7\nMY_PASSWORD=secret-mine\n",
		"worktrees/t1/parser/main.go": "package changed", "spent.json": "$9",
	})
	// These went aside with the folder that they are in.
	delete(want, "data/0123456789abcdef/t1/.tmp-1234567")
	delete(want, "data/running/address")
	delete(want, "calendars/read-google-1.json")
	same(t, "the folder", now, want)

	before := merged(kept, later)
	delete(before, "worktrees/t1/parser/main.go")
	delete(before, "spent.json")
	delete(before, "prompts/title.tmpl")
	before["data/0123456789abcdef/t1/.tmp-1234567"] = "half"
	before["data/running/address"] = "http://localhost:8080"
	before["calendars/read-google-1.json"] = "events"
	same(t, "what is aside", aside, before)
}

// The data and the settings are where the person has told `wallfacer run` to have them.
func TestARestoreIntoSeveralFolders(t *testing.T) {
	made := save(t, aPlace(t), backup.Options{Secrets: true})
	dir := t.TempDir()
	p := backup.Place{Config: filepath.Join(dir, "config"), Data: filepath.Join(dir, "disk"), EnvFile: filepath.Join(dir, "etc", "wallfacer.env")}
	write(t, dir, map[string]string{
		"config/workspaces.json": "old", "config/data/old.json": "not in use", "disk/k/t/task.json": "old",
		"etc/wallfacer.env": "A=old", "etc/other.conf": "of others", "etc/github.secret": "old",
	})
	done, err := backup.Restore(t.Context(), p, made.File)
	if err != nil {
		t.Fatal(err)
	}
	if len(done.Aside) != 3 {
		t.Fatalf("there are %d folders with what was there: %v", len(done.Aside), done.Aside)
	}
	got, want := filesIn(t, dir), map[string]string{
		"config/data/old.json": "not in use", "etc/other.conf": "of others", "etc/wallfacer.env": envText,
	}
	stamp := path.Base(filepath.ToSlash(done.Aside[0]))
	want["config/"+stamp+"/workspaces.json"] = "old"
	want["disk/"+stamp+"/k/t/task.json"] = "old"
	want["etc/"+stamp+"/wallfacer.env"], want["etc/"+stamp+"/github.secret"] = "A=old", "old"
	for name, content := range merged(kept, secrets, map[string]string{".env.old": envText}) {
		if rest, ok := strings.CutPrefix(name, "data/"); ok {
			want["disk/"+rest] = content
		} else if name == "server.json" || strings.HasSuffix(name, ".secret") {
			want["etc/"+name] = content
		} else {
			want["config/"+name] = content
		}
	}
	same(t, "the computer", got, want)

	// And from there it is saved in the same form.
	again := contentsOf(t, save(t, p, backup.Options{Secrets: true}).File)
	delete(again, "wallfacer-backup.json")
	same(t, "a backup of it", again, merged(kept, secrets, map[string]string{".env": envText, ".env.old": envText}))
}

type entry struct {
	name, content string
	mode          fs.FileMode
}

func aZip(t *testing.T, entries ...entry) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "b.zip")
	out, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name}
		header.SetMode(e.mode | 0o600)
		to, err := w.CreateHeader(header)
		if err == nil {
			_, err = to.Write([]byte(e.content))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
	return file
}

// startOf returns where in a backup the content of a file begins.
func startOf(t *testing.T, file, name string) int64 {
	t.Helper()
	archive, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	i := slices.IndexFunc(archive.File, func(f *zip.File) bool { return f.Name == name })
	at, err := archive.File[i].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestWhatIsNotRestored(t *testing.T) {
	about := entry{name: "wallfacer-backup.json", content: `{"format":1,"version":"1"}`}
	whole := save(t, aPlace(t), backup.Options{}).File
	raw, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	from := func(raw []byte) string {
		file := filepath.Join(t.TempDir(), "b.zip")
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	flipped := func(name string) string {
		raw := slices.Clone(raw)
		raw[startOf(t, whole, name)] ^= 0xff
		return from(raw)
	}

	for name, tt := range map[string]struct {
		file string
		want error
	}{
		"a file that is not there": {filepath.Join(t.TempDir(), "none"), fs.ErrNotExist},
		"another file":             {from([]byte("hello")), backup.ErrNoBackup},
		"another zip":              {aZip(t, entry{name: "a.txt", content: "a"}), backup.ErrNoBackup},
		"one that was cut off":     {from(raw[:len(raw)/2]), backup.ErrNoBackup},
		"one that has rotted":      {flipped("workspaces.json"), backup.ErrDamaged},
		"one with rotted settings": {flipped(".env"), backup.ErrDamaged},
		"one of a newer version":   {aZip(t, entry{name: "wallfacer-backup.json", content: `{"format":2,"version":"9.0"}`}), backup.ErrNewer},
		"one without a format":     {aZip(t, entry{name: "wallfacer-backup.json", content: `{}`}), backup.ErrNoBackup},
		"a path out of the folder": {aZip(t, about, entry{name: "../a.json"}), backup.ErrNoBackup},
		"a path from the root":     {aZip(t, about, entry{name: "/etc/a.json"}), backup.ErrNoBackup},
		"a link":                   {aZip(t, about, entry{name: "a", content: "/etc", mode: fs.ModeSymlink}), backup.ErrNoBackup},
		"a name that is there twice": {
			aZip(t, about, entry{name: "workspaces.json"}, entry{name: "workspaces.json"}), fs.ErrExist,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := aPlace(t)
			before := filesIn(t, p.Config)
			if _, err := backup.Restore(t.Context(), p, tt.file); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			same(t, "the folder", filesIn(t, p.Config), before)
		})
	}
}

func TestARestoreWhileAServerUsesTheFolder(t *testing.T) {
	p := aPlace(t)
	made := save(t, p, backup.Options{})
	server, err := folderlock.Use(p.Config)
	if err != nil {
		t.Fatal(err)
	}
	before := filesIn(t, p.Config)
	if _, err := backup.Restore(t.Context(), p, made.File); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("got %v", err)
	}
	same(t, "the folder", filesIn(t, p.Config), before)
	server.Close()
	if _, err := backup.Restore(t.Context(), p, made.File); err != nil {
		t.Errorf("after the server has stopped: %v", err)
	}
}

// The settings are in the folder of the data, which goes aside before they can come.
func TestARestoreThatFailsInBetweenIsUndone(t *testing.T) {
	made := save(t, aPlace(t), backup.Options{})
	p := aPlace(t)
	p.EnvFile = filepath.Join(p.Data, "wallfacer.env")
	write(t, p.Data, map[string]string{"wallfacer.env": envText})
	before := filesIn(t, p.Config)
	if _, err := backup.Restore(t.Context(), p, made.File); err == nil {
		t.Fatal("the test needs a restore that fails when it has moved something")
	}
	same(t, "the folder", filesIn(t, p.Config), before)
	entries, err := os.ReadDir(p.Config)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "before-restore-") && e.Name() != "before-restore-20260101-000000" {
			t.Errorf("%s is left", e.Name())
		}
	}
}

// Someone has unpacked a backup, looked at it and packed it again, with folders.
func TestABackupThatWasPackedByHand(t *testing.T) {
	p := placeIn(filepath.Join(t.TempDir(), "new"))
	_, err := backup.Restore(t.Context(), p, aZip(t,
		entry{name: "data/"}, entry{name: "data/k/"}, entry{name: "data/k/a.json", content: "a"},
		entry{name: "worktrees/t/main.go"}, entry{name: "github.secret", content: "not said to be there"},
		entry{name: "wallfacer-backup.json", content: `{"format":1}`}))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the folder", filesIn(t, p.Config), map[string]string{"data/k/a.json": "a"})
}
