// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/v2"
	"net/url"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Login is how a program signs a person in, and what else it takes in the place of that. The
// program shows the page of the provider itself, and keeps and renews what it gets there. No
// other program can do that for it: what it would keep is a token that ends within hours.
type Login struct {
	Start  []string // the arguments that sign in; the program ends when it is done
	Status []string // the arguments that tell whether somebody is signed in
	// Own reads the answer to Status and how the program has ended.
	Own func(answer []byte, succeeded bool) Own

	Token string // the setting with a token of a sign-in, if there is one
	Key   string // the setting with an API key
	Reads string // the variable from which the program takes the key
	// Over are the variables that the program takes before its own sign-in, whoever has set
	// them, and Token too.
	Over    []string
	Address string // the setting with the address of the API
	Maker   string // the domain of the provider
}

// Own is what a program has of its own to get in with, and for a sign-in whose it is. A
// program that does not tell that leaves Email and Plan empty.
type Own struct {
	Has   OwnAccess
	Email string
	Plan  string // the subscription, as the program calls it, such as "max"
}

// OwnAccess is a way to get in that a program has of its own.
type OwnAccess string

// What a program can have of its own.
const (
	OwnNothing OwnAccess = ""
	OwnSignIn  OwnAccess = "sign_in"
	// OwnCommand is a command in the settings of the program that prints a key. The program
	// takes it before a sign-in.
	OwnCommand OwnAccess = "command"
)

// signsIn is a harness whose program can sign a person in.
type signsIn interface{ Login() Login }

// LoginOf returns how the program of a harness signs in, and false when Wallfacer cannot
// start that.
func LoginOf(id ID) (Login, bool) {
	h, _ := Lookup(id)
	if s, ok := h.(signsIn); ok {
		return s.Login(), true
	}
	return Login{}, false
}

// SignsIn returns the harness whose program signs in to an account, and false when there is
// none.
func SignsIn(a account.ID) (ID, bool) {
	p, _ := providerOf(a)
	for _, w := range p.ways {
		if _, ok := LoginOf(w.id); ok {
			return w.id, true
		}
	}
	return "", false
}

// Login implements signsIn. The order in which Claude Code looks for something to get in with
// is that of its documentation. It takes ANTHROPIC_API_KEY before every sign-in when it runs
// without a terminal.
func (claudeHarness) Login() Login {
	return Login{
		Start: []string{"auth", "login"}, Status: []string{"auth", "status"},
		Own: func(answer []byte, _ bool) Own {
			var is struct {
				LoggedIn bool   `json:"loggedIn"`
				By       string `json:"authMethod"`
				Email    string `json:"email"`
				Plan     string `json:"subscriptionType"`
			}
			switch err := json.Unmarshal(answer, &is, jsonopt.Read); {
			case err != nil || !is.LoggedIn:
				return Own{}
			case is.By == "api_key_helper":
				return Own{Has: OwnCommand}
			}
			return Own{Has: OwnSignIn, Email: is.Email, Plan: is.Plan}
		},
		Token: "CLAUDE_CODE_OAUTH_TOKEN", Key: "ANTHROPIC_API_KEY", Reads: "ANTHROPIC_API_KEY",
		Over:    []string{"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"},
		Address: "ANTHROPIC_BASE_URL", Maker: "anthropic.com",
	}
}

// Login implements signsIn. Codex reads the key of a run from CODEX_API_KEY, and
// OPENAI_API_KEY only when somebody signs in with it.
func (codexHarness) Login() Login {
	return Login{
		Start: []string{"login"}, Status: []string{"login", "status"},
		Own: func(_ []byte, succeeded bool) Own {
			if succeeded {
				return Own{Has: OwnSignIn}
			}
			return Own{}
		},
		Key: "OPENAI_API_KEY", Reads: "CODEX_API_KEY",
		Over:    []string{"CODEX_API_KEY"},
		Address: "OPENAI_BASE_URL", Maker: "openai.com",
	}
}

// AccessBy is with what the agents of an account get in to it.
//
//ts:export AccessBy
type AccessBy string

// What agents can get in with.
const (
	AccessNone    AccessBy = "none"
	AccessSignIn  AccessBy = "sign_in" // the one that the program keeps
	AccessToken   AccessBy = "token"   // of the settings
	AccessKey     AccessBy = "key"     // of the settings
	AccessShell   AccessBy = "shell"   // a variable that Wallfacer was started with
	AccessCommand AccessBy = "command" // see [OwnCommand]
)

// Environment returns the environment for a run of the program, without everything that it
// would take before what counts here, see [Login.By]. inherited is the environment of
// Wallfacer and settings are those of the person. own asks the program what it has, and is
// called only when that decides.
func (l Login) Environment(inherited []string, settings map[string]string, own func() Own) []string {
	by, env := l.given(inherited, settings)
	if by == AccessShell && !l.isElsewhere(env, settings) && own().Has != OwnNothing {
		return l.Bare(env)
	}
	return env
}

// By returns with what a run gets in. What the settings have comes first, then what the
// program has of its own, and last what Wallfacer was started with: a key that somebody has
// once exported must not stand before what a person has chosen.
func (l Login) By(inherited []string, settings map[string]string, own Own) AccessBy {
	by, env := l.given(inherited, settings)
	switch {
	case by == AccessToken, by == AccessKey, l.isElsewhere(env, settings), own.Has == OwnNothing:
		return by
	case own.Has == OwnCommand:
		return AccessCommand
	}
	return AccessSignIn
}

// given is with what a program gets in that has nothing of its own, and the environment for
// that.
func (l Login) given(inherited []string, settings map[string]string) (AccessBy, environment) {
	env := environment(inherited)
	set := func(name string) bool { return strings.TrimSpace(settings[name]) != "" }
	switch {
	// Only the provider knows its sign-ins. Another address has a key, or nothing.
	case set(l.Token) && !l.isElsewhere(env, settings):
		return AccessToken, env.without(l.Over...).with(l.Token, settings[l.Token])
	case set(l.Key):
		return AccessKey, env.without(l.Over...).with(l.Reads, settings[l.Key])
	}
	by := AccessNone
	for _, name := range l.Over {
		if set(name) { // only somebody who edits the file has one of these
			by, env = AccessKey, env.with(name, settings[name])
		} else if by == AccessNone && env.get(name) != "" {
			by = AccessShell
		}
	}
	return by, env
}

func (l Login) isElsewhere(env environment, settings map[string]string) bool {
	return l.IsElsewhere(strings.TrimSpace(cmp.Or(settings[l.Address], env.get(l.Address))))
}

// AddressIn returns the address of the API in an environment, or "" for that of the provider.
func (l Login) AddressIn(env []string) string { return environment(env).get(l.Address) }

// Bare returns an environment without what the program would take before its own sign-in.
func (l Login) Bare(env []string) []string { return environment(env).without(l.Over...) }

// IsElsewhere reports whether an address of the API is not one of the provider. None is.
func (l Login) IsElsewhere(address string) bool {
	if address == "" {
		return false
	}
	at, err := url.Parse(address)
	return err != nil || at.Hostname() != l.Maker && !strings.HasSuffix(at.Hostname(), "."+l.Maker)
}

// environment is a list of NAME=value.
type environment []string

func (e environment) get(name string) string {
	for _, line := range slices.Backward(e) { // the last one of a name counts
		if value, ok := strings.CutPrefix(line, name+"="); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (e environment) without(names ...string) environment {
	return slices.DeleteFunc(slices.Clone(e), func(line string) bool {
		name, _, _ := strings.Cut(line, "=")
		return slices.Contains(names, name)
	})
}

func (e environment) with(name, value string) environment {
	return append(e.without(name), name+"="+value)
}
