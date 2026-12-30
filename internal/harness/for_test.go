// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/account"
)

// computerWith is a computer that has the programs of some harnesses, and no others.
func computerWith(t *testing.T, programs ...ID) Computer {
	t.Helper()
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("CODEX_HOME", "")
	c := Computer{Binaries: Binaries{}, Home: empty, Keys: map[account.ID]bool{}, Models: map[account.ID]string{}}
	for _, id := range programs {
		at := filepath.Join(t.TempDir(), string(id))
		if err := os.WriteFile(at, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		c.Binaries[id] = at
	}
	return c
}

// writeForCodex writes a file into the folder that codex has in that of the person.
func writeForCodex(t *testing.T, home, name, content string) {
	t.Helper()
	folder := filepath.Join(home, ".codex")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFor_WhatRunsAModel(t *testing.T) {
	work := Need{Works: true}
	for name, tc := range map[string]struct {
		has    []ID
		keys   []account.ID
		choice string
		need   Need
		want   Pick
	}{
		"a kind of Claude":                   {has: []ID{Claude}, choice: "opus", need: work, want: Pick{Claude, "opus"}},
		"a version of Claude":                {has: []ID{Claude}, choice: "claude-sonnet-5-6", need: work, want: Pick{Claude, "claude-sonnet-5-6"}},
		"a longer context":                   {has: []ID{Claude}, choice: "opus[1m]", need: work, want: Pick{Claude, "opus[1m]"}},
		"an account has a default model":     {has: []ID{Claude, Codex}, choice: "claude", need: work, want: Pick{Claude, ""}},
		"a model of OpenAI":                  {has: []ID{Claude, Codex}, keys: []account.ID{account.OpenAI}, choice: "gpt-5", need: work, want: Pick{Codex, "gpt-5"}},
		"a model with its account":           {has: []ID{Claude, Codex}, keys: []account.ID{account.OpenAI}, choice: "openai/my-own", need: work, want: Pick{Codex, "my-own"}},
		"Grok Build":                         {has: []ID{Claude, Grok}, choice: "grok/gpt-5", need: work, want: Pick{Grok, "gpt-5"}},
		"Grok Build by a model":              {has: []ID{Claude, Grok}, choice: "grok-4.7", need: work, want: Pick{Grok, "grok-4.7"}},
		"Grok Build by its earlier name":     {has: []ID{Claude, Grok}, choice: "cursor/composer", need: work, want: Pick{Grok, "composer"}},
		"another provider":                   {has: []ID{Claude, OpenCode, Pi}, choice: "groq/kimi-k2", need: work, want: Pick{OpenCode, "groq/kimi-k2"}},
		"another provider with Pi alone":     {has: []ID{Claude, Pi}, choice: "groq/kimi-k2", need: work, want: Pick{Pi, "groq/kimi-k2"}},
		"a harness by its name":              {has: []ID{Claude, OpenCode, Pi}, choice: "pi:openrouter/kimi-k3", need: work, want: Pick{Pi, "openrouter/kimi-k3"}},
		"the default model of a harness":     {has: []ID{Claude, OpenCode, Pi}, choice: " Pi: ", need: work, want: Pick{Pi, ""}},
		"a harness that comes first":         {has: []ID{Claude, OpenCode, Pi}, choice: "opencode:groq/kimi-k2", need: work, want: Pick{OpenCode, "groq/kimi-k2"}},
		"a harness of one account":           {has: []ID{Claude, Codex}, keys: []account.ID{account.OpenAI}, choice: "codex:house-model", need: work, want: Pick{Codex, "house-model"}},
		"a harness and a model with a colon": {has: []ID{OpenCode, Pi}, choice: "pi:ollama/qwen3:32b", need: work, want: Pick{Pi, "ollama/qwen3:32b"}},
		"a colon in the name of a model":     {has: []ID{Codex, OpenCode}, keys: []account.ID{account.OpenAI}, choice: "qwen3:32b", need: work, want: Pick{Codex, "qwen3:32b"}},
		"a colon behind a provider":          {has: []ID{OpenCode, Pi}, choice: "ollama/pi:32b", need: work, want: Pick{OpenCode, "ollama/pi:32b"}},
		"Claude with a key and Pi alone":     {has: []ID{Pi}, keys: []account.ID{account.Claude}, choice: "sonnet", need: work, want: Pick{Pi, "anthropic/claude-sonnet-5-6"}},
		"OpenAI with a key and Pi alone":     {has: []ID{Pi}, keys: []account.ID{account.OpenAI}, choice: "openai", need: work, want: Pick{Pi, "openai/gpt-5.5"}},
		"nothing chosen":                     {has: []ID{Claude, Codex}, keys: []account.ID{account.OpenAI}, need: work, want: Pick{Claude, ""}},
		"nothing chosen, only OpenAI":        {has: []ID{Codex}, keys: []account.ID{account.OpenAI}, need: work, want: Pick{Codex, ""}},
		"nothing chosen, only Pi":            {has: []ID{Pi}, need: work, want: Pick{Pi, ""}},
		"a name that says nothing":           {has: []ID{Codex}, keys: []account.ID{account.OpenAI}, choice: "house-model", need: work, want: Pick{Codex, "house-model"}},
		"a title with a key and no program":  {has: []ID{Topos}, keys: []account.ID{account.Claude}, choice: "haiku", want: Pick{Topos, "anthropic/claude-haiku-5-5"}},
		"OpenAI with a key, by its name":     {has: []ID{Topos}, keys: []account.ID{account.OpenAI}, choice: "topos:openai/gpt-6.2-sol", need: work, want: Pick{Topos, "openai/gpt-6.2-sol"}},
		"a program of others comes first":    {has: []ID{Topos, Pi}, keys: []account.ID{account.Claude}, choice: "haiku", need: work, want: Pick{Pi, "anthropic/claude-haiku-5-5"}},
		"a model of Latere":                  {has: []ID{Claude, Pi, Topos}, keys: []account.ID{account.Latere}, choice: "latere/anthropic/claude-opus-5.6", need: work, want: Pick{Topos, "latere/anthropic/claude-opus-5.6"}},
		"the default model of Latere":        {has: []ID{Claude, Topos}, keys: []account.ID{account.Latere}, choice: "latere", need: work, want: Pick{Topos, "latere/"}},
		"nothing chosen, Latere and Claude":  {has: []ID{Claude, Topos}, keys: []account.ID{account.Latere}, need: work, want: Pick{Claude, ""}},
		"nothing chosen, only Latere":        {has: []ID{Topos}, keys: []account.ID{account.Latere}, need: work, want: Pick{Topos, "latere/"}},
		"the agent of Wallfacer by its name": {has: []ID{Claude, Topos}, keys: []account.ID{account.Claude}, choice: "topos:opus", need: work, want: Pick{Topos, "anthropic/claude-opus-5-6"}},
		"an answer to text of strangers":     {has: []ID{Codex, Pi}, keys: []account.ID{account.OpenAI}, choice: "openai", need: Need{Toolless: true}, want: Pick{Pi, "openai/gpt-5.5"}},
		"only one that reads, for strangers": {has: []ID{Codex}, keys: []account.ID{account.OpenAI}, choice: "openai", need: Need{Toolless: true}, want: Pick{Codex, ""}},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, tc.has...)
			for _, a := range tc.keys {
				c.Keys[a] = true
			}
			got, err := c.For(Choice{Model: tc.choice}, tc.need)
			if err != nil || got != tc.want {
				t.Errorf("For(%q) = %+v, %v; want %+v", tc.choice, got, err, tc.want)
			}
		})
	}
}

// TestFor_LittleWork checks which model does work that is little when nobody has chosen one.
func TestFor_LittleWork(t *testing.T) {
	const own = "of the person's own"
	for name, tc := range map[string]struct {
		has       []ID
		standard  string // the default model
		models    map[account.ID]string
		elsewhere account.ID
		only      []account.ID
		choice    Choice
		want      Pick
	}{
		"the small one of the first account":     {has: []ID{Claude, Codex}, want: Pick{Claude, "haiku"}},
		"not the default one of the account":     {has: []ID{Claude}, models: map[account.ID]string{account.Claude: "opus"}, want: Pick{Claude, "haiku"}},
		"that of the account that does the work": {has: []ID{Claude, Codex}, standard: "gpt-5", want: Pick{Codex, "gpt-6-luna"}},
		"by the name that the harness has":       {has: []ID{Pi}, standard: "opus", want: Pick{Pi, "anthropic/claude-haiku-5-5"}},
		"an account without one":                 {has: []ID{Claude, Grok}, standard: "grok/gpt-5", want: Pick{Grok, "gpt-5"}},
		"a default that says no account":         {has: []ID{Claude}, standard: "house-model", want: Pick{Claude, "house-model"}},
		"an address " + own:                      {has: []ID{Claude}, standard: "claude", elsewhere: account.Claude, want: Pick{Claude, ""}},
		"another account by a rule":              {has: []ID{Claude, Codex}, standard: "opus", only: []account.ID{account.OpenAI}, want: Pick{Codex, "gpt-6-luna"}},
		"a choice " + own:                        {has: []ID{Claude}, choice: Choice{Model: "sonnet"}, want: Pick{Claude, "sonnet"}},
		"an account " + own:                      {has: []ID{Claude}, choice: Choice{Model: "claude"}, want: Pick{Claude, ""}},
		"a harness " + own:                       {has: []ID{Claude, Codex}, choice: Choice{Harness: Codex}, want: Pick{Codex, ""}},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, tc.has...)
			c.Keys[account.OpenAI], c.Keys[account.Claude] = true, true
			c.Default, c.Only, c.Elsewhere = tc.standard, tc.only, map[account.ID]bool{tc.elsewhere: true}
			maps.Copy(c.Models, tc.models)
			if got, err := c.For(tc.choice, Need{Small: true}); err != nil || got != tc.want {
				t.Errorf("For = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

// TestRelief_LittleWork checks that the account that takes over uses its small model as well.
func TestRelief_LittleWork(t *testing.T) {
	c := computerWith(t, Claude, Codex)
	c.Keys[account.OpenAI] = true
	c.Models[account.OpenAI] = "gpt-6.3-astra"
	for need, want := range map[Need]string{{Small: true}: "gpt-6-luna", {}: "gpt-6.3-astra"} {
		if _, _, got, ok := c.Relief(Pick{Claude, "haiku"}, need); !ok || got != (Pick{Codex, want}) {
			t.Errorf("Relief(%+v) = %+v, %v; want %s", need, got, ok, want)
		}
	}
}

// TestProviders_TheSmallModelIsListed checks that a person sees what is taken without a choice.
func TestProviders_TheSmallModelIsListed(t *testing.T) {
	for _, p := range Providers() {
		if p.Lists { // its models are known only to those who ask, so it names a kind
			if kind, version := KindOf(p.Small); !slices.Contains(wellKnown, kind) || version != nil {
				t.Errorf("%s has %q as its small model, which is no kind", p.Label, p.Small)
			}
			continue
		}
		if p.Small != "" && !slices.ContainsFunc(p.Models, func(m Model) bool { return m.ID == p.Small }) {
			t.Errorf("%s has %q as its small model, which is not in its list", p.Label, p.Small)
		}
	}
}

func TestFor_WhatIsMissing(t *testing.T) {
	for name, tc := range map[string]struct {
		has    []ID
		choice string
		want   ID
		says   string
	}{
		"no program at all":            {want: Claude, says: "Claude cannot be used yet: Claude Code is not on this computer."},
		"no program of the account":    {has: []ID{Claude}, choice: "gpt-5", want: Codex, says: "OpenAI cannot be used yet: Codex is not on this computer."},
		"a program without an account": {has: []ID{Codex}, choice: "gpt-5", want: Codex, says: "OpenAI is not connected."},
		// Nothing takes the place of a harness that somebody has named.
		"a harness that was named": {has: []ID{Claude, OpenCode}, choice: "pi:groq/kimi-k2", want: Pi, says: "Other providers cannot be used yet: Pi is not on this computer."},
		// The key of the settings is not there, so Pi cannot help either.
		"another program without a key": {has: []ID{Pi}, choice: "opus", want: Claude, says: "Claude Code is not on this computer."},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := computerWith(t, tc.has...).For(Choice{Model: tc.choice}, Need{Works: true})
			if _, ok := errors.AsType[*NotReadyError](err); !ok || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("the error is %v, want %q", err, tc.says)
			}
			if got.Harness != tc.want {
				t.Errorf("it would run %q, want the one of the maker, %q", got.Harness, tc.want)
			}
		})
	}
}

func TestFor_TheDefaultOfTheSettings(t *testing.T) {
	c := computerWith(t, Claude, Codex, OpenCode)
	c.Keys[account.OpenAI] = true
	c.Models[account.OpenAI] = "gpt-5-mini"
	work := Need{Works: true}

	c.Default = "gpt-5"
	if got, err := c.For(Choice{}, work); err != nil || got != (Pick{Codex, "gpt-5"}) {
		t.Errorf("the default is %+v, %v", got, err)
	}
	if got, err := c.For(Choice{Model: "house-model"}, work); err != nil || got != (Pick{Codex, "house-model"}) {
		t.Errorf("a name that says nothing runs on %+v, %v", got, err)
	}
	if got, err := c.For(Choice{Model: "openai"}, work); err != nil || got != (Pick{Codex, "gpt-5-mini"}) {
		t.Errorf("the default model of an account is %+v, %v", got, err)
	}

	if got, err := c.For(Choice{Model: "sonnet"}, work); err != nil || got != (Pick{Claude, "sonnet"}) {
		t.Errorf("a choice runs on %+v, %v", got, err)
	}
}

// TestFor_ADefaultThatNamesItsHarness checks that the settings can name one as a task can.
func TestFor_ADefaultThatNamesItsHarness(t *testing.T) {
	c := computerWith(t, Claude, OpenCode, Pi)
	c.Default = "pi:groq/kimi-k2"
	for _, need := range []Need{{Works: true}, {Small: true}} {
		if got, err := c.For(Choice{}, need); err != nil || got != (Pick{Pi, "groq/kimi-k2"}) {
			t.Errorf("work that needs %+v runs on %+v, %v", need, got, err)
		}
	}
	if a, model := c.Account(), c.Standard(); a != account.Others || model != c.Default {
		t.Errorf("the default is %q of %q", model, a)
	}
}

// TestCandidates lists what can run the models of an account, in the order in which it is taken.
func TestCandidates(t *testing.T) {
	c := computerWith(t, Codex, Pi)
	c.Keys[account.OpenAI] = true
	for a, want := range map[account.ID]string{
		account.Latere: "topos:false",
		account.Claude: "claude:false pi:false", account.OpenAI: "codex:true pi:true",
		account.Grok: "grok:false", account.Others: "opencode:false pi:true",
	} {
		var got []string
		for _, one := range c.Candidates(a, Need{Works: true}) {
			got = append(got, fmt.Sprintf("%s:%v", one.Harness, one.Missing == nil))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %s", a, got, want)
		}
	}
}

// TestChoice_AsAPersonMakesIt checks that a choice means the same when its harness has become a
// part of its name.
func TestChoice_AsAPersonMakesIt(t *testing.T) {
	c := computerWith(t, Claude, Codex, Grok, OpenCode, Pi)
	c.Keys[account.OpenAI] = true
	for chosen, want := range map[Choice]string{
		{Model: "pi:groq/kimi-k2"}: "pi:groq/kimi-k2", {Harness: Pi}: "pi:", {"groq/kimi-k2", OpenCode}: "opencode:groq/kimi-k2",
		{Harness: Codex}: "openai", {"gpt-5", Codex}: "gpt-5", {"house-model", Codex}: "openai/house-model", {Harness: Grok}: "grok",
	} {
		named := chosen.Named()
		if named != want {
			t.Errorf("%+v is %q, want %q", chosen, named, want)
		}
		before, _ := c.For(chosen, Need{Works: true})
		if after, err := c.For(Choice{Model: named}, Need{Works: true}); err != nil || after != before {
			t.Errorf("%q runs on %+v, %v; want %+v", named, after, err, before)
		}
	}
}

func TestFor_AHarnessKeepsTheNameOfAModel(t *testing.T) {
	c := computerWith(t, Pi)
	if got, err := c.For(Choice{"groq/kimi-k2", Pi}, Need{}); err != nil || got != (Pick{Pi, "groq/kimi-k2"}) {
		t.Errorf("For = %+v, %v", got, err)
	}
	if err := c.Ready("none"); err == nil {
		t.Error("a harness that does not exist is ready")
	}
	if err := c.Ready(Codex); err == nil || !strings.Contains(err.Error(), "Codex is not on this computer") {
		t.Errorf("Ready(codex) = %v", err)
	}
}

// A conversation is known only to the harness that had it.
func TestStay(t *testing.T) {
	c, work := computerWith(t, Claude, Codex, OpenCode, Pi, Topos), Need{Works: true}
	c.Keys[account.OpenAI] = true
	c.Keys[account.Claude], c.Models[account.Claude] = true, "opus"
	for name, tc := range map[string]struct {
		on       ID
		standard string
		chosen   Choice
		want     Pick
	}{
		"nothing has changed":                 {on: Claude, want: Pick{Claude, "opus"}},
		"another model of the same account":   {on: Claude, chosen: Choice{Model: "sonnet"}, want: Pick{Claude, "sonnet"}},
		"the default is another account now":  {on: Claude, standard: "gpt-5", want: Pick{Claude, "opus"}},
		"another program of the account":      {on: Topos, chosen: Choice{Model: "sonnet"}, want: Pick{Topos, "anthropic/claude-sonnet-5-6"}},
		"the harness that is chosen":          {on: Codex, chosen: Choice{"gpt-5", Codex}, want: Pick{Codex, "gpt-5"}},
		"one of several providers":            {on: Pi, chosen: Choice{Model: "groq/kimi-k2"}, want: Pick{Pi, "groq/kimi-k2"}},
		"a program that comes first is there": {on: Pi, standard: "groq/kimi-k2", want: Pick{Pi, "groq/kimi-k2"}},
		"a harness by its name":               {on: Pi, chosen: Choice{Model: "pi:groq/kimi-k2"}, want: Pick{Pi, "groq/kimi-k2"}},
		"the default names another harness":   {on: OpenCode, standard: "pi:groq/kimi-k2", want: Pick{OpenCode, "groq/kimi-k2"}},
		"the default is of another account":   {on: Claude, standard: "pi:groq/kimi-k2", want: Pick{Claude, "opus"}},
	} {
		t.Run(name, func(t *testing.T) {
			c.Default = tc.standard
			if got, err := c.Stay(tc.on, tc.chosen, work); err != nil || got != tc.want {
				t.Errorf("Stay = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestRelief(t *testing.T) {
	c := computerWith(t, Claude, Codex)
	if _, _, got, ok := c.Relief(Pick{Claude, "opus"}, Need{Works: true}); ok {
		t.Errorf("%+v takes over without an account", got)
	}
	c.Keys[account.OpenAI] = true
	from, to, got, ok := c.Relief(Pick{Claude, "opus"}, Need{Works: true})
	if !ok || got != (Pick{Codex, ""}) || from.Label != "Claude" || to.Label != "OpenAI" {
		t.Errorf("Relief = %s, %s, %+v, %v", from.Label, to.Label, got, ok)
	}
	if _, _, got, ok := c.Relief(Pick{Codex, ""}, Need{Works: true}); ok {
		t.Errorf("%+v takes over from codex", got)
	}
}

func TestReady_SignInOfCodex(t *testing.T) {
	token := func(until time.Time) string {
		part := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
		return part(`{"alg":"none"}`) + "." + part(fmt.Sprintf(`{"exp":%d}`, until.Unix())) + ".x"
	}
	for name, tc := range map[string]struct {
		file  string
		ready bool
	}{
		"no file":                     {"", false},
		"not a sign-in":               {"{", false},
		"signed out":                  {`{"tokens":{}}`, false},
		"a sign-in that can renew":    {`{"tokens":{"refresh_token":"r"}}`, true},
		"a sign-in for now":           {`{"tokens":{"access_token":"` + token(time.Now().Add(time.Hour)) + `"}}`, true},
		"a sign-in that is over":      {`{"tokens":{"access_token":"` + token(time.Now().Add(-time.Hour)) + `"}}`, false},
		"a sign-in without a set end": {`{"tokens":{"access_token":"opaque"}}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := computerWith(t, Codex)
			if tc.file != "" {
				writeForCodex(t, c.Home, "auth.json", tc.file)
			}
			if err := c.Ready(Codex); (err == nil) != tc.ready {
				t.Errorf("Ready = %v", err)
			}
		})
	}
	for setting, ready := range map[string]bool{"keyring": true, "auto": true, "file": false} {
		t.Run("kept in "+setting, func(t *testing.T) {
			c := computerWith(t, Codex)
			writeForCodex(t, c.Home, "config.toml", "model = \"gpt-5\"\ncli_auth_credentials_store = \""+setting+"\"\n")
			if err := c.Ready(Codex); (err == nil) != ready {
				t.Errorf("Ready = %v", err)
			}
		})
	}
	t.Run("in a folder of its own", func(t *testing.T) {
		c, elsewhere := computerWith(t, Codex), t.TempDir()
		writeForCodex(t, elsewhere, "auth.json", `{"tokens":{"refresh_token":"r"}}`)
		t.Setenv("CODEX_HOME", filepath.Join(elsewhere, ".codex"))
		if err := c.Ready(Codex); err != nil {
			t.Errorf("Ready = %v", err)
		}
	})
}

// Every harness runs the models of some account, every account has one that can work on a
// task and has turns, and every model that is offered belongs to the account that offers it.
func TestProviders(t *testing.T) {
	var ids []ID
	var accounts []account.ID
	for _, p := range Providers() {
		accounts = append(accounts, p.Account)
		for _, w := range p.ways {
			ids = append(ids, w.id)
		}
		c := computerWith(t, All()...)
		c.Keys[account.OpenAI], c.Keys[account.Latere] = true, true
		if _, err := c.on(p.Account, "", Need{Works: true}); err != nil {
			t.Errorf("%s: %v", p.Account, err)
		}
		if a, model, ok := AccountOf(string(p.Account)); !ok || a != p.Account || model != "" {
			t.Errorf("AccountOf(%q) = %q, %q, %v", p.Account, a, model, ok)
		}
		if versions := slices.IndexFunc(p.Models, func(m Model) bool { return m.Older }); len(p.Models) > 0 && (versions <= 0 || slices.ContainsFunc(p.Models[versions:], func(m Model) bool { return !m.Older })) {
			t.Errorf("%s: the newest of each kind do not stand before the certain versions: %+v", p.Account, p.Models)
		}
		for _, m := range p.Models {
			if a, model, ok := AccountOf(string(p.ways[0].id) + ":" + m.ID); !ok || a != p.Account || model != m.ID {
				t.Errorf("AccountOf(%q) with its harness = %q, %q, %v", m.ID, a, model, ok)
			}
			if a, model, ok := AccountOf(m.ID); !ok || a != p.Account || model != m.ID || m.Label == "" {
				t.Errorf("AccountOf(%q) = %q, %q, %v", m.ID, a, model, ok)
			}
		}
	}
	if !slices.Equal(accounts, account.All()) {
		t.Errorf("there are models of %q, and accounts %q", accounts, account.All())
	}
	for _, id := range All() {
		if !slices.Contains(ids, id) {
			t.Errorf("no account has models for %s", id)
		}
	}
}
