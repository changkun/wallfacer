// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// goOnPrompt is for an agent that has to go on although nothing was said.
const goOnPrompt = "Continue where you stopped."

// promptsFor returns what the agent of a task is told in its next turn. The
// first one is for an agent that knows the conversation. The second one is for
// one that does not: it holds the work, what there is beside it in the workspace,
// what became of it before, and what is new. asked is set when that has comments of the person.
func promptsFor(task *store.Task, work, beside, before, news string, asked bool) (prompt, fresh string) {
	if task.Turns == 0 && task.Result == nil {
		if asked || len(task.Comments) > 0 {
			beside = paragraphs(beside, comments.HowToAnswerInTask)
		}
		first := paragraphs(work, beside, news)
		return first, first
	}
	if news == "" {
		news = goOnPrompt
	}
	if asked {
		news = paragraphs(news, comments.HowToAnswerInTask)
	}
	return news, paragraphs(work, beside, before, news)
}

// asksForAnswers reports whether messages have comments of the person that the agent answers.
func asksForAnswers(messages []store.Message) bool {
	return slices.ContainsFunc(messages, func(m store.Message) bool { return len(m.Comments) > 0 })
}

// lastAnswer returns what a task has come to so far.
func lastAnswer(task *store.Task) string {
	if task.Result == nil {
		return ""
	}
	return strings.TrimSpace(*task.Result)
}

// sayLastTurn tells an agent what it has come to, when its conversation is gone.
func sayLastTurn(answer string) string {
	if answer == "" {
		return ""
	}
	return "You have worked on this before. Your last turn ended with:\n\n" + answer
}

// tellOfOthers tells an agent where it finds the other tasks and how it writes to
// them. It is empty as long as there is nobody to write to.
func (r *Runner) tellOfOthers(t taskRecord) string {
	others := slices.DeleteFunc(t.store.ListTasks(t.ctx, false), func(other store.Task) bool { return other.ID != t.id && !isOpen(&other) })
	if len(others) < 2 { // the task itself is one of them
		return ""
	}
	listed := "board.json lists the tasks, with their state and the files that each one has changed. Look at it before you change something that another task may change too."
	if _, elsewhere := inOtherProjects(t.store, t.id, others); len(elsewhere) > 0 {
		listed = "board.json lists the tasks of your project, with their state and the files that each one has changed. Look at it before you change something that another task may change too. " +
			"Under other_projects it has only the names of the tasks that belong to other goals: write to one of them when your work and theirs meet."
	}
	return fmt.Sprintf(`Other agents work on other tasks of this workspace, some of them right now. The folder %s connects you:

- %s
- inbox/ has the messages to you. You are also given them at the start of a turn.
- outbox/ is for messages to other tasks. Write a file such as outbox/question.md:

to: <short_id of the task in board.json>
asks: yes

<your message>

Write "asks: yes" only when you cannot go on without the answer, and then end your turn: the answer starts the next one. If you cannot write to the folder, put the same lines at the end of your last answer, after a line that says only %q. Write only what another task needs to know, and never to thank or to confirm.`,
		r.folderOf(t.id).Path("."), listed, letterMark)
}

// tellOfSpecs tells the agent of a task where the specs of a repository are when that is not the
// folder "specs", with which their paths begin wherever they are named. It is empty when all are
// where they seem to be.
func (r *Runner) tellOfSpecs(t taskRecord) string {
	if r.workspaceManager == nil {
		return ""
	}
	var where []string
	for _, p := range r.workspaceManager.SpecPlaces(r.homeOf(t.id).key) {
		within, in := p.Within()
		if in && within == spec.Usual || !p.HasFiles() {
			continue
		}
		if in {
			where = append(where, fmt.Sprintf("The specs of %s are in its folder %s.", filepath.Base(p.Folder), within))
		} else {
			where = append(where, fmt.Sprintf("The specs of %s are in %s, outside the repository. Read them there, and do not change them.", filepath.Base(p.Folder), p.Dir))
		}
	}
	if len(where) == 0 {
		return ""
	}
	return strings.Join(where, "\n") + "\nLook there for a path that begins with specs/."
}

// tellOfNotes tells the agent of a task where the notes of its project are, and which of
// them the task comes from.
func (r *Runner) tellOfNotes(t taskRecord, task *store.Task) string {
	if r.choicesOf(r.homeOf(t.id)).NotesHidden {
		return ""
	}
	return notes.Of(t.store.DataDir()).Tell(task.Project, task.NoteID)
}

// sayMessages puts messages into words. One of a person or of Wallfacer speaks for
// itself when it is alone. Of several, and of one from another task, the agent has
// to know who says it.
func sayMessages(messages []store.Message, folder attachment.Folder) string {
	if len(messages) == 1 && messages[0].From.Kind != store.FromTask {
		return folder.Tell(messages[0].Said(), messages[0].Files)
	}
	said := make([]string, len(messages))
	for i, m := range messages {
		said[i] = introduce(m) + "\n\n" + strings.TrimSpace(folder.Tell(m.Said(), m.Files))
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
		if s.Chat != "" {
			return fmt.Sprintf("the agent of the chat %q, which writes for the person you work for", s.Name)
		}
		return "the person you work for"
	case store.FromTask:
		switch s.Part {
		case "":
			return fmt.Sprintf("the agent of the task %q (%s)", s.Name, s.Task.String()[:8])
		case parts.NameOfLead:
			return "the lead, which has split the task"
		}
		return fmt.Sprintf("the agent of your part %q", s.Part)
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
