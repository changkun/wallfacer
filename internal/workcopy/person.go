// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
)

// A Person is who works in a folder, by the name and the address that git has for them there.
type Person struct{ Name, Email string }

// PersonOf returns who works in a folder: whom its repository names, or else whom the account
// does. In a copy that is the person of the folder that the copy was made from, whatever an
// agent has set in the copy. In the folder itself an agent can have set another one, so whoever
// has one work there asks before.
//
// A name that git does not have is empty.
func PersonOf(ctx context.Context, dir string) Person {
	list, err := gitsettings.Of(ctx, dir)
	if err != nil {
		return Person{} // the commit that follows says what is wrong
	}
	at, err := gitfolder.Of(ctx, dir)
	if err != nil || !there(filepath.Join(at.Own, settingsFile)) {
		return personIn(list)
	}
	return personIn(withoutAgent(list))
}

// withoutAgent returns the settings in a copy without those that an agent has made there. They come
// after the settings of the person, which the first line of the configuration includes.
func withoutAgent(list gitsettings.List) gitsettings.List {
	isOwn := func(s gitsettings.Setting) bool { return !isPersonal(s) && filepath.Base(s.Origin) == "config" }
	first := slices.IndexFunc(list, func(s gitsettings.Setting) bool {
		return isOwn(s) && s.Name == "include.path" && s.Value == settingsFile
	})
	if first < 0 {
		return slices.DeleteFunc(slices.Clone(list), func(s gitsettings.Setting) bool { return !isPersonal(s) })
	}
	own, included := list[first].Origin, list[first+1:]
	if last := slices.IndexFunc(included, func(s gitsettings.Setting) bool { return s.Origin == own }); last >= 0 {
		included = included[:last]
	}
	return slices.Concat(list[:first], included)
}

// Identity returns the options of git with which a commit in a folder is from the person who
// works there.
func Identity(ctx context.Context, dir string) []string { return PersonOf(ctx, dir).Options() }

// Options returns the options of git with which a commit is from the person. Git finds what
// they lack by itself.
func (p Person) Options() (options []string) {
	if p.Name != "" {
		options = append(options, "-c", "user.name="+p.Name)
	}
	if p.Email != "" {
		options = append(options, "-c", "user.email="+p.Email)
	}
	return options
}

func personIn(list gitsettings.List) Person {
	return Person{Name: strings.TrimSpace(list.Value("user.name")), Email: strings.TrimSpace(list.Value("user.email"))}
}
