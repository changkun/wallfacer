// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
)

// settingsFile is what the configuration of a copy includes: the settings of the person's
// repository and what has to be different here. It is written anew each time, and what an
// agent sets is in the configuration itself, where it counts more.
const settingsFile = "wallfacer-config"

// settle writes the configuration of a new copy, once.
func (t theirs) settle(repo string) error {
	// What git asks before it knows which repository it is in, it reads from the configuration
	// itself and not from one that is included. So of the person's repository neither the
	// place of the files holds here nor how it keeps its refs. How objects are named, and where a
	// partial clone gets the rest from, has to be said again.
	var extensions []setting
	for _, name := range []string{"extensions.objectFormat", "extensions.partialClone"} {
		if value := t.config.Value(name); value != "" {
			extensions = append(extensions, setting{name, value, true})
		}
	}
	version := "0" // in which extensions do not count
	if len(extensions) > 0 {
		version = "1"
	}
	var file strings.Builder
	setting{"include.path", settingsFile, true}.write(&file) // first, because of two the later counts
	for _, s := range append([]setting{{"core.repositoryformatversion", version, true}, {"core.bare", "false", true}}, extensions...) {
		s.write(&file)
	}
	return replace(filepath.Join(repo, "config"), []byte(file.String()))
}

func (t theirs) writeSettings(ctx context.Context, repo string) error {
	var file strings.Builder
	only, err := t.onlyThere(ctx, repo)
	if err != nil {
		return err
	}
	for _, s := range only {
		s.write(&file)
	}
	include := func(path string) { setting{"include.path", filepath.ToSlash(path), true}.write(&file) }
	include(filepath.Join(t.common, "config"))
	if t.config.IsOn("extensions.worktreeConfig") {
		include(filepath.Join(t.own, "config.worktree"))
	}
	for _, s := range t.differentHere() {
		s.write(&file)
	}
	return replace(filepath.Join(repo, settingsFile), []byte(file.String()))
}

// differentHere returns the settings that are wrong for a copy as the person's repository has
// them, or that it does not have because they follow from its place.
func (t theirs) differentHere() []setting {
	var different []setting
	if t.config.Value("core.hooksPath") == "" {
		different = append(different, setting{"core.hooksPath", filepath.ToSlash(filepath.Join(t.common, "hooks")), true})
	}
	// Large files are beside the objects and not among them.
	large := t.config.Value("lfs.storage")
	if _, err := os.Stat(filepath.Join(t.common, "lfs")); large == "" && err == nil {
		large = "lfs"
	}
	if large != "" && !filepath.IsAbs(large) {
		different = append(different, setting{"lfs.storage", filepath.ToSlash(filepath.Join(t.common, large)), true})
	}
	return different
}

// A setting is one of git's. Without a value it counts as true.
type setting struct {
	name, value string
	hasValue    bool
}

// onlyThere returns the settings of the person that hold in their folder and not in the copy:
// a configuration can name the folders that a part of it is for.
func (t theirs) onlyThere(ctx context.Context, repo string) ([]setting, error) {
	if !t.config.HasConditions() {
		return nil, nil
	}
	here, err := gitsettings.Of(ctx, repo)
	if err != nil {
		return nil, err
	}
	left := map[setting]int{}
	for _, s := range personal(here) {
		left[s]++
	}
	var only []setting
	for _, s := range personal(t.config) {
		if left[s] > 0 {
			left[s]--
			continue
		}
		only = append(only, s)
	}
	return only, nil
}

// personal returns the settings that are not those of the repository.
func personal(list gitsettings.List) []setting {
	var all []setting
	for _, s := range list {
		if !isPersonal(s) {
			continue
		}
		if strings.HasPrefix(s.Name, "include.") || strings.HasPrefix(s.Name, "includeif.") {
			continue // what they lead to is listed too
		}
		all = append(all, setting{s.Name, s.Value, s.HasValue})
	}
	return all
}

func isPersonal(s gitsettings.Setting) bool { return s.Scope == "global" || s.Scope == "system" }

// quoted has what git asks for in a value or the name of a part.
var quoted = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)

func (s setting) write(file *strings.Builder) {
	section, rest, _ := strings.Cut(s.name, ".")
	part, key, between := strings.CutLast(rest, ".") // the part between can have dots itself
	if !between {
		part, key = "", rest
	}
	if part == "" {
		fmt.Fprintf(file, "[%s]\n", section)
	} else {
		fmt.Fprintf(file, "[%s \"%s\"]\n", section, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(part))
	}
	if !s.hasValue {
		fmt.Fprintf(file, "\t%s\n", key)
		return
	}
	fmt.Fprintf(file, "\t%s = \"%s\"\n", key, quoted.Replace(s.value))
}
