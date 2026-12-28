// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
)

// RunBackup implements `wallfacer backup`.
func RunBackup(configDir string, args []string) {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	place := placeFlags(fs, configDir)
	secrets := fs.Bool("with-secrets", false, "add keys, tokens and sign-ins; keep the file like a password then")
	usage(fs, "[flags] [file]", "Save tasks, notes, chats and settings in one file. Without a name it is written into\nthis folder, with the time in its name. Wallfacer can run meanwhile.")
	_ = fs.Parse(args) // it ends the process
	if fs.NArg() > 1 {
		fs.Usage()
		os.Exit(2)
	}
	if err := untilInterrupted(func(ctx context.Context) error {
		return saveBackup(ctx, place(), fs.Arg(0), *secrets, os.Stdout)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer backup: %v\n", err)
		os.Exit(1)
	}
}

// RunRestore implements `wallfacer restore`.
func RunRestore(configDir string, args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	place := placeFlags(fs, configDir)
	usage(fs, "[flags] <file>", "Put a backup in place of the tasks, notes, chats and settings that are there. Those\nare moved aside and not deleted. Stop Wallfacer before.")
	_ = fs.Parse(args) // it ends the process
	if fs.NArg() != 1 {
		fs.Usage()
		os.Exit(2)
	}
	if err := untilInterrupted(func(ctx context.Context) error {
		return restoreBackup(ctx, place(), fs.Arg(0), os.Stdout)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer restore: %v\nNothing was changed.\n", err)
		os.Exit(1)
	}
}

// placeFlags adds the flags with which `wallfacer run` is told where its things are.
func placeFlags(fs *flag.FlagSet, configDir string) func() backup.Place {
	data, env := dataDirFlag(fs, configDir), envFileFlag(fs, configDir)
	return func() backup.Place { return backup.Place{Config: configDir, Data: *data, EnvFile: *env} }
}

func usage(fs *flag.FlagSet, line, about string) {
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: wallfacer %s %s\n\n%s\n", fs.Name(), line, about)
		first := true
		fs.VisitAll(func(*flag.Flag) {
			if first {
				fmt.Fprint(os.Stderr, "\nFlags:\n")
				first = false
			}
		})
		fs.PrintDefaults()
	}
}

// backupPath returns the absolute path of a new backup. It has a name in the folder that is
// given, which is that of the terminal when nothing is.
func backupPath(file, name string) (string, error) {
	file, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(file); err == nil && info.IsDir() {
		file = filepath.Join(file, name)
	}
	return file, nil
}

// untilInterrupted does the work of a command. Its context ends when the person stops
// the command, so that it removes what it has begun.
func untilInterrupted(work func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return work(ctx)
}

// saveBackup saves a place as file, or into it when it is a folder, and says on out what
// is in the backup and what is not.
func saveBackup(ctx context.Context, p backup.Place, file string, secrets bool, out io.Writer) error {
	file, err := backupPath(file, backup.FileName(time.Now(), false))
	if err != nil {
		return err
	}
	if err := edge.Convert(ctx, p, defaultAddr()); err != nil {
		return err
	}
	o := backup.Options{Version: versionName(), Secrets: secrets}
	if secrets {
		if o.SecretNames, err = edge.SecretNames(p.EnvFile, p.Config, p.Data); err != nil {
			return err
		}
	}
	made, err := backup.Write(ctx, p, file, o)
	if err != nil {
		return err
	}
	var say strings.Builder
	fmt.Fprintf(&say, "Saved %s (%s) in\n%s\n\nNot in it:\n", filesOf(made.Files), size(made.Bytes), made.File)
	if !secrets {
		say.WriteString("- keys, tokens and sign-ins; --with-secrets adds them\n")
	}
	say.WriteString("- your repositories, and the changes of tasks that have not landed\n")
	if secrets {
		say.WriteString("\nYour keys, tokens and sign-ins are in it. Keep it like a password.\n")
	}
	_, err = io.WriteString(out, say.String())
	return err
}

// restoreBackup puts a backup in its place, and says on out where the state from before
// is.
func restoreBackup(ctx context.Context, p backup.Place, file string, out io.Writer) error {
	done, err := backup.Restored{}, folderlock.ErrInUse
	if !edge.IsServed(ctx, p, defaultAddr()) {
		done, err = backup.Restore(ctx, p, file)
	}
	switch {
	case errors.Is(err, folderlock.ErrInUse):
		return fmt.Errorf("Wallfacer uses %s. Stop it, then restore again", p.Config) //nolint:staticcheck // it begins with a name
	case errors.Is(err, backup.ErrNewer):
		return fmt.Errorf("%w. Update this one, then restore again", err)
	case err != nil:
		return err
	}
	var say strings.Builder
	fmt.Fprintf(&say, "Restored %s from the backup of %s.\n", filesOf(done.Files), done.Made.Local().Format("2006-01-02 15:04"))
	for _, aside := range done.Aside {
		fmt.Fprintf(&say, "What was there before is in %s. Delete it when you need it no more.\n", aside)
	}
	switch {
	case done.Secrets:
	case len(done.Aside) == 0:
		say.WriteString("Keys and sign-ins are not in the backup. Enter them again in the settings.\n")
	default:
		say.WriteString("Keys and sign-ins are not in the backup. Those of this computer stay as they were.\n")
	}
	_, _ = io.WriteString(out, say.String()) // an error would say that nothing was changed
	return nil
}

func filesOf(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

// size returns a number of bytes as a person reads it.
func size(bytes int64) string {
	if bytes < 1e6 {
		return fmt.Sprintf("%.0f KB", max(1, float64(bytes)/1e3))
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/1e6)
}
