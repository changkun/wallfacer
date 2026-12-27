// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"slices"

	"latere.ai/x/wallfacer/internal/comments"
)

// takeAnswers puts what an agent says about comments into their threads, and leaves the rest
// of its answer.
func (x *taskRun) takeAnswers(out *agentOutput) {
	rest, answers := comments.Answers(out.Answer)
	if len(answers) == 0 {
		return
	}
	task, err := x.read()
	if err != nil {
		x.check("the answers to comments", err)
		return // the person finds them in the answer
	}
	known := slices.DeleteFunc(slices.Clone(task.Comments), func(a comments.Asked) bool { return answers[a.No] == "" })
	if len(known) == 0 {
		return // the agent was asked nothing, so this is part of what it has to say
	}
	x.keepComments(comments.ByThread(known, answers))
	out.Answer = cmp.Or(rest, "The comments are answered.")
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

// keepComments stores what the agent says in threads. They are on the changes of the task or
// on files of the workspace.
func (x *taskRun) keepComments(said map[string]string) {
	for _, threads := range []comments.Folder{x.store.CommentsOn(x.id), x.store.Comments()} {
		x.check("what the agent says about comments", threads.Answer(said))
	}
}
