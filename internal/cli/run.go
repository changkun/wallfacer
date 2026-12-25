// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/logger"
)

// requireClaudeOrExit fails fast when the claude CLI cannot be resolved, so
// the user-facing `run`/`desktop` commands surface an actionable message at
// startup instead of on the first task. The runner itself is built
// best-effort (see runner.NewRunner) so it stays usable for tests and
// env-config probing; this gate lives only at the command boundary.
func requireClaudeOrExit(envFile string) {
	explicit := ""
	if parsed, err := envconfig.Parse(envFile); err == nil {
		explicit = parsed.HostClaudeBinary
	}
	if err := executor.RequireClaude(explicit); err != nil {
		logger.Fatal("host sandbox backend", "error", err)
	}
}

// RunServer implements the `wallfacer run` subcommand.
// vueDist and docsFS are the embedded filesystems containing the Vue SPA
// dist (frontend/dist) and docs/ directory tree respectively.
func RunServer(configDir string, args []string, vueDist, docsFS fs.FS) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)

	logFormat := fs.String("log-format", cmp.Or(os.Getenv("LOG_FORMAT"), "text"), `log output format: "text" or "json"`)
	addr := fs.String("addr", cmp.Or(os.Getenv("ADDR"), ":8080"), "listen address")
	dataDir := fs.String("data", cmp.Or(os.Getenv("DATA_DIR"), filepath.Join(configDir, "data")), "data directory")
	envFile := fs.String("env-file", cmp.Or(os.Getenv("ENV_FILE"), filepath.Join(configDir, ".env")), "env file with credentials and runtime settings")
	noBrowser := fs.Bool("no-browser", false, "do not open browser on start")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: wallfacer run [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Start the task board server and open the web UI.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	requireClaudeOrExit(*envFile)

	sc, err := edge.Start(configDir, edge.ServerConfig{
		LogFormat: *logFormat,
		Addr:      *addr,
		DataDir:   *dataDir,
		EnvFile:   *envFile,
		Version:   Version,
	}, vueDist, docsFS)
	if err != nil {
		logger.Fatal(err.Error())
	}
	defer sc.Stop()

	if !*noBrowser {
		go showBoard(sc.Ctx, sc.URL)
	}

	if err := sc.Serve(); err != nil {
		logger.Fatal("server", "error", err)
	}
}

func showBoard(ctx context.Context, url string) {
	if err := openBrowser(ctx, url); err != nil {
		logger.Main.Warn("open browser failed; open the address manually", "url", url, "error", err)
	}
}
