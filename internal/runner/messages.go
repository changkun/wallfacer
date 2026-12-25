// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// goOnPrompt is for an agent that has to go on although nothing was said.
const goOnPrompt = "Continue where you stopped."

// promptsFor returns what the agent of a task is told in its next turn. The
// first one is for an agent that knows the conversation. The second one is for
// one that does not: it holds the task, how its last turn ended, and what is new.
func promptsFor(task *store.Task, messages []store.Message) (prompt, fresh string) {
	news := sayMessages(messages)
	if task.Turns == 0 && task.Result == nil {
		first := paragraphs(task.Prompt, news)
		return first, first
	}
	if news == "" {
		news = goOnPrompt
	}
	last := ""
	if task.Result != nil && strings.TrimSpace(*task.Result) != "" {
		last = "You have worked on this before. Your last turn ended with:\n\n" + strings.TrimSpace(*task.Result)
	}
	return news, paragraphs(task.Prompt, last, news)
}

// sayMessages puts messages into words. One alone speaks for itself; of several
// the agent has to know who says what.
func sayMessages(messages []store.Message) string {
	if len(messages) == 1 {
		return messages[0].Text
	}
	said := make([]string, len(messages))
	for i, m := range messages {
		said[i] = "Message from " + senderName(m.From) + ":\n\n" + strings.TrimSpace(m.Text)
	}
	return paragraphs(said...)
}

func senderName(s store.Sender) string {
	if s.Kind == store.FromPerson {
		return "the person you work for"
	}
	return "Wallfacer, which runs you"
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
