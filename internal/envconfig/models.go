// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"cmp"
	"os"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// Computer returns what decides which models agents can use here. Without a home folder no
// harness is signed in.
func (c Config) Computer() harness.Computer {
	home, _ := os.UserHomeDir()
	return harness.Computer{
		Binaries: c.Binaries, Home: home,
		Keys: map[account.ID]bool{
			account.Claude: c.APIKey != "",
			account.OpenAI: c.OpenAIAPIKey != "",
		},
		Models: map[account.ID]string{
			account.Claude: c.DefaultModel,
			account.OpenAI: c.CodexDefaultModel,
		},
		Elsewhere: c.elsewhere(),
		Default:   c.Model,
	}
}

// elsewhere returns the accounts whose agents get an address that is not of the provider. An
// agent takes one from the shell of the server when the settings have none.
func (c Config) elsewhere() map[account.ID]bool {
	all := map[account.ID]bool{}
	for a, address := range map[account.ID]string{account.Claude: c.BaseURL, account.OpenAI: c.OpenAIBaseURL} {
		id, _ := harness.SignsIn(a)
		login, _ := harness.LoginOf(id)
		all[a] = login.IsElsewhere(cmp.Or(address, os.Getenv(login.Address)))
	}
	return all
}

// IsSmall reports whether an activity is so little that a small model does it.
func IsSmall(activity store.SandboxActivity) bool {
	switch activity {
	case store.SandboxActivityTitle, store.SandboxActivityOversight, store.SandboxActivityOversightTest, store.SandboxActivityCommitMessage:
		return true
	}
	return false
}

// ChoiceFor returns what the settings have for an activity, and nothing for one that
// follows the default or that is small and has no model of its own.
func (c Config) ChoiceFor(activity store.SandboxActivity) harness.Choice {
	switch {
	case activity == store.SandboxActivityTesting:
		return harness.Choice{Model: c.ReviewModel}
	case IsSmall(activity):
		return harness.Choice{Model: c.SmallModel}
	}
	return harness.Choice{Model: c.Model}
}
