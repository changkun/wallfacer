// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package homefolder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/running"
)

// patience is how long a start waits for a folder that somebody has. Another start that moves it is
// done before, and a server keeps it.
const (
	patience = 2 * time.Second
	interval = 50 * time.Millisecond
)

var (
	errTaken = errors.New("something else is in the way")
	errHeld  = errors.New("another Wallfacer uses it")
)

// A Move is what [Settle] asks before it moves a folder.
type Move struct {
	// IsServed reports whether a server works with the folder that holds no lock on it, as those
	// up to version 0.8.
	IsServed func(dir string) bool
	// Before is called when nobody else uses the folder, to end what may still work in it.
	Before func(dir string)
}

// Settle returns the folder for a server that starts, and moves an earlier one there before. When
// that is not possible, the earlier folder stays and is used as it is: nothing is copied, put
// together or deleted.
func Settle(home string, m Move) string {
	now, was := filepath.Join(home, name), filepath.Join(home, former)
	for end := time.Now().Add(patience); ; time.Sleep(interval) {
		dir := In(home)
		if dir == now {
			keepLink(now, was)
			return now
		}
		err := m.move(was, now)
		if err == nil {
			logger.Main.Info("everything of Wallfacer is in another folder now, and the earlier path leads there", "folder", now, "before", was)
			return now
		}
		if errors.Is(err, errHeld) && time.Now().Before(end) {
			continue
		}
		logger.Main.Info("the folder of Wallfacer stays where it is", "folder", was, "reason", err)
		return was
	}
}

// move renames a folder and leaves a link in its place, or does neither.
func (m Move) move(was, now string) error {
	if !isEmpty(now) && !IsUsed(now) {
		return fmt.Errorf("%w: %s", errTaken, now)
	}
	unlock, err := alone(was)
	if err != nil {
		return err
	}
	defer unlock()
	if IsUsed(now) {
		return errHeld // another start has moved it before this one had the locks
	}
	if m.IsServed(was) {
		return errors.New("a Wallfacer of an earlier version uses it")
	}
	if err := tryLink(was); err != nil {
		return fmt.Errorf("a link cannot be made: %w", err)
	}
	m.Before(was)
	record := filepath.Join(was, MovedFile)
	if err := wholefile.WriteJSONSync(record, moved{From: was}, 0o644); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		unlock() // it moves no folder with an open file in it, which also keeps those of others in place
	}
	err = makeRoom(now)
	if err == nil {
		err = os.Rename(was, now)
	}
	switch {
	case err != nil && IsUsed(now):
		return errHeld // by a start that had the locks after this one
	case err != nil:
		return errors.Join(err, os.Remove(record))
	}
	if err := link(was); err != nil {
		if back := os.Rename(now, was); back != nil { // the next start makes the link
			logger.Main.Warn("what knows the folder of Wallfacer by its earlier path does not find it", "folder", now, "before", was, "error", errors.Join(err, back))
			return nil
		}
		return errors.Join(err, os.Remove(record))
	}
	return nil
}

// tryLink makes a link beside a folder that leads to it, and removes it again. Windows allows
// that only to some.
func tryLink(dir string) error {
	at := dir + ".link"
	if info, err := os.Lstat(at); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		if err := os.Remove(at); err != nil { // of a start that was cut off
			return err
		}
	}
	if err := os.Symlink(filepath.Base(dir), at); err != nil {
		return err
	}
	return os.Remove(at)
}

// alone takes the locks of a folder and of the tasks in it, which a server has from its start to
// its end. They can be let go of twice.
func alone(dir string) (unlock func(), err error) {
	folder, err := folderlock.Replace(dir)
	if err != nil {
		return nil, whyNot(err)
	}
	tasks, err := running.Alone(filepath.Join(dir, "data"))
	if err != nil {
		folder.Close()
		return nil, whyNot(err)
	}
	return sync.OnceFunc(func() {
		tasks.Close()
		folder.Close()
	}), nil
}

// whyNot says why a lock was not to be had. Without locks, as on some network disks, nobody knows
// who uses a folder.
func whyNot(err error) error {
	if errors.Is(err, folderlock.ErrInUse) || errors.Is(err, fs.ErrNotExist) { // or it was moved since it was looked for
		return errHeld
	}
	return err
}
