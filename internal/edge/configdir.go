// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"os"

	"latere.ai/x/wallfacer/internal/logger"
)

// envTemplate is the first .env file. Everything in it can also be set on the page Settings.
const envTemplate = `# The settings of Wallfacer. The page Settings changes them as well.
#
# An agent uses the sign-in of the program of its account on this computer. A key
# is only needed for an account without one.

# Accounts
# --------
# Latere: a key made at platform.latere.ai. With it the models of many makers can
# be used, and no other program is needed.
# LATERE_API_KEY=

# Claude: a token from "claude setup-token", or an API key.
# CLAUDE_CODE_OAUTH_TOKEN=
# ANTHROPIC_API_KEY=
# Another address of the API, such as that of a gateway:
# ANTHROPIC_BASE_URL=

# OpenAI:
# OPENAI_API_KEY=
# OPENAI_BASE_URL=

# Cursor:
# CURSOR_API_KEY=

# Models
# ------
# What agents run on when nothing else was chosen. It is an account (latere,
# claude, openai, cursor), a model of it (opus), or both (openai/gpt-6.2-sol).
# WALLFACER_MODEL=
# For reviews, when that should be another one:
# WALLFACER_REVIEW_MODEL=
# For titles, summaries and commit messages, when that should not be the small
# model of the same account:
# WALLFACER_SMALL_MODEL=
`

// initConfigDir ensures the configuration directory exists and seeds the .env
// template file if it does not already exist.
func initConfigDir(configDir, envFile string) error {
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	if _, err := os.Stat(envFile); os.IsNotExist(err) {
		if err := os.WriteFile(envFile, []byte(envTemplate), 0600); err != nil {
			return fmt.Errorf("create env file: %w", err)
		}
		logger.Main.Info("created env file — the settings of the console are stored in it", "path", envFile)
	}
	return nil
}
