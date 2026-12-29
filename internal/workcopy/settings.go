// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// settingsFile is what the configuration of a copy includes: the settings of the person's
// repository and what has to be different here. It is written anew each time, and what an
// agent sets is in the configuration itself, where it counts more.
const settingsFile = "wallfacer-config"

// settle writes the configuration of a new copy, once.
func (t theirs) settle(repo string) error {
	// What git asks before it knows which repository it is in, it reads from the configuration
	// itself and not from one that is included. So of the person's repository neither the
	// place of the files holds here nor how it keeps its refs. Where a partial clone gets
	// the rest from has to be said again.
	set := []setting{{"core.bare", "false", true}}
	if remote := t.config.value("extensions.partialClone"); remote != "" {
		set = append(set, setting{"core.repositoryformatversion", "1", true}, setting{"extensions.partialClone", remote, true})
	}
	isSet := func(name string) bool {
		return slices.ContainsFunc(set, func(s setting) bool { return s.name == "core."+name })
	}
	path := filepath.Join(repo, "config")
	own, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var file strings.Builder
	setting{"include.path", settingsFile, true}.write(&file) // first, because of two the later counts
	for line := range strings.Lines(string(own)) {
		name, _, _ := strings.Cut(strings.TrimSpace(line), " = ")
		if !isSet(name) && (!slices.Contains(ofTheDisk, name) || t.config.last("core."+name).name == "") {
			file.WriteString(line)
		}
	}
	for _, s := range set {
		s.write(&file)
	}
	return replace(path, []byte(file.String()))
}

// ofTheDisk are settings of the section core that git writes into a new repository after a look
// at the disk. What the person's repository says about them counts more.
var ofTheDisk = []string{"filemode", "symlinks", "ignorecase", "precomposeunicode"}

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
	if t.config.isOn("extensions.worktreeConfig") {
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
	if t.config.value("core.hooksPath") == "" {
		different = append(different, setting{"core.hooksPath", filepath.ToSlash(filepath.Join(t.common, "hooks")), true})
	}
	// Large files are beside the objects and not among them.
	large := t.config.value("lfs.storage")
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
	if !t.config.hasConditions() {
		return nil, nil
	}
	here, err := configured(ctx, repo)
	if err != nil {
		return nil, err
	}
	left := map[setting]int{}
	for _, s := range here.personal() {
		left[s]++
	}
	var only []setting
	for _, s := range t.config.personal() {
		if left[s] > 0 {
			left[s]--
			continue
		}
		only = append(only, s)
	}
	return only, nil
}

// A configuration is all settings that hold in a folder. Of two with one name the later counts.
type configuration []scoped

type scoped struct {
	scope string
	setting
}

// configured asks git once for all of them. Most of the time that a copy takes is the start of
// git, above all on Windows.
func configured(ctx context.Context, dir string) (configuration, error) {
	out, err := git(ctx, dir, "", "config", "--list", "--show-scope", "-z")
	if err != nil {
		return nil, err
	}
	var all configuration
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		name, value, hasValue := strings.Cut(fields[i+1], "\n")
		all = append(all, scoped{fields[i], setting{name, value, hasValue}})
	}
	return all, nil
}

// personal returns the settings that are not those of the repository.
func (c configuration) personal() []setting {
	var all []setting
	for _, s := range c {
		if s.scope != "global" && s.scope != "system" {
			continue
		}
		if strings.HasPrefix(s.name, "include.") || strings.HasPrefix(s.name, "includeif.") {
			continue // what they lead to is listed too
		}
		all = append(all, s.setting)
	}
	return all
}

// hasConditions reports whether a part of the settings is only for some folders. Git lists the
// condition also where it does not hold.
func (c configuration) hasConditions() bool {
	return slices.ContainsFunc(c, func(s scoped) bool { return strings.HasPrefix(s.name, "includeif.") })
}

// last returns the setting that counts of those with a name of two parts.
func (c configuration) last(name string) setting {
	for _, s := range slices.Backward(c) {
		if strings.EqualFold(s.name, name) {
			return s.setting
		}
	}
	return setting{}
}

// value returns "" for a setting that is not there.
func (c configuration) value(name string) string { return c.last(name).value }

func (c configuration) isOn(name string) bool {
	s := c.last(name)
	switch strings.ToLower(s.value) {
	case "true", "yes", "on", "1":
		return true
	default:
		return s.name != "" && !s.hasValue
	}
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
	at, err := gitfolder.Of(ctx, dir)
	settings := filepath.Join(at.Own, settingsFile)
	if err != nil || !there(settings) {
		return nil
	}
	person := personIn(ctx, dir, "--file", settings)
	if person["user.name"] == "" || person["user.email"] == "" { // it is not of the repository, but of the account
		account := personIn(ctx, dir, "--global")
		for name := range account {
			person[name] = cmp.Or(person[name], account[name])
		}
	}
	var options []string
	for _, name := range []string{"user.name", "user.email"} {
		if value := person[name]; value != "" {
			options = append(options, "-c", name+"="+value)
		}
	}
	return options
}

// personIn returns the name and the address that a file of settings has for the person.
func personIn(ctx context.Context, dir string, file ...string) map[string]string {
	args := slices.Concat([]string{"config"}, file, []string{"--includes", "-z", "--get-regexp", `^user\.(name|email)$`})
	out, _ := cmdexec.Git(dir, args...).WithContext(ctx).Output() // it fails when there is neither
	person := map[string]string{}
	for entry := range strings.SplitSeq(out, "\x00") {
		name, value, _ := strings.Cut(entry, "\n")
		person[name] = strings.TrimSpace(value) // the last one counts
	}
	return person
}
