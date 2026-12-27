// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package ask gets an answer in a certain form from an agent that has no tools.
//
// What the agent is asked about can be text of people whom nobody has checked. It stands
// between two lines with a [Mark], and all that comes of it is the answer, which is data.
package ask

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"latere.ai/x/pkg/llmjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// An Agent answers a prompt with a text. It has no tools, or only reads in an empty
// folder. Its error is an [*Error] when more is known than that there is no answer.
type Agent func(ctx context.Context, prompt string) (string, error)

// A Problem is why there is no answer.
//
//ts:export AnswerProblem
type Problem string

// The problems of an answer.
const (
	Interrupted Problem = "interrupted" // the server stopped meanwhile
	AtLimit     Problem = "limit"       // of the account, or of what the agent can read
	NoAgent     Problem = "no_agent"    // its program is not installed
	NoAnswer    Problem = "no_answer"
	NoForm      Problem = "no_form"  // two answers that were not in the form
	TookLong    Problem = "too_long" // no answer in time
	NotSaved    Problem = "not_saved"
)

// An Error is why an agent gave no answer.
type Error struct {
	Problem Problem
	Err     error
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// ErrForm is an agent that did not keep to the form, also when it was told what was wrong.
var ErrForm = errors.New("the answer does not have the form")

// ProblemOf returns what an error of an [Agent] or of [For] is called.
func ProblemOf(err error) Problem {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Problem
	}
	switch {
	case errors.Is(err, ErrForm):
		return NoForm
	case errors.Is(err, context.DeadlineExceeded):
		return TookLong
	case errors.Is(err, context.Canceled):
		return Interrupted
	}
	return NoAnswer
}

// Mark returns what is on the lines around the text of others. Nobody can know it before,
// so that no text can end the data.
func Mark() string { return "DATA-" + uuid.NewString() }

// For asks for one answer, and once more with what was wrong when read refuses it. The
// error of read is in words that the agent can act on.
func For[T any](ctx context.Context, agent Agent, prompt func(wrong string) string, read func(text string) (T, error)) (T, error) {
	var none T
	wrong := ""
	for {
		text, err := agent(ctx, prompt(wrong))
		if err != nil {
			return none, err
		}
		answer, err := read(text)
		if err == nil {
			return answer, nil
		}
		if wrong != "" {
			return none, fmt.Errorf("%w: %w", ErrForm, err)
		}
		wrong = err.Error()
	}
}

// Decode reads the JSON object of an answer, also when it is wrapped or encoded as models
// like to do it. A member that T does not have is refused.
func Decode[T any](text string) (T, error) {
	var into T
	strict := json.JoinOptions(jsonopt.Read, json.RejectUnknownMembers(true))
	text = llmjson.Unfence(text)
	if err := json.Unmarshal([]byte(text), &into, strict); err != nil {
		var again T
		if json.Unmarshal([]byte(llmjson.Repair(text)), &again, strict) != nil {
			return into, fmt.Errorf("it is not the JSON object of the form (%w)", err)
		}
		into = again
	}
	return into, nil
}
