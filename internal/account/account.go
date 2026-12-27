// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package account names whose models agents use. What only names an account, such as the
// rules of an organization on a server, gets nothing with it of the programs that run agents;
// those are in package harness, with the models of each account.
package account

import "slices"

// ID is whose models an agent uses, and so whom the person pays for it. A person chooses
// among these and their models.
//
//ts:export ModelAccount
type ID string

// The accounts. Others stands for the providers that only a program knows which has many.
const (
	Claude ID = "claude"
	OpenAI ID = "openai"
	Cursor ID = "cursor"
	Others ID = "others"
)

// All returns the accounts in the order in which one is taken when a person has not chosen
// any.
func All() []ID { return []ID{Claude, OpenAI, Cursor, Others} }

// IsKnown reports whether this version of wallfacer has the account.
func (a ID) IsKnown() bool { return slices.Contains(All(), a) }
