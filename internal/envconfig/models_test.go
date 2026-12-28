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
		"the default one of an account": {
			settings: []string{key, "WALLFACER_MODEL=openai", "WALLFACER_TEST_MODEL=claude", "CODEX_DEFAULT_MODEL=gpt-5", "CLAUDE_DEFAULT_MODEL=sonnet"},
			work:     harness.Pick{Harness: "codex", Model: "gpt-5"}, test: harness.Pick{Harness: "claude", Model: "sonnet"},
			title: harness.Pick{Harness: "codex", Model: "gpt-5"}, commit: harness.Pick{Harness: "codex", Model: "gpt-5"},
		},
		"one for each": {
			settings: []string{key, "WALLFACER_MODEL=opus", "WALLFACER_TEST_MODEL=openai", "WALLFACER_SMALL_MODEL=haiku"},
			work:     harness.Pick{Harness: "claude", Model: "opus"}, test: harness.Pick{Harness: "codex"},
			title: harness.Pick{Harness: "claude", Model: "haiku"}, commit: harness.Pick{Harness: "claude", Model: "haiku"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := settingsOf(t, tc.settings...)
			for activity, want := range map[store.SandboxActivity]harness.Pick{
				store.SandboxActivityImplementation: tc.work, store.SandboxActivityTesting: tc.test,
				store.SandboxActivityTitle: tc.title, store.SandboxActivityCommitMessage: tc.commit,
			} {
				got, err := cfg.Computer().For(cfg.ChoiceFor(activity), harness.Need{})
				if err != nil || got != want {
					t.Errorf("%s runs on %+v, %v; want %+v", activity, got, err, want)
				}
			}
		})
	}
}
