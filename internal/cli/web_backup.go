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
	"time"

	"latere.ai/x/wallfacer/internal/server"
	"latere.ai/x/wallfacer/internal/store/postgres"
)

// runWebBackup implements `wallfacer web backup`.
func runWebBackup(args []string) {
	flags := flag.NewFlagSet("web backup", flag.ExitOnError)
	usage(flags, "[file]", `Save the database in WALLFACER_DATABASE_URL in one file. Without a name it is written
into this folder, with the time in its name. The server can run meanwhile.`)
	_ = flags.Parse(args) // it ends the process
	if flags.NArg() > 1 {
		flags.Usage()
		os.Exit(2)
	}
	if err := untilInterrupted(func(ctx context.Context) error {
		return saveServer(ctx, flags.Arg(0), os.Stdout)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer web backup: %v\n", err)
		os.Exit(1)
	}
}

// runWebRestore implements `wallfacer web restore`.
func runWebRestore(args []string) {
	flags := flag.NewFlagSet("web restore", flag.ExitOnError)
	usage(flags, "<file>", `Write a backup into the database in WALLFACER_DATABASE_URL. It has to be a new one, that
no server has used yet.`)
	_ = flags.Parse(args) // it ends the process
	if flags.NArg() != 1 {
		flags.Usage()
		os.Exit(2)
	}
	if err := untilInterrupted(func(ctx context.Context) error {
		return restoreServer(ctx, flags.Arg(0), os.Stdout)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer web restore: %v\nNothing was changed.\n", err)
		os.Exit(1)
	}
}

func saveServer(ctx context.Context, file string, out io.Writer) error {
	file, err := backupPath(file, server.BackupName(time.Now()))
	if err != nil {
		return err
	}
	made, err := server.SaveBackup(ctx, file, versionName())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, `Saved %d rows of %d tables (%s) in
%s

Names, email addresses, comments and tasks are in it and can be read by whoever has the
file. It opens no account.
`, made.Rows, made.Tables, size(made.Bytes), made.File)
	return err
}

func restoreServer(ctx context.Context, file string, out io.Writer) error {
	done, err := server.RestoreBackup(ctx, file)
	switch {
	case errors.Is(err, postgres.ErrNotEmpty):
		return fmt.Errorf("%w. Make a new database, and restore before a server uses it", err)
	case errors.Is(err, postgres.ErrNewerBackup):
		return fmt.Errorf("%w. Update this one, then restore again", err)
	case err != nil:
		return err
	}
	// An error would say that nothing was changed.
	_, _ = fmt.Fprintf(out, "Restored %d rows of %d tables from the backup of %s.\n", done.Rows, done.Tables, done.Made.Local().Format("2006-01-02 15:04"))
	return nil
}
