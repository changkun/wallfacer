---
title: Task Detail
status: complete
depends_on:
  - specs/shared/console-redesign/board.md
affects:
  - frontend/src/task/
  - frontend/src/steps/
  - frontend/src/styles/syntax.css
effort: large
created: 2026-09-05
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Task Detail

## Overview

A task opens in a dialog over the page that named it: the board, Mission
Control, or a link. **Each fact has one place in it.** Before, whether the work
holds stood on two tabs and above the title, and what had happened was told three
times. The parts are divided by the question that a person has:

| The question | The place |
|---|---|
| Where does it stand, and does it need me? | the line above the title |
| What is it: model, budget, tags, issue? | the line under the title, which goes on in a second one where the window is narrow. On a phone it is the first line of **Overview**, so that only the title and the tabs stand above the content, and has what helps to decide: the model, the spec, the time and the cost, and an issue only where it could not be closed. The project, the workflow, the issue and the tags are among the details there |
| What came out, what is open, what is proven, what was asked? | **Overview** |
| What has happened? | **Activity** |
| What has changed? | **Changes**, and **Preview** where the app can run |
| What can I do now? | at the end of the tabs; on a phone in one menu beside the title, and the main step at the foot |

## Dialog

`task/open/TaskDialog.vue` is an `AppDialog` of full size. It takes the task and
the name of the open tab, and reports a change of tab to the page. The board
keeps both in the address, so a link leads to a tab and the back button closes
the task. The names of tabs that are gone lead to where their content is now:
`verification` to Overview, `events` to Activity.

Above the title stand the state and since when ("Waiting for 2h", "Done 3h ago"), and beside them only what needs
the person or tells when it goes on (`task/notes.ts`, `besideState`): blocked, files to review. What
a check has found and why a task has failed are in Overview and not there.

```mermaid
flowchart LR
  D[TaskDialog] --> S["TaskFacts<br/>one line"]
  D --> N["TaskActions<br/>what can be done"]
  D --> F["ReplyForm<br/>the next message"]
  D --> T["tabs"]
  T --> O["Overview<br/>result, open, proven,<br/>prompt, details"] & A["Activity<br/>the story"] & C[Changes] & P[Preview]
  O --> K["TaskChecks<br/>lines of several sources"]
  C -- "comments on lines" --> R[reply.ts]
  F -- "text and files" --> R
  R -- "one message" --> G[agent]
```

## Overview, the tab

A task that waits is a handover: the page says what came out and what is left, and
the reading ends with a decision. The order is the same in every state, so that
nothing jumps when the state changes; only what stands first differs.

| State | First |
|---|---|
| backlog | the prompt, what it is blocked by, the requirements |
| at work | what the agent does now, and its last words, in a room of a fixed height (`WorkingNow.vue`) |
| waiting | the result (`AgentResult.vue`) |
| done | the result, and where it went (`TaskShipping.vue`) |
| failed | the reason, once: not also above the title |

Then follow what is open, one line for the rest of the checks, and closed the prompt and
the details. A long result is cut at half of the window, because what is open must be
seen without scrolling past the text; **More** opens it.

**Open** has a line for each thing that a person decides or the agent puts right: a merge that was
stopped, a pause after the turns without a person, a question (these three are in `toSettle.ts`), a failed check,
each problem of a review by itself, a requirement without proof. The question is taken out of the result above it
(`question.ts`), so that it stands there once. Each line has one button: **Fix** sends the agent exactly this line,
**Reply** leads to the field, **Rerun** repeats a check that could not run, **Retry merge** tries the merge again
(**Retry** where the work goes into a pull request), and **Resume** ends a pause. Below a stopped merge are the output
of git and the files that Wallfacer can commit. The report of a check is in the inbox of the task already and goes to the agent with the next message,
so the text of Fix is short.

A line that has something behind it is pressed anywhere and has an arrow; one without has none. The arrow stands before
the mark, and on a phone after the last word, where it takes no width from the text: the mark is on the edge of the text
there. A closed line has two lines of text at most, and where its words are cut, "…" stands in the place of the arrow.
Mark, arrow, logos and button stand beside the first line of the text.

**Merge is the main step only when nothing is open.** One function decides that, `leavesOpen` in `task/notes.ts`, and
every screen that offers a main step asks it through `useTaskActions().main`: the card, the page, the start page and
the plan. So they never disagree (`board/merging.test.ts` has each case on the card and on the page). Merge can be
pressed all the same, because a check can be wrong: it is in the menu then, on the card and on the page. What an open
pull request says does not count, because to accept the work is what brings that up to date.

- The lines come from several sources: the requirements with what the agent has
  shown (`requirementChecks.ts`) and the hooks with the reviews (`hookChecks.ts`). A source gives
  lines of the one type in `checks.ts`, and the list does not know what they are.
- What the agent shows is its word: it is counted as proven, never as passed, and its mark is grey. Green and red are for
  what Wallfacer itself has run.
- In the backlog there are only requirements, so the list is called that, and it
  has no marks.
- A source says how many lines it will have (`room`) before it is loaded, and the list keeps that room.

## Activity

One story, the oldest first and live at its end (`story.ts`): what the person wrote,
what the agent said, its steps, and what has happened to the task ("Started",
"Test started", "Done"), each at its place. What has happened is a quiet line
with its time.

- **Headings.** The phases of the summary are the headings, each with how long it
  took; when it was and what it cost is its tooltip. Where there is no summary (yet) the turns are. A heading folds
  the steps below it. What the person wrote and what has happened to the task stands
  between the headings, so the folded story is the summary of the task.
- **What is open.** Phases are folded and turns are open, because the name of a phase
  says what happened and the number of a turn does not. What has happened while the
  person was looking stays open, so nothing closes under their eyes.
- **Earlier attempts** are folded at the beginning.
- **Agents.** Where several agents share the work, each heading names the one that did it.
- **Views**: *Steps* and *Timeline* (the drawing of the workflow, the
  bars, and the usage by activity). What is needed now and then is in one menu: filter, expand, raw output, log.

## What can be done

`task/actions.ts` says which actions a task offers in its state, which of them
moves it forward, what each one asks before it acts, and which request it
sends. The card, the open task and the search all use it. The action that moves
the task forward is the one filled button; actions that throw work away stand
at the end and ask first.

A task that has stopped at a limit offers **Raise the limit** in place of
Resume. *Since then nothing stops at a limit, see [Budgets](../../local/budgets.md), and the
dialog is gone.* `LimitsDialog.vue` proposes what was spent plus the old limit, saves it
and goes on in the same session. Changing the task itself is possible in the
backlog only (`EditTaskDialog.vue`). Both dialogs hang in the frame of the
console (`TaskDialogs.vue`), so every page can open them.

## Replying

`reply.ts` holds the reply while it is written: one text, and comments on lines
of the changes. It belongs to the task and not to a tab, so nothing is lost when
the person looks at another tab. Everything goes to the agent as one message.
Comments name the file and the line, and quote the line.

`ReplyForm.vue` is there once, at the foot of the dialog, and the tabs scroll
beneath it. A tab that has something for the message (what the app printed, what
others said) puts it into the store and emits `write`; the dialog gives the field
the focus. The field is one line until somebody uses it, and has no button to send until there is something to send. The
comments that go with the message are listed on every tab but Changes, where they stand at their lines. It becomes one line again after a press elsewhere is over, because a tab
that is read at its end moves with it and the press would miss. When the field
grows, a tab that is read at its end stays there (`ui/keptEnd.ts`) and any other
does not move.

## Modules

| Module | What it does |
|---|---|
| `checks.ts` | the one type for a line of Checks, and for a source of them |
| `requirementChecks.ts`, `hookChecks.ts` | the sources |
| `problems.ts`, `verdicts.ts` | the problems that a review has found |
| `question.ts` | the question at the end of an answer |
| `story.ts` | the story of a task, out of its events, its turns and its summary |
| `events.ts` | what an event means, in a few words |
| `transcript.ts`, `steps/` | the steps of the agent and its raw output |
| `spans.ts` | the timeline |
| `diff.ts`, `definition.ts`, `highlight.ts` | the changes, and the function that a part of them is in |

Each is plain TypeScript that reads what the server answers and is tested without a
page. What an agent did is read by `steps/`, from events that are the same for every
program. The chat uses it too.

While an agent works, the task changes on the live stream and `ui/keepFresh.ts` asks
again for what is on screen. What was loaded stays visible while it is asked for
again. A part that cannot be loaded says so with a button to try again, and
leaves the others alone.

## Text from agents

The words of people and agents are drawn by `ui/MarkdownText.vue`: Markdown,
with every piece of HTML shown as text and pictures as links. Files use
`renderDocument` of `lib/markdown.ts`, which keeps harmless HTML. Nothing else
reaches `v-html`, because the page holds the key of a server that starts
programs.

## Tests

`TaskDialog.test.ts` opens tasks in every state against a stand-in server and
presses what a person presses. `TaskActivity.test.ts` and `TaskChecks.test.ts` do it
for the story and the checks. `diff`, `events`, `spans`, `faults`, `story`, `reply` and
`transcript` have tests of their own, and `dialogs.test.ts` covers the dialogs
that change a task. `lib/markdown.test.ts` holds the rules for text from
agents. The scenes `task-…` in `frontend/scripts/ui-shots/scenes.mjs` open tasks in
their states in a browser.

## Decisions

- The dialog lies over the page and is not a page of its own, because a person
  goes from task to task and back to the board.
- No tab *Verification* and no tab *History*. Whether the result holds is a part of
  what came out, and the history of a task is what its agent did.
- The story is ordered by time, the oldest first, as a chat. An earlier version had
  the events the latest first and beside the steps, so a person had to put the two
  together.
- A phase of the summary has only its name, its text and its steps. The lists of its
  commands and tools said again what the steps show.
- The dialog keeps no copy of the task. It shows the one in the store, so it can
  never differ from the card.
- The field for the message is not a part of a tab. On each of them at another
  height, it looked like several fields, and Activity, where a person watches the
  agent, had none.
- The choices about waiting work (Done, Resume, Test) are not repeated in the
  tabs. They stand in one place that is always visible.
