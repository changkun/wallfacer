// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package account names whose models agents use. What only names an account, such as the
// rules of an organization on a server, gets nothing with it of the programs that run agents;
// those are in package harness, with the models of each account.
package account

import (
	"slices"
	"strings"
)

// ID is whose models an agent uses, and so whom the person pays for it. A person chooses
// among these and their models.
//
//ts:export ModelAccount
type ID string

// The accounts. Others stands for the providers that only a program knows which has many.
const (
	Latere ID = "latere"
	Claude ID = "claude"
	OpenAI ID = "openai"
	Grok   ID = "grok"
	Others ID = "others"
)

// All returns the accounts in the order in which a person sees them.
func All() []ID { return []ID{Latere, Claude, OpenAI, Grok, Others} }

// Named returns the account with a name, in letters of any size. The one that is stored as
// "cursor" is Grok Build, which had that name until December 2026.
func Named(name string) ID {
	a := ID(strings.ToLower(name))
	if a == "cursor" {
		return Grok
	}
	return a
}

// UnmarshalText reads what was stored or sent, see [Named].
func (a *ID) UnmarshalText(text []byte) error {
	*a = Named(string(text))
	return nil
}

// IsKnown reports whether this version of wallfacer has the account.
func (a ID) IsKnown() bool { return slices.Contains(All(), a) }
