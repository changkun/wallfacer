// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
)

// Model is one that a person can choose without knowing its name.
//
//ts:export ModelChoice
type Model struct {
	ID    string `json:"id"` // what is stored when it is chosen
	Label string `json:"label"`
	// Older is a certain version, for who does not want the newest of its kind.
	Older bool `json:"older,omitzero"`
}

// models lists the newest of each kind and then certain versions, each by its ID and label.
func models(newest, versions [][2]string) []Model {
	list := make([]Model, 0, len(newest)+len(versions))
	for _, m := range newest {
		list = append(list, Model{ID: m[0], Label: m[1]})
	}
	for _, m := range versions {
		list = append(list, Model{ID: m[0], Label: m[1], Older: true})
	}
	return list
}

// Provider is an account with what this version of wallfacer knows of it. It is the only
// place that names models and says which harnesses run them.
type Provider struct {
	Account account.ID
	Label   string
	// Models has the newest of each kind first, where there is one by a name that stays when a
	// newer one comes out, and then those of a certain version.
	Models []Model
	// Small is the model for titles, summaries and commit messages, unless a person has chosen
	// one. It is empty for an account of which none is known.
	Small string
	// Lists is set for an account with the models of many makers. Which of them a key may use
	// is asked at its address, see [Computer.Offers], and Models is empty.
	Lists  bool
	ways   []way
	relief account.ID // whose models take over when this one is at its limit; empty for none
}

// way is a harness that can run the models of an account.
type way struct {
	id     ID
	ready  func(Computer) bool   // whether it can use the account; its program is there
	called func(m string) string // how it calls a model of the account; "" is its default one
}

// Providers returns the accounts in the order in which a person sees them.
func Providers() []Provider { return slices.Clone(providers) }

// taken is the order in which an account is used when a person has not chosen any. That of
// Latere comes behind those with a program of their maker, so that a key for it does not move
// the work of somebody who has one of these.
var taken = []account.ID{account.Claude, account.OpenAI, account.Latere, account.Grok, account.Others}

var claudeModels = models([][2]string{
	{"opus", "Opus"}, {"sonnet", "Sonnet"}, {"haiku", "Haiku"}, {"fable", "Fable"},
}, [][2]string{
	{"claude-opus-5-6", "Opus 5.6"}, {"claude-fable-5-2", "Fable 5.2"},
	{"claude-sonnet-5-6", "Sonnet 5.6"}, {"claude-haiku-5-5", "Haiku 5.5"},
	{"claude-opus-5", "Opus 5"}, {"claude-sonnet-5", "Sonnet 5"},
	{"claude-opus-4-8", "Opus 4.8"}, {"claude-opus-4-7", "Opus 4.7"}, {"claude-opus-4-6", "Opus 4.6"},
	{"claude-sonnet-4-6", "Sonnet 4.6"}, {"claude-haiku-4-5", "Haiku 4.5"},
})

var providers = []Provider{
	{
		Account: account.Latere, Label: "Latere",
		Small: "anthropic/claude-haiku", Lists: true,
		ways: []way{{Topos, hasKey(account.Latere), func(m string) string { return "latere/" + m }}},
	},
	{
		Account: account.Claude, Label: "Claude",
		Models: claudeModels, Small: "haiku", relief: account.OpenAI,
		ways: []way{
			// Claude Code keeps its sign-in where only it can read it, so it is taken at its word.
			{Claude, func(Computer) bool { return true }, asIs},
			{Pi, hasKey(account.Claude), func(m string) string { return "anthropic/" + claudeVersion(m) }},
			{Topos, hasKey(account.Claude), func(m string) string { return "anthropic/" + claudeVersion(m) }},
		},
	},
	{
		Account: account.OpenAI, Label: "OpenAI",
		Models: models([][2]string{
			{"gpt-6.3-astra", "GPT-6.3 Astra"}, {"gpt-6.2-sol", "GPT-6.2 Sol"}, {"gpt-6.1-terra", "GPT-6.1 Terra"},
			{"gpt-6-luna", "GPT-6 Luna"},
		}, [][2]string{
			{"gpt-6.2-astra", "GPT-6.2 Astra"}, {"gpt-6.1-sol", "GPT-6.1 Sol"}, {"gpt-6-astra", "GPT-6 Astra"},
			{"gpt-6-sol", "GPT-6 Sol"}, {"gpt-5.6-sol", "GPT-5.6 Sol"}, {"gpt-5.6-terra", "GPT-5.6 Terra"},
			{"gpt-5.6-luna", "GPT-5.6 Luna"}, {"gpt-5.5", "GPT-5.5"},
		}),
		Small: "gpt-6-luna",
		ways: []way{
			{Codex, func(c Computer) bool { return c.Keys[account.OpenAI] || c.codexSignedIn() }, asIs},
			{Pi, hasKey(account.OpenAI), func(m string) string { return "openai/" + orDefault(m, "gpt-5.5") }},
			{Topos, hasKey(account.OpenAI), func(m string) string { return "openai/" + orDefault(m, openAIDefault) }},
		},
	},
	{
		Account: account.Grok, Label: "Grok Build",
		Models: models([][2]string{{"grok-4.6", "Grok 4.6"}}, [][2]string{{"grok-4.5", "Grok 4.5"}}),
		ways:   []way{{Grok, func(Computer) bool { return true }, asIs}}, // it has a sign-in of its own too
	},
	{
		Account: account.Others, Label: "Other providers",
		ways: []way{
			{OpenCode, func(Computer) bool { return true }, asIs},
			{Pi, func(Computer) bool { return true }, asIs},
		},
	},
}

// openAIDefault is what Topos takes when nobody has chosen a model of OpenAI.
const openAIDefault = "gpt-6.2-sol"

func asIs(m string) string { return m }

func orDefault(m, other string) string {
	if m == "" {
		return other
	}
	return m
}

func hasKey(a account.ID) func(Computer) bool {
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

func providerOf(a account.ID) (Provider, bool) {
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
	p, _ := providerOf(a)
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

// isRunBy reports whether a harness runs the models of an account.
func (p Provider) isRunBy(id ID) bool {
	return slices.ContainsFunc(p.ways, func(w way) bool { return w.id == id })
}

// keyOnly reports whether nothing but a key gets in to an account: no program of it has a
// sign-in.
func (p Provider) keyOnly() bool { return p.Lists }

// Names of models tell whose they are, also of one that came out after this version.
var (
	claudeNames = regexp.MustCompile(`^(claude\b|(opus|sonnet|haiku|fable|opusplan)(\[.*\])?$)`)
	openAINames = regexp.MustCompile(`^(gpt|chatgpt|codex|o\d)`)
	grokNames   = regexp.MustCompile(`^(grok|composer)\b`)
)

// pin stands behind the name of a harness that was chosen with its model.
const pin = ":"

// pinned reads a choice that names its harness, as harness:model or as harness: for the model
// that the harness takes. Names of models can have the sign too, as qwen3:32b has, so it counts
// only behind the ID of a harness.
func pinned(choice string) (Choice, bool) {
	name, model, has := strings.Cut(choice, pin)
	id, known := ParseID(name)
	if !has || !known {
		return Choice{}, false
	}
	return Choice{Harness: id, Model: strings.TrimSpace(model)}, true
}

// AccountOf reads the choice of a person: the name of an account, of a model, or both as
// account/model, or a harness with a model as harness:model. It returns the model without what
// stands before it, which is empty for the default one. A name that says nothing about its
// account belongs to that of the default model, and then ok is false.
func AccountOf(choice string) (a account.ID, model string, ok bool) {
	choice = strings.TrimSpace(choice)
	if named, ok := pinned(choice); ok {
		a, _ := accountOf(named.Harness)
		return a, named.Model, true
	}
	if maker, name, both := strings.Cut(choice, "/"); both {
		if a := account.Named(maker); a != account.Others {
			if _, known := providerOf(a); known {
				return a, name, true
			}
		}
		return account.Others, choice, true // provider/model, as OpenCode and Pi call them
	}
	if a := account.Named(choice); choice != "" {
		if _, known := providerOf(a); known {
			return a, "", true
		}
	}
	switch name := strings.ToLower(choice); {
	case claudeNames.MatchString(name):
		return account.Claude, choice, true
	case openAINames.MatchString(name):
		return account.OpenAI, choice, true
	case grokNames.MatchString(name):
		return account.Grok, choice, true
	}
	return "", choice, false
}
