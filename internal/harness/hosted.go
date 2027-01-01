// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
)

// Hosted is whether the agent at latere.ai can work in the folders of this computer. It thinks
// there, with a sign-in in the place of a key, and uses its tools here. The zero value is that
// nobody is signed in.
type Hosted struct {
	Ready bool
	// Missing is a sentence about what whoever is signed in has to do first, and Command what they
	// run for that.
	Missing, Command string
	// Page says how they install what is missing.
	Page string
	// Connection says who connects this computer, for a server that can.
	Connection ConnectedBy
}

// ConnectedBy is who connects this computer to latere.ai. It is empty for a server that cannot.
//
//ts:export ConnectedBy
type ConnectedBy string

// The connections of a server that can connect this computer.
const (
	ConnectionKept     ConnectedBy = "kept"    // the server does, as the person has asked
	ConnectedByAnother ConnectedBy = "another" // another program does
	NotConnected       ConnectedBy = "off"     // nobody does, or the person has not allowed what the work needs
)

// Why is what is missing in one sentence, for where a command has no line of its own.
func (h Hosted) Why() string {
	if h.Command == "" {
		return h.Missing
	}
	return h.Missing + " " + fmt.Sprintf("Run %s in a terminal.", h.Command)
}

// levels are what the agent at latere.ai is asked for in the place of a model, the least
// effort first. They have the names that they have there.
var levels = []Model{{ID: "quick", Label: "Quick"}, {ID: "thorough", Label: "Thorough"}, {ID: "sustained", Label: "Sustained"}}

// usualLevel is the one for work for which nobody has chosen.
const usualLevel = "thorough"

// levelsOf returns the levels as a person chooses them.
func levelsOf(a account.ID) []Model {
	list := slices.Clone(levels)
	for i := range list {
		list[i].ID = string(a) + "/" + list[i].ID
	}
	return list
}

// LevelOf returns the level that a model of the built-in harness stands for, and false for one that
// this computer asks itself.
func LevelOf(model string) (string, bool) {
	word, level, _ := strings.Cut(model, "/")
	known := slices.ContainsFunc(levels, func(l Model) bool { return l.ID == level })
	return level, known && word == string(account.Latere)
}

func isHosted(p Pick) bool {
	_, is := LevelOf(p.Model)
	return is && p.Harness == Topos
}

// levelOf returns the level that is the default model of an account, for whoever is signed in to
// it and has no key. A key keeps the default that it has without a sign-in.
func (c Computer) levelOf(a account.ID) string {
	if a != account.Latere || c.Keys[a] || c.Hosted == (Hosted{}) {
		return ""
	}
	return usualLevel
}

// keyless returns what the built-in harness runs when nobody has named a model and no account has
// a key, and nothing when one has.
func (c Computer) keyless() string {
	level := c.levelOf(account.Latere)
	if level == "" || c.Keys[account.Claude] || c.Keys[account.OpenAI] {
		return ""
	}
	return string(account.Latere) + "/" + level
}

// hostedError is why the agent at latere.ai cannot do some work, as a sentence for the person.
type hostedError string

func (e hostedError) Error() string { return string(e) }

// errNotHosted is about all but the work in the folders of the person. Text that anybody can have
// written is for an agent without tools, and this one has the mail, the files and the memory that
// the person has connected at latere.ai: nothing here can take these from it.
const errNotHosted = hostedError("The agent of latere.ai works on tasks and in chats only. Connect another account in Settings › Models.")

// notHosted reports whether the agent at latere.ai may not have some work, see [errNotHosted].
func (n Need) notHosted() bool { return n.Toolless || n.Apart }

// ErrNotPersonal is why the agent at latere.ai does not get the work of an organization, see [Computer.OfOrganization].
const ErrNotPersonal = hostedError("The agent of latere.ai works in personal workspaces only. Choose another model.")

// missing returns why the agent at latere.ai cannot do some work.
func (c Computer) missing(need Need) error {
	switch {
	case need.notHosted():
		return errNotHosted
	case c.Hosted == (Hosted{}):
		return errNoAccount
	case c.OfOrganization:
		return ErrNotPersonal
	case c.Hosted.Ready:
		return nil
	}
	return hostedError(c.Hosted.Why())
}
