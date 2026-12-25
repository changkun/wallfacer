// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// goOnPrompt is for an agent that has to go on although nothing was said.
const goOnPrompt = "Continue where you stopped."

// promptsFor returns what the agent of a task is told in its next turn. The
// first one is for an agent that knows the conversation. The second one is for
// one that does not: it holds the task, what tasks there are beside it, how its
// last turn ended, and what is new.
func promptsFor(task *store.Task, others string, messages []store.Message) (prompt, fresh string) {
	news := sayMessages(messages)
	if task.Turns == 0 && task.Result == nil {
		first := paragraphs(task.Prompt, others, news)
		return first, first
	}
	if news == "" {
		news = goOnPrompt
	}
	last := ""
	if task.Result != nil && strings.TrimSpace(*task.Result) != "" {
		last = "You have worked on this before. Your last turn ended with:\n\n" + strings.TrimSpace(*task.Result)
	}
	return news, paragraphs(task.Prompt, others, last, news)
}

// tellOfOthers tells an agent where it finds the other tasks and how it writes to
// them. It is empty as long as there is nobody to write to.
func (r *Runner) tellOfOthers(t taskRecord) string {
	if !slices.ContainsFunc(neighbours(t.ctx, t.store, t.id, false), func(other store.Task) bool {
		return other.ID != t.id && !other.IsRoutine() &&
			other.Status != store.TaskStatusDone && other.Status != store.TaskStatusCancelled
	}) {
		return ""
	}
	return fmt.Sprintf(`Other agents work on other tasks of this workspace, some of them right now. The folder %s connects you:

- board.json lists the tasks, with their state and the files that each one has changed. Look at it before you change something that another task may change too.
- inbox/ has the messages to you. You are also given them at the start of a turn.
- outbox/ is for messages to other tasks. Write a file such as outbox/question.md:

to: <short_id of the task in board.json>
asks: yes

<your message>

Write "asks: yes" only when you cannot go on without the answer, and then end your turn: the answer starts the next one. If you cannot write to the folder, put the same lines at the end of your last answer, after a line that says only %q. Write only what another task needs to know, and never to thank or to confirm.`,
		r.folderOf(t.id), letterMark)
}

// sayMessages puts messages into words. One of a person or of Wallfacer speaks for
// itself when it is alone. Of several, and of one from another task, the agent has
// to know who says it.
func sayMessages(messages []store.Message) string {
	if len(messages) == 1 && messages[0].From.Kind != store.FromTask {
		return messages[0].Text
	}
	said := make([]string, len(messages))
	for i, m := range messages {
		said[i] = introduce(m) + "\n\n" + strings.TrimSpace(m.Text)
	}
	return paragraphs(said...)
}

func introduce(m store.Message) string {
	from := "Message from " + senderName(m.From)
	switch {
	case m.From.Kind != store.FromTask:
		return from + ":"
	case m.Asks:
		return from + ". It waits for your answer, and gets the text that you end this turn with:"
	case m.Answers != uuid.Nil:
		return from + ", in answer to your question:"
	default:
		return from + ". It needs no answer:"
	}
}

func senderName(s store.Sender) string {
	switch s.Kind {
	case store.FromPerson:
		return "the person you work for"
	case store.FromTask:
		return fmt.Sprintf("the agent of the task %q (%s)", s.Name, s.Task.String()[:8])
	default:
		return "Wallfacer, which runs you"
	}
}

// paragraphs joins the texts that are not empty.
func paragraphs(texts ...string) string {
	var out []string
	for _, text := range texts {
		if text != "" {
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n\n")
}

// wake has the task go on when a person wrote to it while something else than
// its agent had it. It reports whether the task does; its agent is not started.
func (r *Runner) wake(t taskRecord) bool {
	if r.shutdownCtx.Err() != nil {
		return false // the next start does it
	}
	woke, err := t.store.Wake(t.ctx, t.id, (*store.Task).HasNews)
	t.check("that the task goes on", err)
	return woke
}

// StartWaitingTasks has the tasks go on whose person wrote to them, but whose
// agent had not started when the server stopped. It does so for every workspace
// that is open or opened later, and returns when ctx ends.
func (r *Runner) StartWaitingTasks(ctx context.Context) {
	r.atEveryOpening(ctx, func(h home) { r.startWaitingIn(ctx, h.store) })
}

//nolint:contextcheck // a turn belongs to the server and outlives who starts it
func (r *Runner) startWaitingIn(ctx context.Context, s *store.Store) {
	for _, status := range []store.TaskStatus{store.TaskStatusWaiting, store.TaskStatusFailed} {
		for _, task := range s.ListTasksByStatus(ctx, status) {
			if task.HasNews() && r.wake(r.recordIn(s, task.ID)) {
				logger.Runner.Info("a message that waited starts a turn", "task", task.ID)
				r.RunBackground(task.ID)
			}
		}
	}
}
