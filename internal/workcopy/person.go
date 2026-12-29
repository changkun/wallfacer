// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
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
	at, err := gitfolder.Of(ctx, dir)
	settings := filepath.Join(at.Own, settingsFile)
	if err != nil || !there(settings) {
		return personIn(ctx, dir)
	}
	person := personIn(ctx, dir, "--file", settings)
	if person.Name == "" || person.Email == "" { // it is not of the repository, but of the account
		account := personIn(ctx, dir, "--global")
		person = Person{Name: cmp.Or(person.Name, account.Name), Email: cmp.Or(person.Email, account.Email)}
	}
	return person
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

// personIn returns whom a file of settings names, or without one whom all of them together do.
func personIn(ctx context.Context, dir string, file ...string) (p Person) {
	args := slices.Concat([]string{"config"}, file, []string{"--includes", "-z", "--get-regexp", `^user\.(name|email)$`})
	out, _ := cmdexec.Git(dir, args...).WithContext(ctx).Output() // it fails when there is neither
	for entry := range strings.SplitSeq(out, "\x00") {
		switch name, value, _ := strings.Cut(entry, "\n"); name { // the last one counts
		case "user.name":
			p.Name = strings.TrimSpace(value)
		case "user.email":
			p.Email = strings.TrimSpace(value)
		}
	}
	return p
}
