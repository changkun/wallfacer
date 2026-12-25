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

// RunWeb implements `wallfacer web`, the server where people meet. console holds
// the built frontend.
func RunWeb(args []string, console fs.FS) {
	flags := flag.NewFlagSet("web", flag.ExitOnError)
	addr := flags.String("addr", ":8080", "listen address")
	_ = flags.Parse(args) // it exits on an error

	if err := server.Run(cmp.Or(os.Getenv("WALLFACERD_ADDR"), *addr), Version, console); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
