// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/base64"
	"errors"
	"fmt"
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
	c := Computer{Binaries: Binaries{}, Home: empty, Keys: map[account.ID]bool{}, Models: map[account.ID]string{}, Small: map[account.ID]string{}}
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
	work := Need{Works: true, Turns: true}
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
		"Cursor":                             {has: []ID{Claude, Cursor}, choice: "cursor/gpt-5", need: work, want: Pick{Cursor, "gpt-5"}},
		"another provider":                   {has: []ID{Claude, OpenCode, Pi}, choice: "groq/kimi-k2", need: work, want: Pick{OpenCode, "groq/kimi-k2"}},
		"another provider with Pi alone":     {has: []ID{Claude, Pi}, choice: "groq/kimi-k2", need: work, want: Pick{Pi, "groq/kimi-k2"}},
		"Claude with a key and Pi alone":     {has: []ID{Pi}, keys: []account.ID{account.Claude}, choice: "sonnet", need: work, want: Pick{Pi, "anthropic/claude-sonnet-5-6"}},
		"OpenAI with a key and Pi alone":     {has: []ID{Pi}, keys: []account.ID{account.OpenAI}, choice: "openai", need: work, want: Pick{Pi, "openai/gpt-5-codex"}},
		"nothing chosen":                     {has: []ID{Claude, Codex}, keys: []account.ID{account.OpenAI}, need: work, want: Pick{Claude, ""}},
		"nothing chosen, only OpenAI":        {has: []ID{Codex}, keys: []account.ID{account.OpenAI}, need: work, want: Pick{Codex, ""}},
		"nothing chosen, only Pi":            {has: []ID{Pi}, need: work, want: Pick{Pi, ""}},
		"a name that says nothing":           {has: []ID{Codex}, keys: []account.ID{account.OpenAI}, choice: "house-model", need: work, want: Pick{Codex, "house-model"}},
		"an answer needs no program":         {keys: []account.ID{account.Claude}, choice: "haiku", want: Pick{Topos, "claude-haiku-5-5"}},
		"an answer to text of strangers":     {has: []ID{Codex, Pi}, keys: []account.ID{account.OpenAI}, choice: "openai", need: Need{Toolless: true}, want: Pick{Pi, "openai/gpt-5-codex"}},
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
		// The key of the settings is not there, so Pi cannot help either.
		"another program without a key": {has: []ID{Pi}, choice: "opus", want: Claude, says: "Claude Code is not on this computer."},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := computerWith(t, tc.has...).For(Choice{Model: tc.choice}, Need{Works: true, Turns: true})
			if _, ok := errors.AsType[*NotReadyError](err); !ok || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("the error is %v, want %q", err, tc.says)
			}
			if got.Harness != tc.want {
				t.Errorf("it would run %q, want the one of the maker, %q", got.Harness, tc.want)
			}
		})
	}
}

// Work on a task waits for the person and tells what it used. A harness that does
// neither is taken only by its name.
func TestFor_ToposOnlyByItsName(t *testing.T) {
	c := computerWith(t)
	c.Keys[account.Claude] = true
	if got, err := c.For(Choice{Model: "opus"}, Need{Works: true}); err == nil {
		t.Errorf("a task runs on %+v", got)
	}
	if got, err := c.For(Choice{"opus", Topos}, Need{Works: true}); err != nil || got != (Pick{Topos, "claude-opus-5-6"}) {
		t.Errorf("For = %+v, %v", got, err)
	}
	c = computerWith(t, Claude)
	if got, err := c.For(Choice{Harness: Topos}, Need{Works: true, Turns: true}); err != nil || got != (Pick{Claude, ""}) {
		t.Errorf("a test, which has turns, runs on %+v, %v", got, err)
	}
}

func TestFor_TheDefaultOfTheSettings(t *testing.T) {
	c := computerWith(t, Claude, Codex, OpenCode)
	c.Keys[account.OpenAI] = true
	c.Models[account.OpenAI] = "gpt-5-mini"
	work := Need{Works: true}

	c.Default = Choice{Model: "gpt-5"}
	if got, err := c.For(Choice{}, work); err != nil || got != (Pick{Codex, "gpt-5"}) {
		t.Errorf("the default is %+v, %v", got, err)
	}
	if got, err := c.For(Choice{Model: "house-model"}, work); err != nil || got != (Pick{Codex, "house-model"}) {
		t.Errorf("a name that says nothing runs on %+v, %v", got, err)
	}
	if got, err := c.For(Choice{Model: "openai"}, work); err != nil || got != (Pick{Codex, "gpt-5-mini"}) {
		t.Errorf("the default model of an account is %+v, %v", got, err)
	}

	// Settings of earlier versions name the harness.
	c.Default = Choice{Harness: Codex}
	if got, err := c.For(Choice{}, work); err != nil || got != (Pick{Codex, "gpt-5-mini"}) {
		t.Errorf("the harness of older settings runs %+v, %v", got, err)
	}
	c.Default = Choice{Harness: OpenCode}
	if got, err := c.For(Choice{}, work); err != nil || got != (Pick{OpenCode, ""}) {
		t.Errorf("the harness of older settings runs %+v, %v", got, err)
	}
	if got, err := c.For(Choice{Model: "sonnet"}, work); err != nil || got != (Pick{Claude, "sonnet"}) {
		t.Errorf("a choice runs on %+v, %v", got, err)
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

func TestFor_SmallThings(t *testing.T) {
	c := computerWith(t, Claude, Codex)
	c.Keys[account.OpenAI] = true
	c.Models[account.Claude], c.Small[account.Claude] = "opus", "haiku"
	small := Need{Small: true}
	for name, tc := range map[string]struct {
		standard, chosen Choice
		want             Pick
	}{
		"nothing chosen":                    {want: Pick{Claude, "haiku"}},
		"another default model":             {standard: Choice{Model: "sonnet"}, want: Pick{Claude, "haiku"}},
		"the harness of older settings":     {standard: Choice{Harness: Claude}, want: Pick{Claude, "haiku"}},
		"an account without a small model":  {standard: Choice{Model: "gpt-5"}, want: Pick{Codex, "gpt-5"}},
		"a model that is chosen":            {chosen: Choice{Model: "fable"}, want: Pick{Claude, "fable"}},
		"an account that is chosen":         {standard: Choice{Model: "gpt-5"}, chosen: Choice{Model: "claude"}, want: Pick{Claude, "haiku"}},
		"a harness of older settings alone": {chosen: Choice{Harness: Codex}, want: Pick{Codex, ""}},
	} {
		t.Run(name, func(t *testing.T) {
			c.Default = tc.standard
			if got, err := c.For(tc.chosen, small); err != nil || got != tc.want {
				t.Errorf("For = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
	c.Default = Choice{}
	if got, _ := c.For(Choice{}, Need{Works: true}); got.Model != "opus" {
		t.Errorf("the work is done by %+v", got)
	}
}

// A conversation is known only to the harness that had it.
func TestStay(t *testing.T) {
	c, work := computerWith(t, Claude, Codex, OpenCode, Pi), Need{Works: true}
	c.Keys[account.OpenAI] = true
	c.Keys[account.Claude], c.Models[account.Claude] = true, "opus"
	for name, tc := range map[string]struct {
		on       ID
		standard Choice
		chosen   Choice
		want     Pick
	}{
		"nothing has changed":                 {on: Claude, want: Pick{Claude, "opus"}},
		"another model of the same account":   {on: Claude, chosen: Choice{Model: "sonnet"}, want: Pick{Claude, "sonnet"}},
		"the default is another account now":  {on: Claude, standard: Choice{Model: "gpt-5"}, want: Pick{Claude, "opus"}},
		"another program of the account":      {on: Topos, chosen: Choice{Model: "sonnet"}, want: Pick{Topos, "claude-sonnet-5-6"}},
		"the harness that is chosen":          {on: Codex, chosen: Choice{"gpt-5", Codex}, want: Pick{Codex, "gpt-5"}},
		"one of several providers":            {on: Pi, chosen: Choice{Model: "groq/kimi-k2"}, want: Pick{Pi, "groq/kimi-k2"}},
		"a program that comes first is there": {on: Pi, standard: Choice{Model: "groq/kimi-k2"}, want: Pick{Pi, "groq/kimi-k2"}},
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
		if _, err := computerWith(t, All()...).on(p.Account, "", Need{Works: true, Turns: true}); err != nil && p.Account != account.OpenAI {
			t.Errorf("%s: %v", p.Account, err)
		}
		if a, model, ok := AccountOf(string(p.Account)); !ok || a != p.Account || model != "" {
			t.Errorf("AccountOf(%q) = %q, %q, %v", p.Account, a, model, ok)
		}
		for _, m := range p.Models {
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
