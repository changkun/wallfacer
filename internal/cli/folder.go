// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/running"
)

// usualFolders returns the places of the folder that a command uses when it is told no other.
func usualFolders() product.Folders {
	f, err := product.UsualFolders()
	if err != nil {
		logger.Fatal("home dir", "error", err)
	}
	return f
}

// hasChosen reports whether a person has named the folder for a command, whose flags were read.
func hasChosen(command *flag.FlagSet) bool {
	return command.Lookup("home").Value.String() != "" || os.Getenv("NEUTRON_HOME") != ""
}

// refuseTaken is for the commands that would write among the files of another program.
func refuseTaken(command *flag.FlagSet) error {
	if f := usualFolders(); !hasChosen(command) && f.InUse() == f.Now && f.IsTaken() {
		return fmt.Errorf("%s belongs to another program; name a folder for Neutron with -home", f.Now)
	}
	return nil
}

// settleFolder gives the folder of an earlier version its present name before anything in it is
// read. Nothing depends on the name, so a folder that cannot be renamed is used as it is, and
// the next start tries again.
func settleFolder(command *flag.FlagSet, at backup.Place, addr string) {
	if hasChosen(command) {
		return
	}
	f := usualFolders()
	if at.Config == f.Old {
		switch err := move(f, at, addr); {
		case err != nil:
			logger.Main.Warn("the folder of Neutron keeps its old name for now", "folder", f.Old, "reason", err)
		default:
			logger.Main.Info("the folder of Neutron has a new name", "folder", f.Now, "before", f.Old)
		}
		return
	}
	if beside := f.Beside(); beside != "" {
		logger.Main.Warn("there is another folder of Neutron, which is not used", "folder", beside, "to open it", "neutron run -home "+beside)
	}
	if err := f.DropNote(); err != nil {
		logger.Main.Warn("a file that is of no use any more is still there", "file", f.Old, "error", err)
	}
}

// patience is how long a start waits for another one that is about to rename the folder.
const patience = time.Second

func move(f product.Folders, at backup.Place, addr string) error {
	if f.IsTaken() {
		return fmt.Errorf("%s belongs to another program", f.Now)
	}
	for end := time.Now().Add(patience); ; time.Sleep(20 * time.Millisecond) {
		err := rename(f, at, addr)
		if err == nil || f.InUse() == f.Now {
			return nil
		}
		if !errors.Is(err, folderlock.ErrInUse) || time.Now().After(end) {
			return err
		}
	}
}

func rename(f product.Folders, at backup.Place, addr string) error {
	// Another server can use the tasks alone, with a folder of its own for the rest.
	var locks []*folderlock.Lock
	letGo := func() {
		for _, lock := range locks {
			lock.Close()
		}
	}
	defer letGo()
	for _, dir := range []string{f.Old, filepath.Join(f.Old, "data", running.Name)} {
		lock, err := folderlock.Replace(dir)
		if errors.Is(err, folderlock.ErrInUse) {
			return err
		}
		locks = append(locks, lock) // nil on a disk without locks, which is no reason not to go on
	}
	if edge.IsServed(context.Background(), at, addr) {
		return folderlock.ErrInUse
	}
	if runtime.GOOS == "windows" { // where a folder with an open file cannot be renamed
		letGo()
	}
	// An empty one is in the way. A link to one is of the person, and stays.
	if info, err := os.Lstat(f.Now); err == nil && info.IsDir() {
		if err := os.Remove(f.Now); err != nil {
			return err
		}
	}
	if err := os.Rename(f.Old, f.Now); err != nil {
		return err
	}
	if err := f.LeaveNote(); err != nil {
		logger.Main.Warn("an earlier version would begin with an empty board", "error", err)
	}
	return nil
}
