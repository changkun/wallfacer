// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/backupfile"
)

// names returns what is in a folder.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}

func stateOf(t *testing.T, k *backup.Keeper) backup.Settings {
	t.Helper()
	s, _, err := k.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// aKeeper runs in a bubble of synctest from the beginning of a day, and writes into a
// folder of its own.
func aKeeper(t *testing.T, p backup.Place) (k *backup.Keeper, folder string, told *[]backup.Fault) {
	t.Helper()
	year, month, day := time.Now().Date()
	time.Sleep(time.Until(time.Date(year, month, day+1, 0, 0, 0, 0, time.Local)))
	told, folder = new([]backup.Fault), t.TempDir()
	k = backup.NewKeeper(p, "1", func(_ context.Context, f backup.Fault) { *told = append(*told, f) })
	if err := k.Choose(folder); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		k.Run(ctx)
		close(done)
	}()
	synctest.Wait() // until it looks again in a minute, a test can prepare something
	t.Cleanup(func() {
		stop()
		<-done
	})
	return k, folder, told
}

func TestOneBackupADayOfWhichSevenStay(t *testing.T) {
	p := aPlace(t)
	synctest.Test(t, func(t *testing.T) {
		k, folder, told := aKeeper(t, p)
		others := []string{
			filepath.Base(backup.FileName(time.Now(), false)), "wallfacer-other-daily-2020-01-01-000000.zip", "holiday.zip",
			strings.Replace(backup.FileName(time.Now(), true), ".zip", "-mine.zip", 1),
		}
		for _, name := range others {
			write(t, folder, map[string]string{name: "x"})
		}
		time.Sleep(48 * time.Hour)
		if got := names(t, folder); len(got) != len(others) {
			t.Fatalf("there is a backup that nobody wanted: %v", got)
		}
		// Two were not finished: one by a crash long ago, one is being written.
		crashed, written := "."+backup.FileName(time.Now(), true)+".1.part", "."+backup.FileName(time.Now(), true)+".2.part"
		write(t, folder, map[string]string{crashed: "x", written: "x"})
		long, now := time.Now().Add(-25*time.Hour), time.Now().Add(21*24*time.Hour)
		if err := errors.Join(os.Chtimes(filepath.Join(folder, crashed), long, long), os.Chtimes(filepath.Join(folder, written), now, now)); err != nil {
			t.Fatal(err)
		}
		others = append(others, written)

		if err := k.SetDaily(true); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if got := names(t, folder); len(got) != len(others)+1 {
			t.Fatalf("on the first day there are %v", got)
		}
		first := stateOf(t, k)
		if first.Last == nil || !strings.Contains(first.Last.File, "-daily-") || first.Last.Bytes == 0 || first.Fault != "" {
			t.Errorf("after the first the settings are %+v", first)
		}
		// One of the program under its earlier name is among those that go.
		write(t, folder, map[string]string{strings.Replace(backup.FileName(time.Now(), true), "neutron-", "wallfacer-", 1): "x"})
		time.Sleep(20 * 24 * time.Hour)
		synctest.Wait()
		got := slices.DeleteFunc(names(t, folder), func(name string) bool { return slices.Contains(others, name) })
		if len(got) != 7 {
			t.Errorf("after three weeks there are %v", got)
		}
		if last := stateOf(t, k).Last.File; !slices.Contains(got, filepath.Base(last)) || !strings.Contains(last, time.Now().Format(time.DateOnly)) {
			t.Errorf("the last is %s of %v", last, got)
		}
		if all := names(t, folder); len(all) != 7+len(others) {
			t.Errorf("a file of others is gone: %v", all)
		}
		if len(*told) != 0 {
			t.Errorf("the person is told %v", *told)
		}
	})
}

// Whoever starts the server twice a day gets one backup that day.
func TestADayHasItsBackupAfterARestartToo(t *testing.T) {
	p := aPlace(t)
	synctest.Test(t, func(t *testing.T) {
		k, folder, _ := aKeeper(t, p)
		if err := k.SetDaily(true); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		ctx, stop := context.WithCancel(t.Context())
		go backup.NewKeeper(p, "1", nil).Run(ctx)
		time.Sleep(time.Hour)
		stop()
		synctest.Wait()
		if got := names(t, folder); len(got) != 1 {
			t.Errorf("there are %v", got)
		}
	})
}

func TestADailyBackupThatFailsIsToldOnceADay(t *testing.T) {
	p := aPlace(t)
	synctest.Test(t, func(t *testing.T) {
		k, folder, told := aKeeper(t, p)
		if err := k.SetDaily(true); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(folder); err != nil { // the disk is not connected
			t.Fatal(err)
		}
		time.Sleep(23 * time.Hour)
		synctest.Wait()
		if want := []backup.Fault{backup.Gone}; !slices.Equal(*told, want) {
			t.Errorf("on the first day the person is told %v, want %v", *told, want)
		}
		if s := stateOf(t, k); s.Fault != backup.Gone || time.Since(s.FailedAt) > 61*time.Minute || s.Last != nil {
			t.Errorf("the settings are %+v", s)
		}
		time.Sleep(23 * time.Hour) // the next day begins two hours later
		synctest.Wait()
		if len(*told) != 2 {
			t.Errorf("on the second day they are told %v", *told)
		}
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		time.Sleep(61 * time.Minute)
		synctest.Wait()
		if s := stateOf(t, k); s.Fault != "" || s.Last == nil || len(names(t, folder)) != 1 {
			t.Errorf("when the disk is back the settings are %+v, and there are %v", s, names(t, folder))
		}
	})
}

func TestWhatAFaultIsAbout(t *testing.T) {
	full := syscall.ENOSPC
	if runtime.GOOS == "windows" {
		full = syscall.Errno(112) // ERROR_DISK_FULL
	}
	for _, tt := range []struct {
		err  error
		want backup.Fault
	}{
		{backupfile.ErrNoFolder, backup.Gone}, {backupfile.ErrNoRight, backup.Denied},
		{&fs.PathError{Op: "write", Path: "b.zip", Err: full}, backup.Full}, {errors.New("something else"), backup.Failed},
	} {
		if got := backup.FaultOf(fmt.Errorf("write b.zip: %w", tt.err)); got != tt.want {
			t.Errorf("%v is %q, want %q", tt.err, got, tt.want)
		}
	}
}

// Without its settings nobody knows where a backup goes.
func TestSettingsThatCannotBeRead(t *testing.T) {
	p := aPlace(t)
	write(t, p.Config, map[string]string{"backup.json": "{"})
	synctest.Test(t, func(t *testing.T) {
		k := backup.NewKeeper(p, "1", func(context.Context, backup.Fault) { t.Error("the person is told of a daily backup") })
		ctx, stop := context.WithCancel(t.Context())
		go k.Run(ctx)
		if k.Ask() == nil || k.SetDaily(true) == nil {
			t.Error("a backup is promised")
		}
		time.Sleep(time.Hour)
		stop()
		synctest.Wait()
		if s, making, err := k.State(); err == nil || making {
			t.Errorf("the settings are %+v, being made: %v", s, making)
		}
	})
	same(t, "the settings", map[string]string{"backup.json": filesIn(t, p.Config)["backup.json"]}, map[string]string{"backup.json": "{"})
}

func TestABackupThatThePersonAsksFor(t *testing.T) {
	p := aPlace(t)
	synctest.Test(t, func(t *testing.T) {
		k, folder, told := aKeeper(t, p)
		for range 2 { // The second press is about the same one.
			if err := k.Ask(); err != nil {
				t.Fatal(err)
			}
		}
		synctest.Wait()
		s, making, err := k.State()
		if err != nil || making || s.Last == nil || s.Fault != "" || s.Day != "" {
			t.Errorf("after it the settings are %+v (being made: %v), %v", s, making, err)
		}
		if got := names(t, folder); len(got) != 1 || strings.Contains(got[0], "daily") {
			t.Errorf("there are %v", got)
		}
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
		if err := k.Ask(); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if now := stateOf(t, k); now.Fault != backup.Gone || now.Last == nil || *now.Last != *s.Last || len(*told) != 0 {
			t.Errorf("after one that failed the settings are %+v, and the person is told %v", now, *told)
		}
	})
}

func TestFoldersForBackups(t *testing.T) {
	p := aPlace(t)
	k := backup.NewKeeper(p, "1", nil)
	if err := k.SetDaily(true); !errors.Is(err, backup.ErrNotChosen) {
		t.Errorf("daily backups into no folder: %v", err)
	}
	if err := k.Ask(); !errors.Is(err, backup.ErrNotChosen) {
		t.Errorf("a backup into no folder: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	write(t, filepath.Dir(file), map[string]string{"file": "x"})
	folders := map[string]error{
		filepath.Join(t.TempDir(), "none"): backupfile.ErrNoFolder,
		file:                               backupfile.ErrNoFolder,
		"relative":                         backupfile.ErrNoFolder,
		p.Config:                           backup.ErrInside,
		filepath.Join(p.Config, "prompts"): backup.ErrInside,
	}
	if locked := t.TempDir(); runtime.GOOS != "windows" && os.Geteuid() != 0 {
		if err := os.Chmod(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		folders[locked] = backupfile.ErrNoRight
	}
	for folder, want := range folders {
		if err := k.Choose(folder); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", folder, err, want)
		}
	}
	if s := stateOf(t, k); s.Folder != "" {
		t.Errorf("%s was chosen", s.Folder)
	}
	good := t.TempDir()
	if err := k.Choose(good); err != nil || stateOf(t, k).Folder != good || len(names(t, good)) != 0 {
		t.Errorf("a good folder: %v, %+v, %v", err, stateOf(t, k), names(t, good))
	}
}
