// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/jwt"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Computer is what decides which models can be used on this computer: its programs and
// the settings.
type Computer struct {
	Binaries Binaries
	Home     string             // the folder of the person
	Keys     map[Account]bool   // the accounts whose key is in the settings
	Models   map[Account]string // the default model of an account; empty: its program chooses
	Small    map[Account]string // the one for a [Need] that is small; empty: the default one
	// Default is for agents for which nobody has chosen. Without it they get the first
	// account that is ready.
	Default Choice
}

// Choice is what was chosen for an agent. The zero value leaves it to the settings.
//
//ts:export AgentChoice
type Choice struct {
	Model string `json:"model,omitempty"` // see [AccountOf]
	// Harness is set by older settings and tasks and by the files of agents, which can name
	// one. Model is then the name that this harness has for it.
	Harness ID `json:"harness,omitempty"`
}

// IsZero reports whether nothing was chosen.
func (c Choice) IsZero() bool { return c == Choice{} }

// Named returns a choice as a person makes it today, see [AccountOf]: for a harness that was
// named it is its account.
func (c Choice) Named() string {
	if c.Harness == "" {
		return c.Model
	}
	a, _ := accountOf(c.Harness)
	if c.Model == "" {
		return string(a)
	}
	if of, _, ok := AccountOf(c.Model); ok && of == a {
		return c.Model
	}
	return string(a) + "/" + c.Model
}

// Need is what a piece of work asks of a harness.
type Need struct {
	Works    bool // it is the work on a task, see [Abilities]
	Turns    bool // it goes on after an answer, as a chat does
	Toolless bool // it has text of strangers to read, so a harness that needs no tool is better
	Small    bool // the smaller model of an account will do
}

// can reports whether a harness that somebody has named can do the work. No agent of this
// server has turns.
func (n Need) can(id ID) bool { return !n.Turns || !InProcess(id) }

// Pick is what runs an agent: a harness, and the name by which it knows the model. An empty
// name leaves the model to the harness.
type Pick struct {
	Harness ID
	Model   string
}

// For returns what runs an agent. For a model it is the first harness of its account whose
// program is on this computer, that can use the account and that can do the work. A harness
// that was chosen is taken, unless it cannot do the work at all; then another one of its
// account does.
//
// When there is none, the error is a [*NotReadyError]. The pick is then the harness that was
// chosen or that the maker of the model has, so that who starts it all the same learns what
// its program says.
func (c Computer) For(chosen Choice, need Need) (Pick, error) {
	chosen = c.settle(chosen, need)
	if chosen.Harness != "" {
		return c.named(chosen, need)
	}
	account, model := c.read(chosen)
	return c.on(account, model, need)
}

// Stay returns what a harness runs that is not free to choose, such as the one that has
// begun a conversation, which no other one knows. It is the model that was chosen, when the
// harness runs that, and otherwise the default one of its account.
func (c Computer) Stay(id ID, chosen Choice, need Need) (Pick, error) {
	chosen = c.settle(chosen, need)
	if chosen.Harness != id {
		account, model := c.read(chosen)
		chosen = Choice{Harness: id}
		provider, _ := account.provider()
		for _, w := range provider.ways {
			if w.id == id {
				return Pick{Harness: id, Model: w.called(c.model(account, model, need))}, c.Ready(id)
			}
		}
	}
	return c.named(chosen, need)
}

// Fleet returns what runs agents that hand work to each other, which only one harness can.
func (c Computer) Fleet(chosen Choice) Pick {
	on, _ := c.Stay(Topos, chosen, Need{})
	return on
}

// settle puts the default in the place of no choice.
func (c Computer) settle(chosen Choice, need Need) Choice {
	if !chosen.IsZero() {
		return chosen
	}
	chosen = c.Default
	if a := c.account(); need.Small && c.Small[a] != "" {
		chosen.Model = "" // of the same account, which has a smaller one
		if chosen.Harness == "" {
			chosen.Model = string(a)
		}
	}
	return chosen
}

// read returns the account and the model of a choice.
func (c Computer) read(chosen Choice) (Account, string) {
	if chosen.Harness != "" {
		a, _ := accountOf(chosen.Harness)
		return a, chosen.Model
	}
	account, model, known := AccountOf(chosen.Model)
	if !known {
		account = c.account()
	}
	return account, model
}

func (c Computer) named(chosen Choice, need Need) (Pick, error) {
	account, called := accountOf(chosen.Harness)
	if !need.can(chosen.Harness) {
		return c.on(account, chosen.Model, need)
	}
	model := chosen.Model
	if called != nil {
		model = called(c.model(account, model, need))
	}
	return Pick{Harness: chosen.Harness, Model: model}, c.Ready(chosen.Harness)
}

// model returns the model of an account for a need, where chosen is empty for its default.
func (c Computer) model(a Account, chosen string, need Need) string {
	if chosen == "" && need.Small {
		chosen = c.Small[a]
	}
	return cmp.Or(chosen, c.Models[a])
}

// accountOf returns the account whose models a harness runs. For one that runs those of
// several, called is nil: a model has to be named as the harness calls it.
func accountOf(id ID) (a Account, called func(string) string) {
	n := 0
	for _, p := range providers {
		for _, w := range p.ways {
			if w.id != id {
				continue
			}
			if n++; n == 1 {
				a, called = p.Account, w.called
			}
		}
	}
	if n > 1 {
		return AccountOthers, nil
	}
	return a, called
}

// Standard returns what runs an agent for which nobody has chosen, as a person would choose it.
func (c Computer) Standard() string { return cmp.Or(c.Default.Named(), string(c.account())) }

// account returns that of the default model.
func (c Computer) account() Account {
	if c.Default.Harness != "" {
		a, _ := accountOf(c.Default.Harness)
		return a
	}
	if a, _, known := AccountOf(c.Default.Model); known {
		return a
	}
	for _, p := range providers {
		if _, err := c.on(p.Account, "", Need{Works: true}); err == nil {
			return p.Account
		}
	}
	return providers[0].Account
}

// on returns what runs a model of an account.
func (c Computer) on(a Account, model string, need Need) (Pick, error) {
	provider, _ := a.provider()
	model = c.model(a, model, need)
	var first, reads *Pick
	missing := &NotReadyError{Account: provider}
	for _, w := range provider.ways {
		h, _ := Lookup(w.id)
		if need.Works && !h.Can().Works || !need.can(w.id) {
			continue
		}
		pick := &Pick{Harness: w.id, Model: w.called(model)}
		err := c.has(w)
		switch {
		case err != nil && first == nil:
			first, missing.Err = pick, err
		case err != nil:
		case !need.Toolless || h.Can().Toolless:
			return *pick, nil
		case reads == nil:
			reads = pick
		}
	}
	if reads != nil {
		return *reads, nil
	}
	return *first, missing // every account has a program that works and has turns
}

// Relief returns what takes over when the account of a pick is at its limit. ok is false when
// nothing can.
func (c Computer) Relief(p Pick, need Need) (from, to Provider, pick Pick, ok bool) {
	account, _ := accountOf(p.Harness)
	from, _ = account.provider()
	if to, ok = from.relief.provider(); !ok {
		return from, to, Pick{}, false
	}
	pick, err := c.on(to.Account, "", need)
	return from, to, pick, err == nil
}

// has returns why a way cannot be gone on this computer.
func (c Computer) has(w way) error {
	if !InProcess(w.id) {
		if _, err := c.Binaries.Find(w.id); err != nil {
			return err
		}
	}
	if !w.ready(c) {
		return errNoAccount
	}
	return nil
}

// Ready returns nil when a harness can be used with one of the accounts whose models it
// runs, and otherwise a [*NotReadyError] about the first of them. It is for work that names
// its harness.
func (c Computer) Ready(id ID) error {
	var first error
	if !id.IsValid() {
		return fmt.Errorf("%q names no harness", id)
	}
	for _, p := range providers {
		for _, w := range p.ways {
			if w.id != id {
				continue
			}
			err := c.has(w)
			if err == nil {
				return nil
			}
			if first == nil {
				first = &NotReadyError{Account: p, Err: err}
			}
		}
	}
	return first
}

// NotReadyError is that nothing on this computer runs the models of an account.
type NotReadyError struct {
	Account Provider
	Err     error // a [*NotInstalledError], or that the account has no sign-in and no key
}

// errNoAccount is the reason of a harness that has its program and no account.
var errNoAccount = errors.New("there is no sign-in and no API key")

func (e *NotReadyError) Unwrap() error { return e.Err }

// Error is a sentence for the person, in the words of the settings.
func (e *NotReadyError) Error() string {
	if missing, ok := errors.AsType[*NotInstalledError](e.Err); ok {
		return e.Account.Label + " cannot be used yet: " + missing.Program.Name + " is not on this computer. Settings > Models says how to install it."
	}
	return e.Account.Label + " is not connected. Sign in or add an API key in Settings > Models."
}

// inKeyring is a line of the settings of codex that has it keep its sign-in in the store of
// the system, where only codex can read it.
var inKeyring = regexp.MustCompile(`(?m)^\s*cli_auth_credentials_store\s*=\s*["'](keyring|auto)["']`)

// codexSignedIn reports whether codex has a sign-in of the person that still holds. It is
// in the folder of codex, or codex is taken at its word.
func (c Computer) codexSignedIn() bool {
	folder := cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(c.Home, ".codex"))
	raw, err := os.ReadFile(filepath.Join(folder, "auth.json"))
	if err != nil {
		settings, err := os.ReadFile(filepath.Join(folder, "config.toml"))
		return err == nil && inKeyring.Match(settings)
	}
	var signIn struct {
		Tokens struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &signIn, jsonopt.Read); err != nil {
		return false
	}
	access, refresh := strings.TrimSpace(signIn.Tokens.Access), strings.TrimSpace(signIn.Tokens.Refresh)
	return refresh != "" || access != "" && !hasExpired(access)
}

// hasExpired reports whether a token says that its time is over. One that says nothing about
// it may still be good.
func hasExpired(token string) bool {
	var claims struct {
		Exp int64 `json:"exp"`
	}
	return jwt.DecodePayload(token, &claims) == nil && claims.Exp > 0 && time.Now().Unix() >= claims.Exp
}
