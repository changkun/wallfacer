// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ask_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"latere.ai/x/wallfacer/internal/ask"
)

type form struct {
	Word string `json:"word"`
}

// An agent that does not keep to the form hears once what was wrong.
func TestFor_AsksOnceMore(t *testing.T) {
	for name, tt := range map[string]struct {
		answers []string
		want    string
		problem ask.Problem
	}{
		"at once":            {answers: []string{`{"word":"yes"}`}, want: "yes"},
		"in a fence":         {answers: []string{"```json\n{\"word\":\"yes\"}\n```"}, want: "yes"},
		"with a line break":  {answers: []string{"{\"word\":\"ye\ns\"}"}, want: "ye\ns"},
		"the second time":    {answers: []string{"Yes!", `{"word":"yes"}`}, want: "yes"},
		"a member too many":  {answers: []string{`{"word":"yes","why":"so"}`, `{"word":"yes"}`}, want: "yes"},
		"never":              {answers: []string{"Yes!", "Yes, really!"}, problem: ask.NoForm},
		"no answer after it": {answers: []string{"Yes!"}, problem: ask.AtLimit},
	} {
		var wrongs []string
		agent := func(context.Context, string) (string, error) {
			if len(wrongs) > len(tt.answers) {
				return "", fmt.Errorf("asked: %w", &ask.Error{Problem: ask.AtLimit, Err: errors.New("quota")})
			}
			return tt.answers[len(wrongs)-1], nil
		}
		got, err := ask.For(t.Context(), agent, func(wrong string) string { wrongs = append(wrongs, wrong); return wrong }, ask.Decode[form])
		if got.Word != tt.want || (err == nil) != (tt.problem == "") || err != nil && ask.ProblemOf(err) != tt.problem {
			t.Errorf("%s: %q, %v", name, got.Word, err)
		}
		if wrongs[0] != "" || len(wrongs) > 1 && wrongs[1] == "" {
			t.Errorf("%s: the agent was told %q", name, wrongs)
		}
	}
}

func TestProblemOf(t *testing.T) {
	for want, err := range map[ask.Problem]error{
		ask.NoAnswer:    errors.New("exit 1"),
		ask.TookLong:    fmt.Errorf("the agent was stopped: %w", context.DeadlineExceeded),
		ask.Interrupted: fmt.Errorf("the agent was stopped: %w", context.Canceled),
	} {
		if got := ask.ProblemOf(err); got != want {
			t.Errorf("%v is called %q, want %q", err, got, want)
		}
	}
}
