// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"flag"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/logger"
)

// ConfigDir returns the folder in which everything of Wallfacer is, unless a command is told
// another one.
func ConfigDir() string {
	if named := os.Getenv("WALLFACER_HOME"); named != "" {
		return whole(named)
	}
	return usualConfigDir()
}

// usualConfigDir returns the folder of a Wallfacer that is told no other one. Until a server has
// moved it, that can be the one of an earlier version.
func usualConfigDir() string { return homefolder.In(homeDir()) }

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		logger.Fatal("home dir", "error", err)
	}
	return home
}

// settledConfigDir is usualConfigDir for a server that will listen on addr, with everything at the
// place that its flags make of a folder. It moves the folder of an earlier version to its present
// place, unless another server works with it.
func settledConfigDir(ctx context.Context, addr string, place func(configDir string) backup.Place) string {
	return homefolder.Settle(homeDir(), homefolder.Move{
		IsServed: func(dir string) bool { return edge.IsServed(ctx, place(dir), addr) },
		Before:   edge.EndLeftAgents,
	})
}

// whole returns path as one that means the same in every folder: agents work in others.
func whole(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		logger.Fatal("find the folder of Wallfacer", "error", err)
	}
	return abs
}

// placeFlags adds the flags that say where the things of a Wallfacer are, and returns what
// they say, which is known once they were read. Without them it is the folder that it is given.
func placeFlags(fs *flag.FlagSet) func(configDir string) backup.Place {
	home := homeFlag(fs)
	data := fs.String("data", "", "folder of the tasks and notes only, or DATA_DIR (default: data in the `folder` of -home)")
	env := envFileFlag(fs)
	return func(configDir string) backup.Place { return placeOf(configDir, *home, *data, *env) }
}

func homeFlag(fs *flag.FlagSet) *string {
	return fs.String("home", "", "`folder` for everything that Wallfacer keeps, or WALLFACER_HOME (default ~/.latere)")
}

func envFileFlag(fs *flag.FlagSet) *string {
	return fs.String("env-file", "", "`file` with the settings and keys, or ENV_FILE (default: .env in the folder of -home)")
}

// placeOf returns the place that the flags name; one that was not given is empty. A folder
// for everything that was typed counts more than a variable that names a part.
func placeOf(configDir, home, data, env string) backup.Place {
	if home != "" {
		configDir = whole(home)
	} else {
		data, env = cmp.Or(data, os.Getenv("DATA_DIR")), cmp.Or(env, os.Getenv("ENV_FILE"))
	}
	return placeIn(configDir, data, env)
}

// placeIn returns the place in a folder; a part that is named is elsewhere.
func placeIn(configDir, data, env string) backup.Place {
	return backup.Place{
		Config:  configDir,
		Data:    cmp.Or(data, filepath.Join(configDir, "data")),
		EnvFile: cmp.Or(env, filepath.Join(configDir, ".env")),
	}
}
