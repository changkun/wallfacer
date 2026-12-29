// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Settings that this version does not have any more.
const (
	oldWindow      = "WALLFACER_PLANNING_WINDOW_DAYS"
	oldPush        = "WALLFACER_AUTO_PUSH" // of all workspaces
	oldPushAfter   = "WALLFACER_AUTO_PUSH_THRESHOLD"
	oldProgram     = "WALLFACER_DEFAULT_SANDBOX"
	oldWorks       = "WALLFACER_SANDBOX_IMPLEMENTATION"
	oldTests       = "WALLFACER_SANDBOX_TESTING"
	oldTestModel   = "WALLFACER_TEST_MODEL"
	oldTestLimit   = "WALLFACER_MAX_TEST_PARALLEL"
	oldTitles      = "WALLFACER_SANDBOX_TITLE"
	oldOversight   = "WALLFACER_SANDBOX_OVERSIGHT"
	oldCommits     = "WALLFACER_SANDBOX_COMMIT_MESSAGE"
	oldClaudeSmall = "CLAUDE_TITLE_MODEL"
	oldOpenAISmall = "CODEX_TITLE_MODEL"
	oldSummaries   = "WALLFACER_OVERSIGHT_INTERVAL" // minutes between two of a task that ran
)

var earlierSettings = map[string]bool{
	oldWindow: true, oldPush: true, oldPushAfter: true, oldProgram: true, oldWorks: true, oldTests: true, oldTestModel: true, oldTestLimit: true,
	oldCritics: true, oldRounds: true, oldTokens: true,
	oldTitles: true, oldOversight: true, oldCommits: true, oldClaudeSmall: true, oldOpenAISmall: true, oldSummaries: true,
}

// The template of a first version had a word in the place of a token.
const (
	claudeToken = "CLAUDE_CODE_OAUTH_TOKEN"
	noToken     = "your-oauth-token-here"
)

// Until version 0.8 a sign-in with OpenAI wrote its access token in the place of an API key.
const openAIKey, openAIAddress = "OPENAI_API_KEY", "OPENAI_BASE_URL"

// isAccessToken tells one from a key. A key for another address can have the same form.
func isAccessToken(key, address string) bool {
	return address == "" && strings.HasPrefix(key, "eyJ") && strings.Count(key, ".") == 2
}

// earlierLines divides the env file into the lines with settings of earlier versions and the
// others.
func (m *migration) earlierLines() (earlier, others []byte, err error) {
	raw, err := wholefile.Read(m.EnvFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read the settings: %w", err)
	}
	address := dotenv.Parse(raw)[openAIAddress]
	for line := range bytes.Lines(raw) {
		name, value, _ := dotenv.ParseLine(string(line))
		if earlierSettings[name] || name == claudeToken && value == noToken || name == openAIKey && isAccessToken(value, address) {
			earlier = append(earlier, line...)
		} else {
			others = append(others, line...)
		}
	}
	return earlier, others, nil
}

func (m *migration) hasEarlierSettings() (bool, error) {
	lines, _, err := m.earlierLines()
	return len(lines) > 0, err
}

// convertSettings gives the settings their present names. One that has been chosen under its
// present name already counts.
func (m *migration) convertSettings() error {
	lines, others, err := m.earlierLines()
	if err != nil {
		return err
	}
	// The rest of the file can be keys, so only these lines are kept.
	kept, err := m.config.placeFor(m.EnvFile)
	if err != nil {
		return err
	}
	if err := wholefile.Write(kept, lines, 0o600); err != nil {
		return err
	}
	was, present := dotenv.Parse(lines), dotenv.Parse(others)
	if was[oldPush] == "true" {
		if err := m.pushEach(); err != nil {
			return err
		}
	}
	changes := map[string]string{}
	for name := range was {
		changes[name] = present[name] // another line can have a token or a key that is one
	}
	if _, chosen := present["WALLFACER_AGENT_SESSION_WINDOW_DAYS"]; !chosen {
		changes["WALLFACER_AGENT_SESSION_WINDOW_DAYS"] = was[oldWindow]
	}
	model := cmp.Or(present["WALLFACER_MODEL"], accountOf(was[oldWorks]), accountOf(was[oldProgram]))
	changes["WALLFACER_MODEL"] = model
	// Whoever had others test the work has them review it now.
	changes["WALLFACER_REVIEW_MODEL"] = cmp.Or(present["WALLFACER_REVIEW_MODEL"], was[oldTestModel], accountOf(was[oldTests]))
	changes["WALLFACER_MAX_CHECKS"] = cmp.Or(present["WALLFACER_MAX_CHECKS"], was[oldTestLimit])
	changes["WALLFACER_SMALL_MODEL"] = present["WALLFACER_SMALL_MODEL"]
	if changes["WALLFACER_SMALL_MODEL"] == "" {
		if changes["WALLFACER_SMALL_MODEL"], err = m.smallModel(was, model); err != nil {
			return err
		}
	}
	return envconfig.Set(m.EnvFile, changes)
}

// accountOf returns the account whose models a program runs, as a choice of a model. A program
// that this version does not know was no choice before either.
func accountOf(program string) string {
	id, ok := harness.ParseID(program)
	if !ok {
		return ""
	}
	return harness.Choice{Harness: id}.Named()
}

// smallModel returns the model for titles, summaries and commit messages. Each of them could
// have a program, and each account a small model; there is one model for all of them now.
func (m *migration) smallModel(was map[string]string, model string) (string, error) {
	small := map[account.ID]string{account.Claude: was[oldClaudeSmall], account.OpenAI: was[oldOpenAISmall]}
	for _, name := range []string{oldTitles, oldOversight, oldCommits} {
		if id, ok := harness.ParseID(was[name]); ok {
			return harness.Choice{Harness: id, Model: small[account.ID(accountOf(was[name]))]}.Named(), nil
		}
	}
	// Without a program, the small model of the account counted that agents use.
	settings, err := envconfig.Parse(m.EnvFile)
	if err != nil {
		return "", fmt.Errorf("read the settings: %w", err)
	}
	settings.Model = model
	used := settings.Computer().Account()
	for _, p := range harness.Providers() {
		if p.Account == used && small[used] != "" {
			return harness.Choice{Harness: p.Harnesses()[0], Model: small[used]}.Named(), nil
		}
	}
	return "", nil
}

// wrongInKeyring returns the settings whose place in the keyring of the system holds no secret
// of theirs, with nothing as their value.
func (m *migration) wrongInKeyring() (map[string]string, error) {
	settings, err := envconfig.Parse(m.EnvFile)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, envconfig.ErrSecretStore) {
		return nil, nil // no agent starts while a keyring is locked, and the next start looks again
	}
	if err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}
	wrong := map[string]string{}
	if settings.SecretStore != "keyring" {
		return wrong, nil // the lines of the file are looked at one by one
	}
	if isAccessToken(settings.OpenAIAPIKey, settings.OpenAIBaseURL) {
		wrong[openAIKey] = ""
	}
	if settings.OAuthToken == noToken {
		wrong[claudeToken] = ""
	}
	return wrong, nil
}

func (m *migration) isWrongInKeyring() (bool, error) {
	wrong, err := m.wrongInKeyring()
	return len(wrong) > 0, err
}

// cleanKeyring keeps nothing of what it takes out: whoever uses the keyring has chosen that no
// secret is in a file.
func (m *migration) cleanKeyring() error {
	wrong, err := m.wrongInKeyring()
	if err != nil {
		return err
	}
	return envconfig.Set(m.EnvFile, wrong)
}

func (m *migration) serverFile() string { return filepath.Join(filepath.Dir(m.EnvFile), "server.json") }

// oneServer returns the organization that this computer has joined with version 0.8, which
// knew only one, and nil when there is none. A file that cannot be read is none either:
// signing out deletes it.
func (m *migration) oneServer() (*record, error) {
	raw, err := wholefile.Read(m.serverFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read which organization this computer has joined: %w", err)
	}
	one, err := parse(raw, &struct{}{})
	if err != nil {
		return nil, nil //nolint:nilerr // a list, which is the present form, or damaged
	}
	return one, nil
}

func (m *migration) hasOneServer() (bool, error) {
	one, err := m.oneServer()
	return one != nil, err
}

func (m *migration) convertServer() error {
	one, err := m.oneServer()
	if err != nil {
		return err
	}
	one.set("secret", "server") // the name of the token that is kept for it
	list, err := listOf([]*record{one})
	if err != nil {
		return err
	}
	return m.config.replace(m.serverFile(), list)
}
