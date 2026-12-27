// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"slices"

	"latere.ai/x/wallfacer/internal/comments"
)

// takeAnswers puts what an agent says about comments into their threads, and leaves the rest
// of its answer.
func (x *taskRun) takeAnswers(out *agentOutput) {
	task, err := x.read()
	if err != nil {
		x.check("the answers to comments", err)
		return // the person finds them in the answer
	}
	rest, said := comments.TakeAnswers(out.Answer, task.Comments)
	x.keepComments(said)
	out.Answer = rest
}

// endComments has the agent finish without a word on each comment that it was given and did
// not answer. One in a message that waits was not given yet.
func (x *taskRun) endComments() {
	task, err := x.read()
	if err != nil {
		x.check("the comments without an answer", err)
		return
	}
	waits := map[string]bool{}
	for _, m := range task.WaitingMessages() {
		for _, a := range m.Comments {
			waits[a.Thread] = true
		}
	}
	given := slices.DeleteFunc(slices.Clone(task.Comments), func(a comments.Asked) bool { return waits[a.Thread] })
	x.keepComments(comments.ByThread(given, nil))
}

func (x *taskRun) keepComments(said map[string]string) {
	x.check("what the agent says about comments", x.store.CommentsFor(x.id).Answer(said))
}
