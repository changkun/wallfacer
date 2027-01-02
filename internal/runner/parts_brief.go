// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// briefPart is brief for a part. Its agent is told what its lead has written and nothing of the
// other tasks, the notes and the budget, which are for the lead to think of.
func (x *taskRun) briefPart(given []store.Message, folder attachment.Folder) {
	work := prompts.Default.Part(prompts.PartData{
		Name: x.task.Part.Name, Do: x.task.Prompt, Reads: x.onlyReads(), Lead: parts.NameOfLead, Mark: letterMark,
		Task: x.leadsFolder().Path(wholeTaskFile), State: x.leadsFolder().Path(stateFile), Outbox: x.r.folderOf(x.id).Path(outboxFolder),
	})
	x.first.news, x.first.all = promptsFor(x.task, work, "", x.sayPartSoFar(), sayToPart(given, folder), asksForAnswers(given))
	x.others = x.first
}

// sayToPart is sayMessages for a part, of whose turns the lead reads the last answer and no other.
func sayToPart(given []store.Message, folder attachment.Folder) string {
	if len(given) == 0 {
		return ""
	}
	return paragraphs(sayMessages(given, folder), "End your turn with what the lead has to know of all your work. It reads only your last answer.")
}

// leadsFolder returns the folder in which the agents of all parts of a task read.
func (x *taskRun) leadsFolder() taskFolder { return x.r.folderOf(x.leadID()) }

// leadID returns the task that a part is of, and for any other task its own ID.
func (x *taskRun) leadID() uuid.UUID {
	if x.task.IsPart() {
		return x.task.Part.Lead
	}
	return x.id
}

// sayPartSoFar tells an agent that does not know the conversation what became of the part before.
// Its lead can have given the part to another agent when it did not get on.
func (x *taskRun) sayPartSoFar() string {
	_, knows := x.task.Conversations[x.flow.Steps[0].AgentSlug]
	last := lastAnswer(x.task)
	if knows || len(x.task.Conversations) == 0 {
		return sayLastTurn(last)
	}
	said := "Another agent has worked on this part before you, in the working copy that you have now. You take it over."
	if last != "" {
		said += " Its last turn ended with:\n\n" + last
	}
	if shown := partFile(x.task.Part.Name, evidence.FileName); x.leadsFolder().has(shown) {
		said = paragraphs(said, "What it has shown stands in "+x.leadsFolder().Path(shown)+".")
	}
	return said
}

// sayParts tells the agent of a task how it has others do parts of the work. It is empty when it
// cannot.
func (x *taskRun) sayParts() string {
	if !x.maySplit() {
		return ""
	}
	folder := x.r.folderOf(x.id)
	return prompts.Default.Parts(prompts.PartsData{
		File: folder.Path(planFile), Mark: parts.Mark, Folder: folder.Path(partsFolder), State: folder.Path(stateFile), Places: x.places(), Most: parts.Most, Reviews: sayReviews(),
	})
}

// places returns how many agents work at the same time in the workspace, or 0 without a limit.
func (x *taskRun) places() int {
	if own := x.r.choicesOf(x.r.homeOf(x.id)).MaxParallel; own != nil {
		return *own
	}
	return cmp.Or(x.r.settings().MaxParallelTasks, constants.DefaultMaxConcurrentTasks)
}

// sayWhereParts says where the agent of a task finds more of what its parts have come to, when
// it is told of them.
func (x *taskRun) sayWhereParts(given []store.Message) string {
	if !slices.ContainsFunc(given, func(m store.Message) bool { return m.About == store.AboutParts || m.From.Part != "" }) {
		return ""
	}
	folder := x.r.folderOf(x.id)
	return fmt.Sprintf("%s has all parts of your task, and %s/<name>/ what each has come to: answer.md, %s when it was to show something, and %s when something is against its work.",
		folder.Path(stateFile), folder.Path(partsFolder), evidence.FileName, againstPart)
}
