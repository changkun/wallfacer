// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"latere.ai/x/wallfacer/internal/awake"
	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/running"
)

// warnWithoutAccount warns when no agent can work yet. The console says how to change that.
func warnWithoutAccount(at backup.Place) {
	settings, _ := envconfig.Parse(at.EnvFile) // one that cannot be read is reported by the start
	computer := settings.Computer()
	computer.Hosted = edge.Hosted(at.Config, at.EnvFile)
	if _, err := computer.For(harness.Choice{}, harness.Need{Works: true}); err != nil {
		logger.Main.Warn("no agent can work yet", "reason", err)
	}
}

// RunServer implements the `wallfacer run` subcommand.
// vueDist and docsFS are the embedded filesystems containing the Vue SPA
// dist (frontend/dist) and docs/ directory tree respectively.
func RunServer(configDir string, args []string, vueDist, docsFS fs.FS) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)

	logFormat := fs.String("log-format", cmp.Or(os.Getenv("LOG_FORMAT"), "text"), `log output format: "text" or "json"`)
	logLevel := fs.String("log-level", cmp.Or(os.Getenv("LOG_LEVEL"), "info"), `least that is logged: "debug" (with every request), "info", "warn" or "error"`)
	addr := fs.String("addr", defaultAddr(), "listen address")
	place := placeFlags(fs)
	noBrowser := fs.Bool("no-browser", false, "do not open browser on start")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: wallfacer run [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Start the task board server and open the web UI.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fs.PrintDefaults()
	}
	_ = fs.Parse(args)
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		logger.Fatal("-log-level is not debug, info, warn or error", "error", err)
	}

	isNamed := os.Getenv("WALLFACER_HOME") != "" || fs.Lookup("home").Value.String() != ""
	if !isNamed && configDir == usualConfigDir() { // one that was named stays where it is
		configDir = settledConfigDir(context.Background(), *addr, place)
	}
	at := place(configDir)
	warnWithoutAccount(at)
	// Started from a hook or an alias of git, every git and every agent would work in the
	// repository of that one.
	if err := gitrun.LeaveOuter(); err != nil {
		logger.Fatal("forget the repository of the git that started this", "error", err)
	}

	startedIn, _ := os.Getwd()    // without it no folder is proposed on the first page
	program, _ := os.Executable() // without it the console names no command that updates it
	sc, err := edge.Start(at.Config, edge.ServerConfig{
		LogFormat: *logFormat,
		LogLevel:  level,
		Addr:      *addr,
		DataDir:   at.Data,
		EnvFile:   at.EnvFile,
		Version:   Version,
		Awake:     awake.NewKeeper(awake.System),
		Newer:     newer.NewLooker(newer.Releases, Version, program),
		StartedIn: startedIn,
		Commands:  startedWith(os.Args[0], fs, configDir, at),
	}, vueDist, docsFS)
	if there, ok := errors.AsType[*running.Elsewhere](err); ok {
		logger.Main.Info(there.Error() + "; to run a second one beside it, give it a folder of its own with -home")
		if !*noBrowser {
			showBoard(context.Background(), there.URL)
		}
		return
	}
	if errors.Is(err, migrate.ErrInUse) {
		err = fmt.Errorf("%w; or start this one with a folder of its own, with -home", err)
	}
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
