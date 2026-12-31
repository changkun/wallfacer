// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/account"
)

// TestFor_TheAgentAtLatere checks when it does some work: whoever is signed in and has no key gets
// it, but only for the work on tasks and in chats.
func TestFor_TheAgentAtLatere(t *testing.T) {
	work, ready := Need{Works: true}, Hosted{Ready: true}
	const others = "The agent of latere.ai works on tasks and in chats only. Connect another account in Settings › Models."
	for name, tc := range map[string]struct {
		has     []ID
		keys    []account.ID
		hosted  Hosted
		models  map[account.ID]string
		choice  Choice
		need    Need
		want    Pick
		problem string
	}{
		"nothing chosen":                  {has: []ID{Topos}, hosted: ready, need: work, want: Pick{Topos, "latere/thorough"}},
		"nothing chosen, and Claude":      {has: []ID{Claude, Topos}, hosted: ready, need: work, want: Pick{Claude, ""}},
		"nothing chosen, and only Grok":   {has: []ID{Grok, Topos}, hosted: ready, need: work, want: Pick{Grok, ""}},
		"the account":                     {has: []ID{Claude, Topos}, hosted: ready, choice: Choice{Model: "latere"}, need: work, want: Pick{Topos, "latere/thorough"}},
		"a level":                         {has: []ID{Claude, Topos}, hosted: ready, choice: Choice{Model: "latere/sustained"}, need: work, want: Pick{Topos, "latere/sustained"}},
		"little work on a task":           {has: []ID{Topos}, hosted: ready, need: Need{Works: true, Small: true}, want: Pick{Topos, "latere/quick"}},
		"the harness":                     {has: []ID{Topos}, hosted: ready, choice: Choice{Harness: Topos}, need: work, want: Pick{Topos, "latere/thorough"}},
		"the harness and a level":         {has: []ID{Topos}, hosted: ready, choice: Choice{"latere/quick", Topos}, need: work, want: Pick{Topos, "latere/quick"}},
		"the harness with another key":    {has: []ID{Topos}, keys: []account.ID{account.OpenAI}, hosted: ready, choice: Choice{Harness: Topos}, need: work, want: Pick{Topos, ""}},
		"the account with a key":          {has: []ID{Topos}, keys: []account.ID{account.Latere}, hosted: ready, choice: Choice{Model: "latere"}, need: work, want: Pick{Topos, "latere/"}},
		"a level with a key":              {has: []ID{Topos}, keys: []account.ID{account.Latere}, hosted: ready, choice: Choice{Model: "latere/quick"}, need: work, want: Pick{Topos, "latere/quick"}},
		"a level for a title, and a key":  {has: []ID{Topos}, keys: []account.ID{account.Latere}, hosted: ready, choice: Choice{Model: "latere/quick"}, need: Need{Toolless: true, Apart: true, Small: true}, want: Pick{Topos, "latere/anthropic/claude-haiku"}},
		"a level for an answer, a key":    {has: []ID{Topos}, keys: []account.ID{account.Latere}, hosted: ready, choice: Choice{Model: "latere/quick"}, need: Need{Toolless: true}, want: Pick{Topos, "latere/anthropic/claude-haiku"}},
		"the account for a title, Claude": {has: []ID{Claude, Topos}, hosted: ready, choice: Choice{Model: "latere"}, need: Need{Toolless: true, Small: true}, want: Pick{Claude, "haiku"}},
		"files made for it, and Claude":   {has: []ID{Claude, Topos}, hosted: ready, choice: Choice{Model: "latere"}, need: Need{Apart: true}, want: Pick{Claude, ""}},
		"a title, and nothing else":       {has: []ID{Topos}, hosted: ready, need: Need{Toolless: true, Small: true}, want: Pick{Topos, "latere/"}, problem: others},
		"the harness for files, no key":   {has: []ID{Claude, Topos}, hosted: ready, choice: Choice{Harness: Topos}, need: Need{Apart: true}, want: Pick{Claude, ""}},
		"the harness and nothing else":    {has: []ID{Topos}, hosted: ready, choice: Choice{"latere/quick", Topos}, need: Need{Apart: true}, want: Pick{Topos, "latere/"}, problem: others},
		"a model that needs a key": {
			has: []ID{Topos}, hosted: ready, choice: Choice{Model: "latere/anthropic/claude-opus-5.6"}, need: work,
			want: Pick{Topos, "latere/anthropic/claude-opus-5.6"}, problem: "Latere is not connected. Sign in or add an API key in Settings › Models.",
		},
		"nobody is signed in": {
			has: []ID{Topos}, choice: Choice{Model: "latere/quick"}, need: work,
			want: Pick{Topos, "latere/quick"}, problem: "Latere is not connected. Sign in or add an API key in Settings › Models.",
		},
		"not connected": {
			has: []ID{Topos}, hosted: Hosted{Missing: "This computer is not connected.", Command: "connect it"}, need: work,
			want: Pick{Topos, "latere/thorough"}, problem: "This computer is not connected. Run connect it in a terminal.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, tc.has...)
			for _, a := range tc.keys {
				c.Keys[a] = true
			}
			c.Hosted = tc.hosted
			got, err := c.For(tc.choice, tc.need)
			problem := ""
			if err != nil {
				problem = err.Error()
			}
			if got != tc.want || problem != tc.problem {
				t.Errorf("For = %+v, %q; want %+v, %q", got, problem, tc.want, tc.problem)
			}
		})
	}
}

// A rule of the organization also counts for the account that takes the place of the agent.
func TestFor_AnotherAccountThatIsAllowed(t *testing.T) {
	c := computerWith(t, Claude, Codex, Topos)
	c.Keys[account.OpenAI], c.Hosted, c.Only = true, Hosted{Ready: true}, []account.ID{account.Latere, account.OpenAI}
	if got, err := c.For(Choice{Model: "latere/quick"}, Need{Toolless: true}); err != nil || !strings.HasPrefix(got.Model, "openai/") {
		t.Errorf("For = %+v, %v; want the account that the rules allow", got, err)
	}
}

// The levels can be chosen where they work, before the models that a key has.
func TestModelsOf_Levels(t *testing.T) {
	c := Computer{Offers: map[account.ID][]string{account.Latere: {"openai/gpt-6.1-sol"}}}
	p, _ := providerOf(account.Latere)
	for ready, want := range map[bool]string{false: "", true: "latere/quick Quick, latere/thorough Thorough, latere/sustained Sustained, "} {
		c.Hosted.Ready = ready
		var got []string
		for _, m := range c.ModelsOf(p) {
			got = append(got, m.ID+" "+m.Label)
		}
		if strings.Join(got, ", ") != want+"latere/openai/gpt-6.1-sol GPT-6.1 Sol" {
			t.Errorf("with the agent ready %v: %q", ready, got)
		}
	}
	if !slices.Equal(levels, []Model{{ID: "quick", Label: "Quick"}, {ID: "thorough", Label: "Thorough"}, {ID: "sustained", Label: "Sustained"}}) {
		t.Errorf("the levels are %+v, after they were listed", levels)
	}
}

// The agent at latere.ai is signed in for the person, so work of an organization is not for it,
// also when nothing else can do that. Whoever starts what For has picked asks Allows first.
func TestFor_WorkOfAnOrganization(t *testing.T) {
	work, personal := Need{Works: true}, "The agent of latere.ai works in personal workspaces only. Choose another model."
	for name, tc := range map[string]struct {
		has     []ID
		hosted  Hosted
		choice  Choice
		want    Pick
		problem string
		barred  bool
	}{
		"nothing chosen, and Claude": {has: []ID{Claude, Topos}, hosted: Hosted{Ready: true}, want: Pick{Claude, ""}},
		"nothing chosen":             {has: []ID{Topos}, hosted: Hosted{Ready: true}, want: Pick{Topos, "latere/thorough"}, problem: personal, barred: true},
		"a level":                    {has: []ID{Claude, Topos}, hosted: Hosted{Ready: true}, choice: Choice{Model: "latere/quick"}, want: Pick{Topos, "latere/quick"}, problem: personal, barred: true},
		"a level, not connected":     {has: []ID{Topos}, hosted: Hosted{Missing: "Not connected."}, choice: Choice{Model: "latere/quick"}, want: Pick{Topos, "latere/quick"}, problem: personal, barred: true},
		"nobody is signed in": {
			has: []ID{Topos}, choice: Choice{Model: "latere/quick"}, want: Pick{Topos, "latere/quick"},
			problem: "Latere is not connected. Sign in or add an API key in Settings › Models.", barred: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, tc.has...)
			c.Hosted, c.OfOrganization = tc.hosted, true
			got, err := c.For(tc.choice, work)
			problem := ""
			if err != nil {
				problem = err.Error()
			}
			if got != tc.want || problem != tc.problem {
				t.Errorf("For = %+v, %q; want %+v, %q", got, problem, tc.want, tc.problem)
			}
			if err := c.Allows(got); (err != nil) != tc.barred {
				t.Errorf("Allows(%+v) = %v", got, err)
			}
		})
	}
	c := computerWith(t, Topos)
	c.Hosted, c.OfOrganization = Hosted{Ready: true}, true
	if _, err := c.Stay(Topos, Choice{Model: "latere/quick"}); err == nil {
		t.Error("a conversation goes on there after its workspace was given to an organization")
	}
	if c.Keys[account.Latere] = true; c.Allows(Pick{Topos, "latere/anthropic/claude-opus-5.6"}) != nil {
		t.Error("a key may not be used")
	}
}

func TestLevelOf(t *testing.T) {
	t.Parallel()
	for model, want := range map[string]string{"latere/quick": "quick", "latere/anthropic/claude-opus-5": "", "openai/quick": "", "latere/": "", "quick": ""} {
		if got, is := LevelOf(model); is != (want != "") || is && got != want {
			t.Errorf("LevelOf(%q) = %q, %v", model, got, is)
		}
	}
}
