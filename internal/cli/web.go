// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"flag"
	"io/fs"
	"log/slog"
	"os"

	"latere.ai/x/wallfacer/internal/server"
)

// RunWeb implements `wallfacer web`, the server where people meet, and the commands for
// what it keeps. console holds the built frontend.
func RunWeb(args []string, console fs.FS) {
	if len(args) > 0 {
		switch args[0] {
		case "backup":
			runWebBackup(args[1:])
			return
		case "restore":
			runWebRestore(args[1:])
			return
		}
	}
	flags := flag.NewFlagSet("web", flag.ExitOnError)
	addr := flags.String("addr", ":8080", "listen address")
	usage(flags, "[flags]", `Start a server where people sign in and share boards and comments on specs.

Other commands:
  wallfacer web backup [file]     save the database of the server in one file
  wallfacer web restore <file>    write such a file into an empty database`)
	_ = flags.Parse(args) // it exits on an error
	if flags.NArg() > 0 {
		flags.Usage()
		os.Exit(2)
	}

	if err := server.Run(cmp.Or(os.Getenv("WALLFACERD_ADDR"), *addr), Version, console); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
