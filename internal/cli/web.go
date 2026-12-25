// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"flag"
	"log/slog"
	"os"

	"latere.ai/x/wallfacer/internal/server"
)

// RunWeb implements `wallfacer web`, the server that passes comments on specs
// between people.
func RunWeb(args []string) {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	_ = fs.Parse(args)

	if err := server.Run(cmp.Or(os.Getenv("WALLFACERD_ADDR"), *addr), Version); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
