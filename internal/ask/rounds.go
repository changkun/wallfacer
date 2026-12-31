// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ask

import (
	"context"
	"errors"
)

// Wanting is an answer that says what the agent wants to see before it can say more. Without any
// wish it is the last one.
type Wanting[W any] interface{ Wants() []W }

var errNoMore = errors.New("it asks for more, which is not possible any more. Answer with what you know")

// InRounds asks an agent until it says what it has to say, at most as often as most says. The
// prompt says how often it can still ask for more. give adds what it wants to what the prompt
// has: some is false when nothing of that is new, and full reports that there is no room for
// more. The error of check is in words that the agent can act on.
func InRounds[A Wanting[W], W any](ctx context.Context, agent Agent, most int, prompt func(more int, wrong string) string, give func([]W) (some, full bool), check func(A) error) (A, error) {
	for more := most - 1; ; more-- {
		said, err := For(ctx, agent, func(wrong string) string { return prompt(more, wrong) }, func(text string) (A, error) {
			a, err := Decode[A](text)
			switch {
			case err != nil:
				return a, err
			case len(a.Wants()) == 0:
				return a, check(a)
			case more == 0:
				return a, errNoMore
			}
			return a, nil
		})
		if err != nil || len(said.Wants()) == 0 {
			return said, err
		}
		if some, full := give(said.Wants()); full || !some { // without anything new it goes in circles
			more = 1 // the next answer is its last
		}
	}
}
