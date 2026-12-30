// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"embed"
	"fmt"
	"os"

	"latere.ai/x/wallfacer/internal/builtin"
	"latere.ai/x/wallfacer/internal/cli"
	"latere.ai/x/wallfacer/internal/harness"
)

//go:embed all:frontend/dist
var vueDist embed.FS // vueDist holds the built console.

//go:embed docs
var docsFiles embed.FS // docsFiles holds the user-facing documentation served at /docs.

func main() {
	// Wallfacer starts itself as an agent, see package builtin. Nobody else types this.
	if len(os.Args) == 2 && os.Args[1] == harness.BuiltInCommand {
		os.Exit(builtin.Main(context.Background(), os.Stdin, os.Stdout, os.Stderr, os.Environ()))
	}
	if at, err := os.Executable(); err == nil { // without it only that agent is missing
		harness.IAm(at)
	}
	configDir := cli.ConfigDir()

	// Determine the subcommand. When no arguments are given, print usage.
	if len(os.Args) < 2 {
		cli.PrintUsage()
		os.Exit(1)
	}
	subcmd := os.Args[1]
	// Remaining args after the subcommand.
	var args []string
	if len(os.Args) > 2 {
		args = os.Args[2:]
	}

	// Dispatch to the appropriate CLI subcommand. "doctor" and "env" are
	// aliases that both run the prerequisite/config check.
	switch subcmd {
	case "doctor", "env":
		cli.RunDoctor(configDir, args)
	case "run":
		cli.RunServer(configDir, args, vueDist, docsFiles)
	case "status":
		cli.RunStatus(configDir, args)
	case "spec":
		cli.RunSpec(configDir, args)
	case "backup":
		cli.RunBackup(configDir, args)
	case "restore":
		cli.RunRestore(configDir, args)
	case "auth":
		cli.RunAuth(configDir, args)
	case "web":
		cli.RunWeb(args, vueDist)
	case "-help", "--help", "-h":
		cli.PrintUsage()
	default:
		fmt.Fprintf(os.Stderr, "wallfacer: unknown command %q\n\n", os.Args[1])
		cli.PrintUsage()
		os.Exit(1)
	}
}
