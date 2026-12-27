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

	"latere.ai/x/wallfacer/internal/awake"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
)

// warnWithoutAccount warns when no agent can work yet. The console says how to change that.
func warnWithoutAccount(envFile string) {
	settings, _ := envconfig.Parse(envFile) // one that cannot be read is reported by the start
	if _, err := settings.Computer().For(harness.Choice{}, harness.Need{Works: true, Turns: true}); err != nil {
		logger.Main.Warn("no agent can work yet", "reason", err)
	}
}

// RunServer implements the `wallfacer run` subcommand.
// vueDist and docsFS are the embedded filesystems containing the Vue SPA
// dist (frontend/dist) and docs/ directory tree respectively.
func RunServer(configDir string, args []string, vueDist, docsFS fs.FS) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)

	logFormat := fs.String("log-format", cmp.Or(os.Getenv("LOG_FORMAT"), "text"), `log output format: "text" or "json"`)
	addr := fs.String("addr", cmp.Or(os.Getenv("ADDR"), ":8080"), "listen address")
	dataDir := dataDirFlag(fs, configDir)
	envFile := envFileFlag(fs, configDir)
	noBrowser := fs.Bool("no-browser", false, "do not open browser on start")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: wallfacer run [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Start the task board server and open the web UI.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)

	warnWithoutAccount(*envFile)

	startedIn, _ := os.Getwd() // without it no folder is proposed on the first page
	sc, err := edge.Start(configDir, edge.ServerConfig{
		LogFormat: *logFormat,
		Addr:      *addr,
		DataDir:   *dataDir,
		EnvFile:   *envFile,
		Version:   Version,
		Awake:     awake.NewKeeper(awake.System),
		StartedIn: startedIn,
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
