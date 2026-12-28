// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

// Version is set at build time via -ldflags (e.g. -X cli.Version=1.2.3).
// It is empty in a development build.
var Version = ""

// versionName is the version as a person reads it.
func versionName() string { return cmp.Or(Version, "dev") }

// defaultAddr is where `wallfacer run` listens unless it is told another address.
func defaultAddr() string { return cmp.Or(os.Getenv("ADDR"), ":8080") }

// PrintUsage writes the CLI help text to stderr.
func PrintUsage() {
	fmt.Fprintf(os.Stderr, "wallfacer %s\n\n", versionName())
	fmt.Fprintf(os.Stderr, "Usage: wallfacer <command> [arguments]\n\n")
	fmt.Fprintf(os.Stderr, "Commands:\n")
	fmt.Fprintf(os.Stderr, "  run          start the task board server\n")
	fmt.Fprintf(os.Stderr, "  status       print running board state to terminal\n")
	fmt.Fprintf(os.Stderr, "  spec         spec document tools (new, validate)\n")
	fmt.Fprintf(os.Stderr, "  auth         connect to a server or sign in at latere.ai (login, logout, whoami)\n")
	fmt.Fprintf(os.Stderr, "  web          start a server where people sign in and share comments on specs\n")
	fmt.Fprintf(os.Stderr, "  backup       save tasks, notes, chats and settings in one file\n")
	fmt.Fprintf(os.Stderr, "  restore      put a backup in place of what is there\n")
	fmt.Fprintf(os.Stderr, "  doctor       check prerequisites and configuration\n")
	fmt.Fprintf(os.Stderr, "\nRun 'wallfacer <command> -help' for more information on a command.\n")
}

// isWSL reports whether the process is running inside Windows Subsystem for Linux.
func isWSL() bool {
	return os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != ""
}

// openBrowser launches the platform's default browser with the given URL and
// returns once the launcher exits. Under WSL, it delegates to cmd.exe so the
// Windows host browser opens. The launcher (open, xdg-open, start) hands the
// URL to the browser and exits; waiting for it reaps the process and reports
// a missing or failing launcher. On a platform with no launcher it does
// nothing and returns nil. Cancelling ctx stops a launcher that has not exited.
func openBrowser(ctx context.Context, url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", url)
	case "windows":
		cmd = exec.CommandContext(ctx, "cmd", "/c", "start", url)
	case "linux":
		if isWSL() {
			cmd = exec.CommandContext(ctx, "cmd.exe", "/c", "start", url)
		} else {
			cmd = exec.CommandContext(ctx, "xdg-open", url)
		}
	default:
		return nil
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("open browser with %s: %w", cmd.Path, err)
	}
	return nil
}
