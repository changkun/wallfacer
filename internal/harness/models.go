// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"regexp"
	"slices"
	"strings"
)

// Account is whose models an agent uses, and so whom the person pays for it. A person
// chooses among these and their models; which harness runs a model is decided by [For].
//
//ts:export ModelAccount
type Account string

// The accounts. Others stands for the providers that only a program knows which has many.
const (
	AccountClaude Account = "claude"
	AccountOpenAI Account = "openai"
	AccountCursor Account = "cursor"
	AccountOthers Account = "others"
)

// Model is one that a person can choose without knowing its name.
//
//ts:export ModelChoice
type Model struct {
	ID    string `json:"id"` // what is stored when it is chosen
	Label string `json:"label"`
}

// Provider is an account with what this version of wallfacer knows of it. It is the only
// place that names models and says which harnesses run them.
type Provider struct {
	Account Account
	Label   string
	// Models has the newest of each kind first, by a name that stays when a newer one comes
	// out, and then those of a certain version.
	Models []Model
	ways   []way
	relief Account // whose models take over when this one is at its limit; empty for none
}

// way is a harness that can run the models of an account.
type way struct {
	id     ID
	ready  func(Computer) bool   // whether it can use the account; its program is there
	called func(m string) string // how it calls a model of the account; "" is its default one
}

// Providers returns the accounts in the order in which one is taken when a person has not
// chosen any.
func Providers() []Provider { return slices.Clone(providers) }

var claudeModels = []Model{
	{"opus", "Opus"}, {"sonnet", "Sonnet"}, {"haiku", "Haiku"}, {"fable", "Fable"},
	{"claude-opus-5-6", "Opus 5.6"}, {"claude-fable-5-2", "Fable 5.2"},
	{"claude-sonnet-5-6", "Sonnet 5.6"}, {"claude-haiku-5-5", "Haiku 5.5"},
	{"claude-opus-5", "Opus 5"}, {"claude-sonnet-5", "Sonnet 5"},
	{"claude-opus-4-8", "Opus 4.8"}, {"claude-opus-4-7", "Opus 4.7"}, {"claude-opus-4-6", "Opus 4.6"},
	{"claude-sonnet-4-6", "Sonnet 4.6"}, {"claude-haiku-4-5", "Haiku 4.5"},
}

var providers = []Provider{
	{
		Account: AccountClaude, Label: "Claude",
		Models: claudeModels, relief: AccountOpenAI,
		ways: []way{
			// Claude Code keeps its sign-in where only it can read it, so it is taken at its word.
			{Claude, func(Computer) bool { return true }, asIs},
			{Topos, hasKey(AccountClaude), claudeVersion},
			{Pi, hasKey(AccountClaude), func(m string) string { return "anthropic/" + claudeVersion(m) }},
		},
	},
	{
		Account: AccountOpenAI, Label: "OpenAI",
		Models: []Model{
			{"gpt-5-codex", "GPT-5 Codex"}, {"gpt-5", "GPT-5"}, {"gpt-5-mini", "GPT-5 mini"},
			{"gpt-4.1", "GPT-4.1"}, {"gpt-4.1-mini", "GPT-4.1 mini"}, {"o4-mini", "o4-mini"}, {"o3-mini", "o3-mini"},
		},
		ways: []way{
			{Codex, func(c Computer) bool { return c.Keys[AccountOpenAI] || c.codexSignedIn() }, asIs},
			{Pi, hasKey(AccountOpenAI), func(m string) string { return "openai/" + orDefault(m, "gpt-5-codex") }},
		},
	},
	{
		Account: AccountCursor, Label: "Cursor",
		ways: []way{{Cursor, func(Computer) bool { return true }, asIs}}, // it has a sign-in of its own too
	},
	{
		Account: AccountOthers, Label: "Other providers",
		ways: []way{
			{OpenCode, func(Computer) bool { return true }, asIs},
			{Pi, func(Computer) bool { return true }, asIs},
		},
	},
}

func asIs(m string) string { return m }

func orDefault(m, other string) string {
	if m == "" {
		return other
	}
	return m
}

func hasKey(a Account) func(Computer) bool {
	return func(c Computer) bool { return c.Keys[a] }
}

// claudeVersion turns the name of a kind, which only Claude Code knows, into that of its
// newest version.
func claudeVersion(m string) string {
	m = orDefault(m, "opus")
	for _, version := range claudeModels {
		if strings.HasPrefix(version.ID, "claude-"+m+"-") {
			return version.ID
		}
	}
	return m
}

// IsKnown reports whether this version of wallfacer has the account.
func (a Account) IsKnown() bool { _, ok := a.provider(); return ok }

func (a Account) provider() (Provider, bool) {
	at := slices.IndexFunc(providers, func(p Provider) bool { return p.Account == a })
	if at < 0 {
		return Provider{}, false
	}
	return providers[at], true
}

// Provider returns the account that the name of a harness stands for, see
// [Provider.Harnesses].
func (id ID) Provider() Provider {
	a, _ := accountOf(id)
	p, _ := a.provider()
	return p
}

// Harnesses returns those whose name stands for an account, because they run the models of
// no other. One that has several stands for the others.
func (p Provider) Harnesses() []ID {
	ids := []ID{}
	for _, id := range All() {
		if a, _ := accountOf(id); a == p.Account {
			ids = append(ids, id)
		}
	}
	return ids
}

// Names of models tell whose they are, also of one that came out after this version.
var (
	claudeNames = regexp.MustCompile(`^(claude\b|(opus|sonnet|haiku|fable|opusplan)(\[.*\])?$)`)
	openAINames = regexp.MustCompile(`^(gpt|chatgpt|codex|o\d)`)
)

// AccountOf reads the choice of a person: the name of an account, of a model, or both as
// account/model. It returns the model without the account, which is empty for the default
// one. A name that says nothing about its account belongs to that of the default model,
// and then ok is false.
func AccountOf(choice string) (a Account, model string, ok bool) {
	choice = strings.TrimSpace(choice)
	if maker, name, both := strings.Cut(choice, "/"); both {
		if a := Account(strings.ToLower(maker)); a != AccountOthers {
			if _, known := a.provider(); known {
				return a, name, true
			}
		}
		return AccountOthers, choice, true // provider/model, as OpenCode and Pi call them
	}
	if a := Account(strings.ToLower(choice)); choice != "" {
		if _, known := a.provider(); known {
			return a, "", true
		}
	}
	switch name := strings.ToLower(choice); {
	case claudeNames.MatchString(name):
		return AccountClaude, choice, true
	case openAINames.MatchString(name):
		return AccountOpenAI, choice, true
	}
	return "", choice, false
}
