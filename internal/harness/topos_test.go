// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/v2"
	"reflect"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestToposLaunch checks that the program gets the whole request on its input.
func TestToposLaunch(t *testing.T) {
	t.Parallel()
	want := Request{Prompt: "hi", Cwd: "/w", Model: "anthropic/claude-opus-5-6", Sessions: "/s", SessionID: "ses_1", Permission: PermissionLook, Writable: []string{"/x"}}
	argv, input := launch(t, toposHarness{}, want)
	var got Request
	if err := json.UnmarshalRead(input, &got, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(argv, []string{BuiltInCommand}) || !reflect.DeepEqual(got, want) {
		t.Errorf("%q with %+v, want %+v", argv, got, want)
	}
	if _, err := (toposHarness{}).Launch(Request{Prompt: "hi"}); err == nil {
		t.Error("it was started without a folder for its conversations")
	}
}

// TestToposModel checks that a model gets its account when only Topos was named.
func TestToposModel(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"":                                  "",
		"opus":                              "anthropic/claude-opus-5-6",
		"claude-sonnet-4-6":                 "anthropic/claude-sonnet-4-6",
		"gpt-6-sol":                         "openai/gpt-6-sol",
		"anthropic/claude-opus-5-6":         "anthropic/claude-opus-5-6",
		"latere/anthropic/claude-haiku-5.5": "latere/anthropic/claude-haiku-5.5",
		"google/gemini-3.8-flash":           "latere/google/gemini-3.8-flash",
		"house-model":                       "house-model",
	} {
		if got := toposModel(name); got != want {
			t.Errorf("toposModel(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestToposSaysWhy checks that a run says itself why it has failed, whatever its words are.
func TestToposSaysWhy(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]Reason{
		`{"kind":"error","text":"no","subtype":"account_limit"}`:       ReasonLimit,
		`{"kind":"error","text":"no","subtype":"session_lost"}`:        ReasonSessionLost,
		`{"kind":"error","text":"no","subtype":"no_key"}`:              ReasonNoKey,
		`{"kind":"error","text":"The test did hit the limit of 10s."}`: ReasonOther,
	} {
		out, _ := tell(t, Topos, line+"\n")
		if got := out.Reason("rate limit"); got != want || !out.Failed {
			t.Errorf("%s: the reason is %d, want %d", line, got, want)
		}
	}
}

// TestBuiltInIsFoundOnlyWhereItWasNamed checks that no other program of the name is taken.
func TestBuiltInIsFoundOnlyWhereItWasNamed(t *testing.T) {
	t.Parallel()
	if at, err := (Binaries{}).Find(BuiltIn()); err == nil {
		t.Errorf("found at %s", at)
	}
}

// TestOffers checks what a person can choose of an account that lists its models.
func TestOffers(t *testing.T) {
	t.Parallel()
	c := Computer{Offers: map[account.ID][]string{account.Latere: {
		"qwen/qwen3.8-27b", "openai/gpt-6-sol", "openai/gpt-6.1-sol", "anthropic/claude-opus-5.6", "anthropic/claude-opus-5", "anthropic/claude-sonnet-4-5-20250929",
	}}}
	p, _ := providerOf(account.Latere)
	want := []Model{
		{ID: "latere/anthropic/claude-opus-5.6", Label: "Opus 5.6"},
		{ID: "latere/anthropic/claude-sonnet-4-5-20250929", Label: "Sonnet 4.5"},
		{ID: "latere/openai/gpt-6.1-sol", Label: "GPT-6.1 Sol"},
		{ID: "latere/anthropic/claude-opus-5", Label: "Opus 5", Older: true},
		{ID: "latere/openai/gpt-6-sol", Label: "GPT-6 Sol", Older: true},
		{ID: "latere/qwen/qwen3.8-27b", Label: "qwen/qwen3.8-27b", Older: true},
	}
	if got := c.ModelsOf(p); !slices.Equal(got, want) {
		t.Errorf("offers %+v, want %+v", got, want)
	}
	if got := c.ModelsOf(providers[1]); !slices.Equal(got, claudeModels) {
		t.Errorf("Claude offers %+v", got)
	}
}
