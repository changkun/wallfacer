// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
)

// call gives the lead of parts the message by which it hears what has become of them, brings one
// that it has not read up to date, or takes it back when there is no reason for it any more. It
// reports whether the task is another one then.
//
// The lead is not called for a part that is done while others go on, because each turn of its
// agent reads the whole conversation again. It is called when a part cannot go on without it,
// and when none goes on. The caller holds s.mu for writing.
func (s *Store) call(lead *Task) (changed bool) {
	if lead.Parts == (PartsCount{}) && len(lead.Plan) == 0 {
		return false
	}
	waits := slices.IndexFunc(lead.Inbox, func(m Message) bool { return m.waits() && m.About == AboutParts })
	var before Message
	if waits >= 0 {
		before = lead.Inbox[waits]
		lead.untell(before)
	}
	text, news := s.newsOfParts(lead, before)
	switch {
	case waits >= 0 && text == before.Text && slices.Equal(news, before.News):
		lead.Told = append(lead.Told, news...)
		return false
	case text != "":
		lead.put(Message{ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutParts, Text: text, News: news, Sent: time.Now()})
		return true
	}
	lead.dropWaiting(AboutParts)
	return waits >= 0
}

// untell makes what a message tells of news again.
func (t *Task) untell(m Message) {
	t.Told = slices.DeleteFunc(t.Told, func(name string) bool { return slices.Contains(m.News, name) })
}

// newsOfParts returns what a lead has to hear of its parts now, and the names of that. Both are
// empty when it can sleep on. unread is what it was to hear before.
func (s *Store) newsOfParts(lead *Task, unread Message) (text string, news []string) {
	if lead.Status.IsFinished() {
		return "", nil
	}
	parts := slices.DeleteFunc(partsIn(s.tasks, lead.ID), func(t *Task) bool { return t.Part.Dropped })
	said, news, needed := s.untold(lead, parts)
	switch {
	case lead.Parts.Going > 0 && !needed:
		return "", nil
	case len(news) > 0:
		text = "This has become of the parts of your task:\n\n" + strings.Join(said, "\n")
		if queued := s.queued(parts); len(queued) > 0 {
			text += "\n\nNot begun yet: " + sentence.List(queued, "and") + "."
		}
		return text, news
	case lead.Status == TaskStatusWaiting || len(unread.News) == 1 && strings.HasPrefix(unread.News[0], left): // it can be on its way to read that
		return s.whatIsLeft(lead, parts)
	}
	return "", nil
}

// untold says a line for each part that is over or stands still and of which the lead has not
// heard, with the names of that news. It is needed when one of them does not go on without it.
func (s *Store) untold(lead *Task, parts []*Task) (said, news []string, needed bool) {
	for _, part := range parts {
		name := part.news()
		if !part.Status.IsFinished() && !s.stands(part) || slices.Contains(lead.Told, name) {
			continue
		}
		needed = needed || part.Status != TaskStatusDone
		said, news = append(said, "- "+part.Part.Name+" "+part.howPartStands()), append(news, name)
	}
	return said, news, needed
}

// queued says for each part that has to wait for others which these are.
func (s *Store) queued(parts []*Task) (said []string) {
	for _, part := range parts {
		if part.Status == TaskStatusBacklog && !part.IsStopped() && !s.isFree(part) {
			said = append(said, part.Part.Name+" waits for "+s.namesBefore(part))
		}
	}
	return said
}

// left begins the name of the news that parts are open and that none of them goes on.
const left = "left"

// whatIsLeft is said once to a lead that has ended its turn although parts are open of which none
// goes on. When it leaves them as they are again, its person has to decide. A question that it has
// not read calls it by itself.
func (s *Store) whatIsLeft(lead *Task, parts []*Task) (text string, news []string) {
	open := slices.DeleteFunc(slices.Clone(parts), func(t *Task) bool { return t.Status.IsFinished() })
	asks := func(m Message) bool { return m.waits() && m.Asks }
	if len(open) == 0 || lead.Parts.Going > 0 || slices.ContainsFunc(lead.Inbox, asks) {
		return "", nil
	}
	name, said := left, []string{}
	for _, part := range open {
		name += ":" + part.news()
		switch {
		case part.WaitsForAnswer():
			said = append(said, "- "+part.Part.Name+" waits for your answer to its question.")
		case s.stands(part):
			said = append(said, "- "+part.Part.Name+" "+part.howPartStands())
		}
	}
	if slices.Contains(lead.Told, name) {
		return "", nil
	}
	for _, line := range s.queued(open) {
		said = append(said, "- "+line+".")
	}
	return "These parts of your task are not done, and none of them goes on by itself:\n\n" + strings.Join(said, "\n") +
		"\n\nAnswer or change them, or cancel them and do their work yourself. If you end your turn with them as they are, the person has to decide.", []string{name}
}

// stands reports whether a part does not go on until its lead does something about it. A question
// of the part is a message of its own. The caller holds s.mu.
func (s *Store) stands(part *Task) bool {
	switch part.Status {
	case TaskStatusWaiting, TaskStatusFailed:
		return !s.goes(part) && !part.WaitsForAnswer()
	case TaskStatusBacklog:
		return part.IsStopped()
	default:
		return false
	}
}

// news names what has become of a part, so that its lead is told once.
func (t *Task) news() string {
	id := t.ID.String()[:8]
	switch {
	case t.Status == TaskStatusDone, t.Status == TaskStatusCancelled:
		return id + ":" + string(t.Status)
	case t.IsStopped():
		return fmt.Sprintf("%s:stopped:%d.%d", id, t.ExecutionAttempt, t.Turns)
	}
	return fmt.Sprintf("%s:%s:%d.%d", id, t.Status, t.ExecutionAttempt, t.Turns)
}

// howPartStands says for the lead of a part what has become of it.
func (t *Task) howPartStands() string {
	const longest = 400 // of what the agent has said; the lead can read the rest in a file
	last := ""
	if t.Result != nil {
		last = strings.TrimSpace(sanitize.Truncate(strings.Join(strings.Fields(*t.Result), " "), longest))
	}
	says := func(what string) string {
		if last == "" {
			return what + "."
		}
		return fmt.Sprintf("%s: %q", what, last)
	}
	switch {
	case t.Status == TaskStatusDone:
		return "is done."
	case t.Status == TaskStatusCancelled:
		return "was cancelled by the person."
	case t.IsStopped():
		return "was stopped by the person."
	case t.Status == TaskStatusFailed:
		return says("has failed")
	}
	return says(t.whyBlocked())
}

// whyBlocked says what a part cannot get past by itself. Its lead finds all of it in a file.
func (t *Task) whyBlocked() string {
	for _, m := range t.Inbox {
		switch {
		case !m.waits() || m.From.Kind != FromWallfacer:
		case m.About == AboutCheck:
			return "is blocked, because its work has failed its review several times"
		case m.About == AboutConflict:
			return "is blocked, because its work did not fit that of the task several times"
		case m.About == AboutVerdict:
			return "is blocked, because its work cannot be committed or merged"
		}
	}
	if len(t.Hooks) > 0 && t.Hooks[len(t.Hooks)-1].Outcome == hooks.Impossible {
		return "is blocked, because its review could not run"
	}
	return "is blocked"
}

// namesBefore names the parts that one still waits for.
func (s *Store) namesBefore(part *Task) string {
	var names []string
	for _, before := range s.unfinishedBefore(part) {
		name := "a part that is gone"
		if before != nil && before.Part != nil {
			name = before.Part.Name
			if before.Status == TaskStatusCancelled {
				name += ", which was cancelled"
			}
		}
		names = append(names, name)
	}
	return sentence.List(names, "and")
}
