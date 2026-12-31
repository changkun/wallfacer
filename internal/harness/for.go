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
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/jwt"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Computer is what decides which models can be used on this computer: its programs and
// the settings.
type Computer struct {
	Binaries Binaries
	Home     string                // the folder of the person
	Keys     map[account.ID]bool   // the accounts whose key is in the settings
	Models   map[account.ID]string // the default model of an account; empty: its program chooses
	// Elsewhere are the accounts with an address of the person's own. Nobody knows which models
	// there are.
	Elsewhere map[account.ID]bool
	// Offers are the models that an account has said it has, see [Provider.Lists].
	Offers map[account.ID][]string
	// Hosted is whether the agent at latere.ai can work here.
	Hosted Hosted
	// OfOrganization is that the work belongs to an organization. The agent at latere.ai does not
	// get it: it is signed in for the person alone, who would pay, and in whose log the code would be.
	OfOrganization bool
	// Default is the model for agents for which nobody has chosen, see [AccountOf]. Without
	// it they get the first account that is ready.
	Default string
	// Only are the accounts whose models may be used. With none all may. A choice of another
	// one counts as no choice, and then as the first of these that is ready.
	Only []account.ID
}

// may reports whether the models of an account may be used.
func (c Computer) may(a account.ID) bool { return len(c.Only) == 0 || slices.Contains(c.Only, a) }

// Allows returns nil when a pick may be used, and otherwise a [*NotAllowedError] or that the work
// is not for the agent at latere.ai. Those that this package returns without an error may.
func (c Computer) Allows(p Pick) error {
	if c.OfOrganization && isHosted(p) {
		return ErrNotPersonal
	}
	if len(c.Only) == 0 {
		return nil
	}
	for _, provider := range providers {
		if !c.may(provider.Account) {
			continue
		}
		for _, w := range provider.ways {
			// A harness with the models of several calls each by its maker.
			maker, _, several := strings.Cut(w.called(""), "/")
			if w.id == p.Harness && (!several || strings.HasPrefix(p.Model, maker+"/")) {
				return nil
			}
		}
	}
	used, _ := providerOf(p.account())
	return &NotAllowedError{Account: used}
}

// Instead returns the account of a choice whose models may not be used, so that another one
// takes its place, and false for any other choice.
func (c Computer) Instead(chosen Choice) (Provider, bool) {
	a, _ := c.read(chosen)
	provider, _ := providerOf(a)
	return provider, !c.may(a)
}

// NotAllowedError is that the models of an account may not be used for some work.
type NotAllowedError struct{ Account Provider }

// Error is a sentence for the person.
func (e *NotAllowedError) Error() string {
	return e.Account.Label + " may not be used for this work: a rule of the organization names other accounts."
}

// Choice is what was chosen for an agent. The zero value leaves it to the settings.
//
//ts:export AgentChoice
type Choice struct {
	Model string `json:"model,omitempty"` // see [AccountOf]
	// Harness is set by tasks and by the files of agents, which can name one. Model is then
	// the name that this harness has for it.
	Harness ID `json:"harness,omitempty"`
}

// IsZero reports whether nothing was chosen.
func (c Choice) IsZero() bool { return c == Choice{} }

// Named returns a choice as a person makes it today, see [AccountOf]: for a harness that was
// named it is its account, and the harness itself where an account has several.
func (c Choice) Named() string {
	if c.Harness == "" {
		return c.Model
	}
	a, _ := accountOf(c.Harness)
	if a == account.Others {
		return string(c.Harness) + pin + c.Model
	}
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
	Works    bool // it is the work on a task
	Toolless bool // all of it is in the prompt, so a harness that can do without any tool is better
	Apart    bool // it is done in a folder that was made for it, away from the work
	Small    bool // it is little, so a small model does it when nobody has chosen one, see [Provider]
}

// takes reports whether a harness can get the work for an account when nobody has named it. The
// agent of Wallfacer works on a task by itself only for Latere, which has no program of its own:
// whoever has a key of another account and no program is told which one to install.
func (n Need) takes(a account.ID, id ID) bool {
	return !n.Works || id != Topos || a == account.Latere
}

// Pick is what runs an agent: a harness, and the name by which it knows the model. An empty
// name leaves the model to the harness.
type Pick struct {
	Harness ID
	Model   string
}

// account returns the one whose models a pick uses. A harness that has those of several calls
// each by its maker.
func (p Pick) account() account.ID {
	a, called := accountOf(p.Harness)
	if called != nil {
		return a
	}
	maker, _, _ := strings.Cut(p.Model, "/")
	for _, provider := range providers {
		for _, w := range provider.ways {
			if of, _, several := strings.Cut(w.called(""), "/"); w.id == p.Harness && several && of == maker {
				return provider.Account
			}
		}
	}
	return a
}

// For returns what runs an agent. For a model it is the first harness of its account whose
// program is on this computer, that can use the account and that can do the work. A harness
// that was chosen is taken.
//
// When there is none, the error is a [*NotReadyError]. The pick is then the harness that was
// chosen or that the maker of the model has, so that who starts it all the same learns what
// its program says.
func (c Computer) For(chosen Choice, need Need) (Pick, error) {
	if chosen.IsZero() && need.Small {
		chosen.Model = c.Small()
	}
	pick, err := c.pick(c.settle(chosen), need)
	if !isHosted(pick) || !need.notHosted() {
		return pick, err
	}
	if other, ok := c.notHosted(pick.account(), need); ok {
		return other, nil
	}
	// Whoever starts it all the same gets the agent here, which says that it has no key.
	provider, _ := providerOf(pick.account())
	return Pick{Harness: pick.Harness, Model: string(provider.Account) + "/"}, &NotReadyError{Account: provider, Err: errNotHosted}
}

func (c Computer) pick(chosen Choice, need Need) (Pick, error) {
	if chosen.Harness != "" {
		return c.named(chosen)
	}
	account, model := c.read(chosen)
	return c.on(account, model, need)
}

// notHosted returns what does work that the agent at latere.ai does not, for whoever has chosen
// that one: another model of the same account, or else the first account that is ready.
func (c Computer) notHosted(first account.ID, need Need) (Pick, bool) {
	for _, a := range append([]account.ID{first}, taken...) {
		model := ""
		if need.Small || a == first { // its default is what cannot do the work
			_, model, _ = AccountOf(c.smallOf(a))
		}
		if pick, err := c.on(a, model, need); err == nil && c.may(a) {
			return pick, true
		}
	}
	return Pick{}, false
}

// Stay returns what a harness runs that is not free to choose, such as the one that has
// begun a conversation, which no other one knows. It is the model that was chosen, when the
// harness runs that, and otherwise the default one of its account.
func (c Computer) Stay(id ID, chosen Choice) (Pick, error) {
	chosen = c.settle(chosen)
	if chosen.Harness != id {
		account, model := c.read(chosen)
		chosen = Choice{Harness: id}
		provider, _ := providerOf(account)
		for _, w := range provider.ways {
			if w.id == id {
				return Pick{Harness: id, Model: w.called(c.model(account, model))}, c.Ready(id)
			}
		}
	}
	pick, err := c.named(chosen)
	return pick, cmp.Or(c.Allows(pick), err)
}

// Small returns the model for work that is little, and nothing when that is the one for all
// other work. It is of the account that has the other work, because a person expects to pay
// that one.
func (c Computer) Small() string {
	if _, _, known := AccountOf(c.Default); c.Default != "" && !known {
		return "" // nobody knows whose model that is
	}
	return c.smallOf(c.Account())
}

// smallOf returns the small model of an account, by a name that says whose it is.
func (c Computer) smallOf(a account.ID) string {
	provider, _ := providerOf(a)
	if provider.Small == "" || c.Elsewhere[a] {
		return ""
	}
	if c.levelOf(a) != "" {
		return string(a) + "/" + levels[0].ID
	}
	return string(a) + "/" + provider.Small
}

// settle puts the default in the place of no choice, an account that may be used in the
// place of any other, and the harness that a choice names into its field.
func (c Computer) settle(chosen Choice) Choice {
	if chosen.IsZero() {
		chosen = Choice{Model: c.Default}
	}
	if _, other := c.Instead(chosen); other {
		return Choice{Model: string(c.Account())}
	}
	if named, ok := pinned(chosen.Model); ok && chosen.Harness == "" {
		return named
	}
	return chosen
}

// read returns the account and the model of a choice.
func (c Computer) read(chosen Choice) (account.ID, string) {
	if chosen.Harness != "" {
		a, _ := accountOf(chosen.Harness)
		return a, chosen.Model
	}
	account, model, known := AccountOf(chosen.Model)
	if !known {
		account = c.Account()
	}
	return account, model
}

func (c Computer) named(chosen Choice) (Pick, error) {
	account, called := accountOf(chosen.Harness)
	model := chosen.Model
	switch {
	case called != nil:
		model = called(c.model(account, model))
	case chosen.Harness == Topos:
		model = cmp.Or(toposModel(model), c.keyless())
	}
	return Pick{Harness: chosen.Harness, Model: model}, c.Ready(chosen.Harness)
}

// model returns the model of an account, where chosen is empty for its default.
func (c Computer) model(a account.ID, chosen string) string {
	return cmp.Or(chosen, c.Models[a], c.levelOf(a))
}

// accountOf returns the account whose models a harness runs. For one that runs those of
// several, called is nil: a model has to be named as the harness calls it.
func accountOf(id ID) (a account.ID, called func(string) string) {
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
		return account.Others, nil
	}
	return a, called
}

// Standard returns what runs an agent for which nobody has chosen, as a person would choose it.
func (c Computer) Standard() string {
	if _, other := c.Instead(Choice{Model: c.Default}); other {
		return string(c.Account())
	}
	return cmp.Or(c.Default, string(c.Account()))
}

// Account returns that of the default model, which agents use for which nobody has chosen.
func (c Computer) Account() account.ID {
	if a, _, known := AccountOf(c.Default); known && c.may(a) {
		return a
	}
	var first, hosted account.ID
	for _, a := range taken {
		if !c.may(a) {
			continue
		}
		switch pick, err := c.on(a, "", Need{Works: true}); {
		case isHosted(pick):
			// It cannot do everything, so whoever has another account keeps that one.
			hosted = a
		case err != nil:
			first = cmp.Or(first, a)
		default:
			return a
		}
	}
	return cmp.Or(hosted, first)
}

// on returns what runs a model of an account.
func (c Computer) on(a account.ID, model string, need Need) (Pick, error) {
	provider, _ := providerOf(a)
	model = c.model(a, model)
	var first, reads *Pick
	missing := &NotReadyError{Account: provider}
	for _, w := range provider.ways {
		if !need.takes(a, w.id) {
			continue
		}
		h, _ := Lookup(w.id)
		pick := &Pick{Harness: w.id, Model: w.called(model)}
		err := c.has(w, model, need)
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

// Candidate is a harness that can do some work with the models of an account.
type Candidate struct {
	Harness ID
	Missing error // why it cannot be used now; nil when it can
}

// Candidates returns the harnesses that can do some work with the models of an account, in the
// order in which one is taken.
func (c Computer) Candidates(a account.ID, need Need) []Candidate {
	provider, _ := providerOf(a)
	var all []Candidate
	for _, w := range provider.ways {
		if need.takes(a, w.id) {
			all = append(all, Candidate{Harness: w.id, Missing: c.has(w, c.model(a, ""), need)})
		}
	}
	return all
}

// ModelsOf returns the models of an account that a person can choose without knowing a name.
func (c Computer) ModelsOf(p Provider) []Model {
	if p.Lists {
		list := offers(p.Account, c.Offers[p.Account])
		if c.Hosted.Ready {
			list = append(levelsOf(p.Account), list...)
		}
		return list
	}
	return p.Models
}

// Relief returns what takes over when the account of a pick is at its limit. ok is false when
// nothing can.
func (c Computer) Relief(p Pick, need Need) (from, to Provider, pick Pick, ok bool) {
	from, _ = providerOf(p.account())
	if to, ok = providerOf(from.relief); !ok || !c.may(to.Account) {
		return from, to, Pick{}, false
	}
	model := ""
	if need.Small {
		_, model, _ = AccountOf(c.smallOf(to.Account))
	}
	pick, err := c.on(to.Account, model, need)
	return from, to, pick, err == nil
}

// has returns why a way cannot be gone on this computer with a model.
func (c Computer) has(w way, model string, need Need) error {
	if _, err := c.Binaries.Find(w.id); err != nil {
		return err
	}
	if _, hosted := LevelOf(w.called(model)); hosted {
		return c.missing(need)
	}
	if !w.ready(c) {
		return errNoAccount
	}
	return nil
}

// Ready returns nil when a harness can be used with one of the accounts whose models it
// runs, and otherwise a [*NotReadyError] about the account that its name stands for. It is for
// work that names its harness.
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
			err := c.has(w, c.model(p.Account, ""), Need{})
			if err == nil {
				return nil
			}
			if first == nil {
				of := id.Provider()
				if !of.isRunBy(id) { // its name stands for others, whose models it does not run
					of = p
				}
				first = &NotReadyError{Account: of, Err: err}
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
		if e.Account.Label == missing.Program.Name { // it would say the name twice
			return missing.Advice()
		}
		return e.Account.Label + " cannot be used yet: " + missing.Advice()
	}
	if why, ok := errors.AsType[hostedError](e.Err); ok {
		return why.Error()
	}
	return fmt.Sprintf("%s is not connected. Sign in or add an API key in Settings › Models.", e.Account.Label)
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
