// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Reason is why an agent CLI gave up, where that decides what to do next.
type Reason int

// The reasons that are told apart.
const (
	ReasonOther       Reason = iota
	ReasonLimit              // the account, or the length of the conversation, is used up
	ReasonSessionLost        // the CLI does not know the session it was asked to go on with
	ReasonNoKey              // there is no key for the account
)

// limitWords are groups of words that all occur in what a CLI prints at a limit.
var limitWords = [][]string{
	{"hit", "limit"}, {"rate", "limit"}, {"token", "limit"}, {"too many", "token"},
	{"quota"},
	{"insufficient", "credit"}, {"credit", "too low"},
	{"context", "length"}, {"prompt", "too long"},
}

// sessionWords are those of a CLI that no longer has the session.
var sessionWords = [][]string{
	{"no conversation found"}, {"no rollout found"}, {"no session found"},
	{"session does not exist"}, {"session found in different project"}, {"session", "not found"}, {"thread", "not found"}, {"conversation", "not found"},
}

// Reason is why a run failed. beside is what the program printed that is no event of the run.
// Most CLIs give no code for it, so this is the one place that goes by their words.
func (o *Output) Reason(beside string) Reason {
	if o.because != nil {
		return *o.because
	}
	words := strings.ToLower(cmp.Or(o.raw, o.Answer) + "\n" + beside)
	have := func(groups [][]string) bool {
		return slices.ContainsFunc(groups, func(group []string) bool {
			return !slices.ContainsFunc(group, func(word string) bool { return !strings.Contains(words, word) })
		})
	}
	switch {
	case !o.worked && have(sessionWords): // an agent at work has its session, whatever it says about others
		return ReasonSessionLost
	case have(limitWords):
		return ReasonLimit
	default:
		return ReasonOther
	}
}

// withoutJSON is an error as a person reads it. Where a CLI passes on the JSON that a service has
// answered, the sentence in it stands in its place.
func withoutJSON(text string) string {
	begins := strings.IndexByte(text, '{')
	if begins < 0 {
		return text
	}
	var answer struct {
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	from := jsontext.NewDecoder(strings.NewReader(text[begins:]))
	if json.UnmarshalDecode(from, &answer, jsonopt.Read) != nil {
		return text
	}
	said := cmp.Or(answer.Error.Message, answer.Message)
	if said == "" {
		return text
	}
	return text[:begins] + said + text[begins+int(from.InputOffset()):]
}
