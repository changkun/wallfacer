// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"os"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// Computer returns what decides which models agents can use here. Without a home folder no
// harness is signed in.
func (c Config) Computer() harness.Computer {
	home, _ := os.UserHomeDir()
	return harness.Computer{
		Binaries: c.Binaries, Home: home,
		Keys: map[harness.Account]bool{
			harness.AccountClaude: c.APIKey != "",
			harness.AccountOpenAI: c.OpenAIAPIKey != "",
		},
		Models: map[harness.Account]string{
			harness.AccountClaude: c.DefaultModel,
			harness.AccountOpenAI: c.CodexDefaultModel,
		},
		Small: map[harness.Account]string{
			harness.AccountClaude: c.TitleModel,
			harness.AccountOpenAI: c.CodexTitleModel,
		},
		Default: c.standard(),
	}
}

// standard is what agents run on when neither they nor their activity have a choice.
func (c Config) standard() harness.Choice {
	if c.Model != "" {
		return harness.Choice{Model: c.Model}
	}
	return named(c.DefaultSandbox)
}

// ChoiceFor returns what the settings have for an activity, and nothing for one that
// follows the default. Settings of earlier versions name a harness for an activity. They
// hold until a model is chosen for it.
func (c Config) ChoiceFor(activity store.SandboxActivity) harness.Choice {
	chosen := c.Model
	switch activity {
	case store.SandboxActivityTesting:
		chosen = c.TestModel
	case store.SandboxActivityTitle, store.SandboxActivityOversight, store.SandboxActivityCommitMessage:
		chosen = c.SmallModel
	}
	if chosen != "" {
		return harness.Choice{Model: chosen}
	}
	return named(c.SandboxByActivity()[activity])
}

// named is the choice of a harness; the name of one that this version does not know is none.
func named(id harness.ID) harness.Choice {
	if !id.IsValid() {
		return harness.Choice{}
	}
	return harness.Choice{Harness: id}
}
