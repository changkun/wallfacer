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
	oldTitles      = "WALLFACER_SANDBOX_TITLE"
	oldOversight   = "WALLFACER_SANDBOX_OVERSIGHT"
	oldCommits     = "WALLFACER_SANDBOX_COMMIT_MESSAGE"
	oldClaudeSmall = "CLAUDE_TITLE_MODEL"
	oldOpenAISmall = "CODEX_TITLE_MODEL"
)

var earlierSettings = map[string]bool{
	oldWindow: true, oldPush: true, oldPushAfter: true, oldProgram: true, oldWorks: true, oldTests: true,
	oldTitles: true, oldOversight: true, oldCommits: true, oldClaudeSmall: true, oldOpenAISmall: true,
}

// earlierLines returns the lines of the env file with settings of earlier versions.
func (m *migration) earlierLines() ([]byte, error) {
	raw, err := wholefile.Read(m.EnvFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the settings: %w", err)
	}
	var lines []byte
	for line := range bytes.Lines(raw) {
		if name, _, ok := dotenv.ParseLine(string(line)); ok && earlierSettings[name] {
			lines = append(lines, line...)
		}
	}
	return lines, nil
}

func (m *migration) hasEarlierSettings() (bool, error) {
	lines, err := m.earlierLines()
	return len(lines) > 0, err
}

// convertSettings gives the settings their present names. One that has been chosen under its
// present name already counts.
func (m *migration) convertSettings() error {
	lines, err := m.earlierLines()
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
	was, present, err := m.readSettings(lines)
	if err != nil {
		return err
	}
	if was[oldPush] == "true" {
		if err := m.pushEach(); err != nil {
			return err
		}
	}
	changes := map[string]string{}
	for name := range was {
		changes[name] = ""
	}
	if _, chosen := present["WALLFACER_AGENT_SESSION_WINDOW_DAYS"]; !chosen {
		changes["WALLFACER_AGENT_SESSION_WINDOW_DAYS"] = was[oldWindow]
	}
	model := cmp.Or(present["WALLFACER_MODEL"], accountOf(was[oldWorks]), accountOf(was[oldProgram]))
	changes["WALLFACER_MODEL"] = model
	changes["WALLFACER_TEST_MODEL"] = cmp.Or(present["WALLFACER_TEST_MODEL"], accountOf(was[oldTests]))
	changes["WALLFACER_SMALL_MODEL"] = present["WALLFACER_SMALL_MODEL"]
	if changes["WALLFACER_SMALL_MODEL"] == "" {
		if changes["WALLFACER_SMALL_MODEL"], err = m.smallModel(was, model); err != nil {
			return err
		}
	}
	return envconfig.Set(m.EnvFile, changes)
}

// readSettings returns the settings of earlier versions and those of this one.
func (m *migration) readSettings(lines []byte) (was, present map[string]string, err error) {
	raw, err := wholefile.Read(m.EnvFile)
	return dotenv.Parse(lines), dotenv.Parse(raw), err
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
	if small[used] == "" {
		return "", nil
	}
	program := map[account.ID]harness.ID{account.Claude: harness.Claude, account.OpenAI: harness.Codex}[used]
	return harness.Choice{Harness: program, Model: small[used]}.Named(), nil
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
