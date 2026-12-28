// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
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
		Default: c.Model,
	}
}

// ChoiceFor returns what the settings have for an activity, and nothing for one that
// follows the default.
func (c Config) ChoiceFor(activity store.SandboxActivity) harness.Choice {
	switch activity {
	case store.SandboxActivityTesting:
		return harness.Choice{Model: c.TestModel}
	case store.SandboxActivityTitle, store.SandboxActivityOversight, store.SandboxActivityCommitMessage:
		return harness.Choice{Model: c.SmallModel}
	}
	return harness.Choice{Model: c.Model}
}
