// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitsettings reads the settings of git that hold in a folder.
//
// They are in several files, which can include others, so git lists them. It is asked again only when
// one of the files has changed: the start of git takes much longer than reading them, above all on
// Windows, and the settings are asked for before each commit, merge and push.
package gitsettings

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
)

// A Setting is one of git's. Without a value it counts as true.
type Setting struct {
	Scope    string // whose it is: "system", "global", "local", "worktree" or "command"
	Origin   string // the file that it is in, with a path from the folder when it is one of the repository
	Name     string // in small letters, except for the part between the first dot and the last one
	Value    string
	HasValue bool
}

// A List has all settings in the order in which git reads them. Of two with one name the later counts.
type List []Setting

// Of returns the settings that hold in dir.
func Of(ctx context.Context, dir string) (List, error) {
	key, keeps := keyOf(dir)
	if keeps {
		if list, ok := kept.get(key); ok {
			return list, nil
		}
	}
	list, err := ask(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("read the settings of git in %s: %w", dir, err)
	}
	if keeps && !list.HasConditions() { // which can be about the folder or its branch
		kept.put(key, list, dir)
	}
	return list, nil
}

func ask(ctx context.Context, dir string) (List, error) {
	out, err := cmdexec.Git(dir, "config", "--list", "--show-scope", "--show-origin", "-z").WithContext(ctx).OutputBytes()
	if err != nil {
		return nil, err
	}
	var list List
	for f := range slices.Chunk(strings.Split(string(out), "\x00"), 3) {
		if len(f) == 3 { // the last one is what follows the last setting
			name, value, hasValue := strings.Cut(f[2], "\n")
			origin := filepath.FromSlash(strings.TrimPrefix(f[1], "file:"))
			list = append(list, Setting{f[0], origin, name, value, hasValue})
		}
	}
	return list, nil
}

// Last returns the setting that counts of those with a name. Only a part between two dots, such as the
// name of a branch, has to be in the letters that the person has written.
func (l List) Last(name string) (s Setting, ok bool) {
	name = asListed(name)
	for _, s := range slices.Backward(l) {
		if s.Name == name {
			return s, true
		}
	}
	return Setting{}, false
}

func asListed(name string) string {
	first, last := strings.IndexByte(name, '.'), strings.LastIndexByte(name, '.')
	if first < 0 {
		return strings.ToLower(name)
	}
	return strings.ToLower(name[:first]) + name[first:last] + strings.ToLower(name[last:])
}

// All returns the values of all settings with a name.
func (l List) All(name string) (values []string) {
	name = asListed(name)
	for _, s := range l {
		if s.Name == name {
			values = append(values, s.Value)
		}
	}
	return values
}

// Value returns "" for a setting that is not there.
func (l List) Value(name string) string {
	s, _ := l.Last(name)
	return s.Value
}

// IsOn reports whether a setting is there and true.
func (l List) IsOn(name string) bool {
	s, ok := l.Last(name)
	switch strings.ToLower(s.Value) {
	case "true", "yes", "on", "1":
		return true
	default:
		return ok && !s.HasValue
	}
}

// HasConditions reports whether a part of the settings is only for some folders. Git lists the
// condition also where it does not hold.
func (l List) HasConditions() bool {
	return slices.ContainsFunc(l, func(s Setting) bool { return strings.HasPrefix(s.Name, "includeif.") })
}

// lists keeps what git has said, by the content of the files that git always reads.
type lists struct {
	mu sync.Mutex
	of map[key]answer
}

type key [sha256.Size]byte

// An answer is a list with the other files that it came from.
type answer struct {
	list  List
	files map[string]key
	at    time.Time
}

const (
	// stays bounds how long a file goes unnoticed that was not there when git was asked: the one of
	// the computer, whose place only git knows, or one that another file names.
	stays = time.Minute
	most  = 1000
)

var kept = lists{of: map[key]answer{}}

func (l *lists) get(k key) (List, bool) {
	l.mu.Lock()
	a, ok := l.of[k]
	l.mu.Unlock()
	if !ok || time.Since(a.at) > stays {
		return nil, false
	}
	for file, was := range a.files {
		if contentOf(file) != was {
			return nil, false
		}
	}
	return a.list, true
}

func (l *lists) put(k key, list List, dir string) {
	a := answer{list: list, files: map[string]key{}, at: time.Now()}
	for _, s := range list {
		// The files of the repository are in the key, unless they name others.
		if file := s.file(dir); s.Scope != "command" && (filepath.IsAbs(s.Origin) || list.includes()) {
			a.files[file] = contentOf(file)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.of) >= most {
		l.of = map[key]answer{}
	}
	l.of[k] = a
}

// file returns the path of the file with a setting, which git has given for the folder dir.
func (s Setting) file(dir string) string {
	if filepath.IsAbs(s.Origin) {
		return s.Origin
	}
	return filepath.Join(dir, s.Origin)
}

func (l List) includes() bool { _, ok := l.Last("include.path"); return ok }

// keyOf returns what the settings in dir follow from, as far as it is known without git: the files
// that belong to the repository and to the account, and what the environment says. A repository that
// names other files by itself has them beside it, so its place counts as well. It is false for a
// folder of which only git knows the repository.
func keyOf(dir string) (k key, ok bool) {
	at, ok := gitfolder.Beside(dir)
	if !ok {
		return key{}, false
	}
	all := sha256.New()
	add := func(text string) { _, _ = fmt.Fprintf(all, "%d %s", len(text), text) } // a hash takes everything
	for _, variable := range os.Environ() {
		if strings.HasPrefix(variable, "GIT_CONFIG") {
			add(variable)
		}
	}
	for _, file := range slices.Concat([]string{filepath.Join(at.Common, "config"), filepath.Join(at.Own, "config.worktree")}, ofTheAccount()) {
		content, err := os.ReadFile(file)
		if err != nil {
			content = nil // as when there is none, because git reads neither
		}
		add(string(content))
		if strings.Contains(strings.ToLower(string(content)), "include") {
			add(at.Own)
		}
	}
	all.Sum(k[:0])
	return k, true
}

// ofTheAccount returns where git looks for the settings of the person.
func ofTheAccount() []string {
	files := []string{os.Getenv("GIT_CONFIG_GLOBAL")}
	for _, home := range []string{os.Getenv("HOME"), os.Getenv("HOMEDRIVE") + os.Getenv("HOMEPATH"), os.Getenv("USERPROFILE")} {
		if home != "" {
			files = append(files, filepath.Join(home, ".gitconfig"), filepath.Join(home, ".config", "git", "config"))
		}
	}
	if folder := os.Getenv("XDG_CONFIG_HOME"); folder != "" {
		files = append(files, filepath.Join(folder, "git", "config"))
	}
	return files
}

func contentOf(file string) key {
	content, err := os.ReadFile(file)
	if err != nil {
		return key{}
	}
	return sha256.Sum256(content)
}
