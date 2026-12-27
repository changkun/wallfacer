// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"errors"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
)

// TestOnly_AnotherAccountTakesThePlace asks for models that may not be used.
func TestOnly_AnotherAccountTakesThePlace(t *testing.T) {
	work := Need{Works: true, Turns: true}
	for name, tc := range map[string]struct {
		only     []account.ID
		standard Choice
		chosen   Choice
		need     Need
		want     Pick
	}{
		"a model of an account that may be used":  {only: []account.ID{account.Claude}, chosen: Choice{Model: "sonnet"}, need: work, want: Pick{Claude, "sonnet"}},
		"a model of another":                      {only: []account.ID{account.Claude}, chosen: Choice{Model: "gpt-5"}, need: work, want: Pick{Claude, ""}},
		"the harness of another":                  {only: []account.ID{account.OpenAI}, chosen: Choice{Harness: Claude}, need: work, want: Pick{Codex, ""}},
		"a default of another":                    {only: []account.ID{account.OpenAI}, standard: Choice{Model: "opus"}, need: work, want: Pick{Codex, ""}},
		"a default harness of another":            {only: []account.ID{account.OpenAI}, standard: Choice{Harness: Claude}, need: work, want: Pick{Codex, ""}},
		"a name that says nothing":                {only: []account.ID{account.OpenAI}, chosen: Choice{Model: "house-model"}, need: work, want: Pick{Codex, "house-model"}},
		"the first that is ready, not the first":  {only: []account.ID{account.Cursor, account.OpenAI}, chosen: Choice{Model: "opus"}, need: work, want: Pick{Codex, ""}},
		"the smaller model of the one that takes": {only: []account.ID{account.OpenAI}, chosen: Choice{Model: "opus"}, need: Need{Small: true}, want: Pick{Codex, "gpt-5-mini"}},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, Claude, Codex)
			c.Keys[account.OpenAI], c.Small[account.OpenAI] = true, "gpt-5-mini"
			c.Only, c.Default = tc.only, tc.standard
			got, err := c.For(tc.chosen, tc.need)
			if err != nil || got != tc.want {
				t.Errorf("runs on %+v (%v), want %+v", got, err, tc.want)
			}
			if err := c.Allows(got); err != nil {
				t.Errorf("what was chosen may not be used: %v", err)
			}
		})
	}
}

// TestOnly_NothingElse finds no way around: not at a limit, not for a conversation that has
// begun, and not when nothing that may be used is ready.
func TestOnly_NothingElse(t *testing.T) {
	c := computerWith(t, Claude, Codex, Pi)
	c.Keys[account.OpenAI] = true
	work := Need{Works: true}
	if _, _, _, ok := c.Relief(Pick{Harness: Claude}, work); !ok {
		t.Fatal("OpenAI does not take over for Claude")
	}
	c.Only = []account.ID{account.Claude}
	if _, _, to, ok := c.Relief(Pick{Harness: Claude}, work); ok {
		t.Errorf("%+v takes over", to)
	}
	var refused *NotAllowedError
	if _, err := c.Stay(Codex, Choice{}, work); !errors.As(err, &refused) || !strings.HasPrefix(err.Error(), "OpenAI may not be used") {
		t.Errorf("a conversation goes on with OpenAI: %v", err)
	}
	if on, err := c.Stay(Claude, Choice{Model: "gpt-5"}, work); err != nil || on.Harness != Claude {
		t.Errorf("a conversation does not go on with Claude: %+v, %v", on, err)
	}
	for pick, allowed := range map[Pick]bool{
		{Claude, "opus"}: true, {Codex, "gpt-5"}: false,
		{Pi, "anthropic/claude-opus-5-6"}: true, {Pi, "openai/gpt-5"}: false, {Pi, ""}: false,
	} {
		if err := c.Allows(pick); (err == nil) != allowed {
			t.Errorf("%+v: %v, want allowed: %t", pick, err, allowed)
		}
	}
	if from, instead := c.Instead(Choice{Model: "gpt-5"}); !instead || from.Account != account.OpenAI {
		t.Errorf("another account does not take the place of %+v: %t", from, instead)
	}
	c.Default = Choice{Model: "gpt-5"}
	if got := c.Standard(); got != "claude" {
		t.Errorf("the default is %q", got)
	}

	c.Only = []account.ID{account.Cursor}
	on, err := c.For(Choice{Model: "opus"}, work)
	var missing *NotReadyError
	if on.Harness != Cursor || !errors.As(err, &missing) || missing.Account.Account != account.Cursor {
		t.Errorf("runs on %+v: %v", on, err)
	}
	if err := c.Allows(c.Fleet(Choice{})); !errors.As(err, &refused) || refused.Account.Account != account.Claude {
		t.Errorf("a fleet runs on Claude: %v", err)
	}
}
