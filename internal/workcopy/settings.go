// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// settingsFile is what the configuration of a copy includes: the settings of the person's
// repository and what has to be different here. It is written anew each time, and what an
// agent sets is in the configuration itself, where it counts more.
const settingsFile = "wallfacer-config"

// settle writes the configuration of a new copy, once.
func (t theirs) settle(ctx context.Context, repo string) error {
	// What git asks before it knows which repository it is in, it reads from the configuration
	// itself and not from one that is included. So of the person's repository neither the
	// place of the files holds here nor how it keeps its refs. Where a partial clone gets
	// the rest from has to be said again.
	set := [][2]string{{"core.bare", "false"}, {"include.path", settingsFile}}
	if remote, err := output(ctx, t.folder, "config", "extensions.partialClone"); err == nil && remote != "" {
		set = append(set, [2]string{"core.repositoryFormatVersion", "1"}, [2]string{"extensions.partialClone", remote})
	}
	for _, s := range set {
		if err := run(ctx, repo, "config", s[0], s[1]); err != nil {
			return err
		}
	}
	return nil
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
	if on, err := output(ctx, t.folder, "config", "--type=bool", "extensions.worktreeConfig"); err == nil && on == "true" {
		include(filepath.Join(t.own, "config.worktree"))
	}
	for _, s := range t.differentHere(ctx) {
		s.write(&file)
	}
	return replace(filepath.Join(repo, settingsFile), []byte(file.String()))
}

// differentHere returns the settings that are wrong for a copy as the person's repository has
// them, or that it does not have because they follow from its place.
func (t theirs) differentHere(ctx context.Context) []setting {
	var different []setting
	get := func(name string) string { // a setting that is not there is an error, and as good as empty
		value, _ := output(ctx, t.folder, "config", name)
		return value
	}
	if get("core.hooksPath") == "" {
		different = append(different, setting{"core.hooksPath", filepath.ToSlash(filepath.Join(t.common, "hooks")), true})
	}
	// Large files are beside the objects and not among them.
	large := get("lfs.storage")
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
	there, err := personal(ctx, t.folder)
	if err != nil {
		return nil, err
	}
	here, err := personal(ctx, repo)
	if err != nil {
		return nil, err
	}
	left := map[setting]int{}
	for _, s := range here {
		left[s]++
	}
	var only []setting
	for _, s := range there {
		if left[s] > 0 {
			left[s]--
			continue
		}
		only = append(only, s)
	}
	return only, nil
}

// personal returns the settings that hold in dir and are not those of its repository.
func personal(ctx context.Context, dir string) ([]setting, error) {
	out, err := git(ctx, dir, "", "config", "--list", "--show-scope", "-z")
	if err != nil {
		return nil, err
	}
	var all []setting
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if scope := fields[i]; scope != "global" && scope != "system" {
			continue
		}
		name, value, hasValue := strings.Cut(fields[i+1], "\n")
		if strings.HasPrefix(name, "include.") || strings.HasPrefix(name, "includeif.") {
			continue // what they lead to is listed too
		}
		all = append(all, setting{name, value, hasValue})
	}
	return all, nil
}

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

// Identity returns the options of git with which a commit in a copy has the name and address
// that the person has in their folder, whatever an agent has set in the copy. Elsewhere there
// are none, because git knows the person there.
func Identity(ctx context.Context, dir string) []string {
	repo, err := cmdexec.Git(dir, "rev-parse", "--absolute-git-dir").WithContext(ctx).Output()
	settings := filepath.Join(repo, settingsFile)
	if err != nil || !there(settings) {
		return nil
	}
	var options []string
	for _, name := range []string{"user.name", "user.email"} {
		value, _ := cmdexec.Git(dir, "config", "--file", settings, "--includes", name).WithContext(ctx).Output()
		if value == "" { // it is not of the repository, but of the account
			value, _ = cmdexec.Git(dir, "config", "--global", "--includes", name).WithContext(ctx).Output()
		}
		if value != "" {
			options = append(options, "-c", name+"="+value)
		}
	}
	return options
}
