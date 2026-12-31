// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"path"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/running"
)

// A Place is where Wallfacer keeps its things on this computer.
type Place struct {
	Config  string // the folder, as in ~/.latere
	Data    string // the tasks and notes: data in that folder, unless the person moved them
	EnvFile string // the settings: .env in that folder, unless the person moved them
}

const (
	dataName     = "data"
	settingsName = ".env"
	serverName   = "server.json" // whom the computer is to a server; its token is a secret
	secretEnding = ".secret"

	// SessionsName is the folder with the conversations of the agent that is a part of
	// Wallfacer.
	SessionsName = "topos"

	asidePrefix  = "before-restore-"
	unpackPrefix = "restoring-"

	// MigrationPrefix begins the name of the folder with the files that package migrate has
	// replaced.
	MigrationPrefix = "before-migration-"
)

// leftOut reports whether a file or folder of the folder stays out of a backup, by its
// name in one. What is not named here is in it, so that a file which a later version adds
// is not lost because nobody thought of it.
func leftOut(name string, secrets bool) bool {
	base := path.Base(name)
	switch {
	case strings.HasPrefix(base, ".tmp-"), // atomicfile is writing it
		strings.HasPrefix(base, asidePrefix), strings.HasPrefix(base, unpackPrefix), strings.HasPrefix(base, MigrationPrefix):
		return true
	case path.Dir(name) == "calendars" && strings.HasPrefix(base, "read-"),
		name == dataName+"/"+running.Name:
		return true
	case path.Dir(name) != ".":
		return false
	}
	switch name {
	case "worktrees", "tmp", "processes", "instance-id", folderlock.Name, homefolder.MovedFile:
		return true
	// As those of every other program, which are not in this folder. An agent without its
	// conversation is told everything again.
	case SessionsName:
		return true
	// A device that was removed since would be let in again.
	case "devices.json":
		return true
	// The rules are asked for again. The ledger only grows: an old one would take back what
	// was spent since, and the same one on two computers would be counted once.
	case "rules.json", "spent.json":
		return true
	// What the hooks of repositories run was allowed on this computer, and maybe not since.
	case "hook-trust.json":
		return true
	case "server-api-key", "cookie-key", serverName:
		return !secrets
	}
	// Whoever copies .env aside has the keys in the copy too.
	return !secrets && (strings.HasSuffix(name, secretEnding) || strings.HasPrefix(name, settingsName))
}

// isLeftOut reports whether a file of a backup stays out of it, by itself or with a folder
// above it.
func isLeftOut(name string, secrets bool) bool {
	for ; name != "."; name = path.Dir(name) {
		if leftOut(name, secrets) {
			return true
		}
	}
	return false
}

// clean returns the place with paths that can be compared.
func (p Place) clean() (Place, error) {
	for _, field := range []*string{&p.Config, &p.Data, &p.EnvFile} {
		whole, err := filepath.Abs(*field)
		if err != nil {
			return Place{}, err
		}
		*field = whole
	}
	return p, nil
}

// dataApart reports whether the data is somewhere else than in the folder.
func (p Place) dataApart() bool { return p.Data != filepath.Join(p.Config, dataName) }

// locate returns the folder on this computer in which a file of a backup is, and its path
// there.
func (p Place) locate(name string) (dir, rel string) {
	inData, isData := strings.CutPrefix(name, dataName+"/")
	switch {
	case isData && p.dataApart():
		return p.Data, filepath.FromSlash(inData)
	case name == settingsName:
		return filepath.Dir(p.EnvFile), filepath.Base(p.EnvFile)
	case name == serverName, path.Dir(name) == "." && strings.HasSuffix(name, secretEnding):
		return filepath.Dir(p.EnvFile), name
	}
	return p.Config, filepath.FromSlash(name)
}

// holds reports whether dir is one of the folders that a backup is made of, or in one.
func (p Place) holds(dir string) bool {
	for _, own := range []string{p.Config, p.Data} {
		if rel, err := filepath.Rel(resolve(own), resolve(dir)); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// resolve returns path without the links in it, as far as it is there.
func resolve(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}
