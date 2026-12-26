// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// settingsOf reads an env file with these lines, on a computer with claude and codex.
func settingsOf(t *testing.T, lines ...string) Config {
	t.Helper()
	dir := t.TempDir()
	for name, setting := range map[string]string{"claude": "WALLFACER_HOST_CLAUDE_BINARY", "codex": "WALLFACER_HOST_CODEX_BINARY"} {
		at := filepath.Join(dir, name)
		if err := os.WriteFile(at, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, setting+"="+at)
	}
	file := filepath.Join(dir, ".env")
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestWhatAnActivityRunsOn(t *testing.T) {
	const key = "OPENAI_API_KEY=k"
	for name, tc := range map[string]struct {
		settings                  []string
		work, test, title, commit harness.Pick
	}{
		"nothing is set": {
			work: harness.Pick{Harness: "claude"}, test: harness.Pick{Harness: "claude"},
			title: harness.Pick{Harness: "claude"}, commit: harness.Pick{Harness: "claude"},
		},
		"one model for everything": {
			settings: []string{key, "WALLFACER_MODEL=gpt-5"},
			work:     harness.Pick{Harness: "codex", Model: "gpt-5"}, test: harness.Pick{Harness: "codex", Model: "gpt-5"},
			title: harness.Pick{Harness: "codex", Model: "gpt-5"}, commit: harness.Pick{Harness: "codex", Model: "gpt-5"},
		},
		"one for each": {
			settings: []string{key, "WALLFACER_MODEL=opus", "WALLFACER_TEST_MODEL=openai", "WALLFACER_SMALL_MODEL=haiku"},
			work:     harness.Pick{Harness: "claude", Model: "opus"}, test: harness.Pick{Harness: "codex"},
			title: harness.Pick{Harness: "claude", Model: "haiku"}, commit: harness.Pick{Harness: "claude", Model: "haiku"},
		},
		"the names of earlier versions": {
			settings: []string{key, "WALLFACER_DEFAULT_SANDBOX=codex", "WALLFACER_SANDBOX_TESTING=claude", "CLAUDE_DEFAULT_MODEL=sonnet", "CODEX_DEFAULT_MODEL=gpt-5", "CODEX_TITLE_MODEL=gpt-5-mini"},
			work:     harness.Pick{Harness: "codex", Model: "gpt-5"}, test: harness.Pick{Harness: "claude", Model: "sonnet"},
			title: harness.Pick{Harness: "codex", Model: "gpt-5-mini"}, commit: harness.Pick{Harness: "codex", Model: "gpt-5"},
		},
		"a model replaces the names of earlier versions": {
			settings: []string{key, "WALLFACER_MODEL=opus", "WALLFACER_TEST_MODEL=sonnet", "WALLFACER_DEFAULT_SANDBOX=codex", "WALLFACER_SANDBOX_IMPLEMENTATION=codex", "WALLFACER_SANDBOX_TESTING=codex"},
			work:     harness.Pick{Harness: "claude", Model: "opus"}, test: harness.Pick{Harness: "claude", Model: "sonnet"},
			title: harness.Pick{Harness: "claude", Model: "opus"}, commit: harness.Pick{Harness: "claude", Model: "opus"},
		},
		"a name that this version does not know": {
			settings: []string{"WALLFACER_DEFAULT_SANDBOX=gone", "WALLFACER_SANDBOX_TITLE=gone"},
			work:     harness.Pick{Harness: "claude"}, test: harness.Pick{Harness: "claude"},
			title: harness.Pick{Harness: "claude"}, commit: harness.Pick{Harness: "claude"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := settingsOf(t, tc.settings...)
			for activity, want := range map[store.SandboxActivity]harness.Pick{
				store.SandboxActivityImplementation: tc.work, store.SandboxActivityTesting: tc.test,
				store.SandboxActivityTitle: tc.title, store.SandboxActivityCommitMessage: tc.commit,
			} {
				got, err := cfg.Computer().For(cfg.ChoiceFor(activity), harness.Need{Small: activity == store.SandboxActivityTitle})
				if err != nil || got != want {
					t.Errorf("%s runs on %+v, %v; want %+v", activity, got, err, want)
				}
			}
		})
	}
}

// A model that is cleared leaves the choice to this version, not to an earlier one.
func TestUpdate_AModelTakesTheOlderSettingsOut(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	const older = "WALLFACER_DEFAULT_SANDBOX=codex\nWALLFACER_SANDBOX_IMPLEMENTATION=codex\nWALLFACER_SANDBOX_TESTING=codex\nWALLFACER_SANDBOX_TITLE=codex\nCLAUDE_TITLE_MODEL=haiku\nCLAUDE_DEFAULT_MODEL=opus\n"
	if err := os.WriteFile(file, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	keys := func() string {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(raw)), " ")
	}
	for _, step := range []struct {
		change Updates
		want   string
	}{
		{Updates{Model: new("sonnet")}, "WALLFACER_SANDBOX_TESTING=codex WALLFACER_SANDBOX_TITLE=codex CLAUDE_TITLE_MODEL=haiku CLAUDE_DEFAULT_MODEL=opus WALLFACER_MODEL=sonnet"},
		{Updates{SmallModel: new("haiku")}, "WALLFACER_SANDBOX_TESTING=codex CLAUDE_DEFAULT_MODEL=opus WALLFACER_MODEL=sonnet WALLFACER_SMALL_MODEL=haiku"},
		{Updates{TestModel: new(""), Model: new("")}, "CLAUDE_DEFAULT_MODEL=opus WALLFACER_SMALL_MODEL=haiku"},
	} {
		if err := Update(file, step.change); err != nil {
			t.Fatal(err)
		}
		if got := keys(); got != step.want {
			t.Errorf("the settings are\n%s\nwant\n%s", got, step.want)
		}
	}
}
