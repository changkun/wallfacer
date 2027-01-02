// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/store"
)

// briefing is what the agents of a run are told about its task: what is new, for one that
// knows the conversation, and everything, for one that does not.
type briefing struct{ news, all string }

// foldersOfWallfacer follows all that names a folder outside the work. Agents have begun their
// answers with what they found in these, and the person did not know what they meant.
const foldersOfWallfacer = "These folders for pages, messages and notes belong to Wallfacer and not to the work. Do not mention them in your answer, nor that you looked into them."

// brief reads what was said to the task and puts it into words, for the first agent and for
// the others. What another task asks is the affair of the first one: the others get what it
// answers.
func (x *taskRun) brief(given []store.Message) {
	task, folder := x.task, x.store.FilesOf(x.id)
	if task.IsPart() {
		x.briefPart(given, folder)
		return
	}
	beside := paragraphs(page.Of(x.store.DataDir()).Tell(), x.store.Projects().Tell(task.Project), x.r.tellOfSpecs(x.taskRecord), x.r.tellOfOthers(x.taskRecord), x.r.tellOfNotes(x.taskRecord, task), foldersOfWallfacer)
	news := paragraphs(sayMessages(given, folder), x.sayWhereParts(given))
	x.first.news, x.first.all = promptsFor(task, folder.Tell(task.Prompt, task.Files), beside, sayLastTurn(lastAnswer(task)), news, asksForAnswers(given))
	said := sayMessages(slices.DeleteFunc(slices.Clone(given), func(m store.Message) bool { return m.From.Kind == store.FromTask }), folder)
	x.others = briefing{news: said, all: paragraphs(folder.Tell(task.Prompt, task.Files), beside, said)}
}

// tell returns what the agent of a step is told: prompt when it knows the conversation, and
// fresh when it does not.
func (x *taskRun) tell(w *worker, step flow.Step, in flow.Input) (prompt, fresh string) {
	about := x.others
	if step.AgentSlug == x.flow.Steps[0].AgentSlug {
		about = x.first
	}
	now := paragraphs(x.sayBack(in.Back), x.sayAsked(in.Asked), x.sayReturned(in))
	handing := x.sayHanding(w, in.HandsTo)
	verdict := ""
	if w.judges {
		verdict = howToJudge
	}
	always, again := x.sayAlways(w)
	fresh = paragraphs(about.all, always, x.sayCrew(w), x.sayAnswers(in.Answers), now, handing, verdict)
	w.fresh = fresh

	fromOthers := slices.DeleteFunc(slices.Clone(in.Answers), func(a flow.Answer) bool { return w.knows[a.Agent] == a.Text })
	news := about.news
	if w.knowsNews {
		news = ""
	}
	if w.knowsHanding {
		handing = ""
	}
	if prompt = paragraphs(news, x.sayAnswers(fromOthers), now, handing); prompt == "" {
		prompt = goOnPrompt
	}
	prompt = paragraphs(prompt, again, verdict)

	w.knowsNews, w.knowsHanding = true, len(in.HandsTo) > 0
	for _, a := range in.Answers {
		w.knows[a.Agent] = a.Text
	}
	return prompt, fresh
}

// sayAlways returns what an agent has to know in all of its turns: how it shows what it has
// checked, and how it has others do parts of the work. Of that, again is for one that goes on. It
// is only a reminder, unless the agent was told something else in this conversation or nothing.
func (x *taskRun) sayAlways(w *worker) (all, again string) {
	shows := x.sayEvidence(w)
	if all = paragraphs(shows, x.sayParts()); all == "" {
		return "", ""
	}
	sum := sha256.Sum256([]byte(all + "\x00" + strings.Join(x.shows.given, "\x00")))
	if w.told = hex.EncodeToString(sum[:8]); w.told != w.talk.Told {
		return all, all
	}
	if shows == "" {
		return all, ""
	}
	return all, fmt.Sprintf("When you change files, test your work again, and then bring %s up to date, after your last change. Do not mention it in your answer.", x.evidenceFile())
}

const howToJudge = "Judge whether the work is good enough to stay as it is. When it is not, say what has to change. " +
	"End your answer with a line that says only PASS or FAIL. An answer without such a line counts as FAIL."

// titleOf returns the name of an agent, in quotes.
func (x *taskRun) titleOf(slug string) string { return fmt.Sprintf("%q", x.nameOf(slug)) }

func (x *taskRun) nameOf(slug string) string {
	if role, ok := x.r.agents.get().Get(slug); ok && role.Title != "" {
		return role.Title
	}
	return slug
}

// sayCrew tells an agent that it is one of several. In a dynamic flow the ones that it can
// hand work to are named instead.
func (x *taskRun) sayCrew(w *worker) string {
	if len(x.flow.Steps) < 2 || x.flow.Dynamic {
		return ""
	}
	titles := make([]string, len(x.flow.Steps))
	for i, step := range x.flow.Steps {
		titles[i] = x.titleOf(step.AgentSlug)
	}
	return fmt.Sprintf("Several agents work on this task, in this order: %s. You are %s.", strings.Join(titles, ", "), x.titleOf(w.role.Slug))
}

func (x *taskRun) sayAnswers(answers []flow.Answer) string {
	said := make([]string, len(answers))
	for i, a := range answers {
		said[i] = fmt.Sprintf("The agent %s has ended its part with:\n\n%s", x.titleOf(a.Agent), a.Text)
	}
	return paragraphs(said...)
}

func (x *taskRun) sayBack(back []flow.Answer) string {
	if len(back) == 0 {
		return ""
	}
	said := make([]string, len(back))
	for i, b := range back {
		said[i] = x.sayNotPassed(b)
	}
	return paragraphs(append(said, "Put this right. End your turn with what has changed.")...)
}

func (x *taskRun) sayNotPassed(verdict flow.Answer) string {
	return fmt.Sprintf("The agent %s has judged the work, and it does not pass:\n\n%s", x.titleOf(verdict.Agent), verdict.Text)
}

func (x *taskRun) sayAsked(asked *flow.Answer) string {
	if asked == nil {
		return ""
	}
	return fmt.Sprintf("The agent %s hands this on to you, and gets the text that you end your turn with:\n\n%s", x.titleOf(asked.Agent), asked.Text)
}

func (x *taskRun) sayReturned(in flow.Input) string {
	if len(in.Returned) == 0 {
		return ""
	}
	said := make([]string, len(in.Returned))
	for i, a := range in.Returned {
		said[i] = fmt.Sprintf("The agent %s has ended what you handed on to it with:\n\n%s", x.titleOf(a.Agent), a.Text)
	}
	if len(in.HandsTo) == 0 {
		said = append(said, "No more work can be handed on in this run. Finish it yourself.")
	}
	return paragraphs(said...)
}

// sayHanding tells an agent who the others are and how it hands work to them.
func (x *taskRun) sayHanding(w *worker, to []flow.Step) string {
	if len(to) == 0 {
		return ""
	}
	var who strings.Builder
	for _, step := range to {
		role, _ := x.r.agents.get().Get(step.AgentSlug)
		fmt.Fprintf(&who, "\n- %s: %s", step.AgentSlug, strings.Join(slices.DeleteFunc([]string{role.Title, role.Description}, func(s string) bool { return s == "" }), ". "))
	}
	how := fmt.Sprintf("To hand on work, end your answer with a line that says only %q and, after it, these lines:", letterMark)
	if bindingFor(w.role).Workspace {
		how = fmt.Sprintf("To hand on work, write a file such as %s/outbox/%s.md with these lines. If you cannot write there, put them at the end of your answer, after a line that says only %q:",
			x.r.folderOf(x.id).Path("."), to[0].AgentSlug, letterMark)
	}
	return fmt.Sprintf(`These agents work on the task with you, and only on what you hand to them:
%s

%s

to: %s

<what to do, with all that the agent has to know beside the task>

Then end your turn. They work one after the other, and their answers start your next turn. When nothing is left to hand on, end your turn with what the work has come to.`,
		who.String(), how, to[0].AgentSlug)
}
