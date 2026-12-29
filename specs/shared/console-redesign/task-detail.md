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
| What was asked, what came out, does it hold? | **Overview** |
| What has happened? | **Activity** |
| What has changed? | **Changes**, and **Preview** where the app can run |
| What can I do now? | beside the tabs, above the facts |

## Dialog

`task/open/TaskDialog.vue` is an `AppDialog` of full size. It takes the task and
the name of the open tab, and reports a change of tab to the page. The board
keeps both in the address, so a link leads to a tab and the back button closes
the task. The names of tabs that are gone lead to where their content is now:
`verification` to Overview, `events` to Activity.

Above the title stand the state and since when ("Waiting for 2h", "Done 3h ago"), and beside them only what needs
the person or tells when it goes on (`task/notes.ts`, `besideState`): blocked, failed, files to review. What
a check has found is in Checks and not there.

```mermaid
flowchart LR
  D[TaskDialog] --> S["TaskSide<br/>next step, facts,<br/>blocked by, pull request"]
  D --> F["ReplyForm<br/>the next message"]
  D --> T["tabs"]
  T --> O["Overview<br/>result, checks, prompt"] & A["Activity<br/>the story"] & C[Changes] & P[Preview]
  O --> K["TaskChecks<br/>lines of several sources"]
  C -- "comments on lines" --> R[reply.ts]
  F -- "text and files" --> R
  R -- "one message" --> G[agent]
```

## Overview, the tab

**Once the agent has stopped:** the result, the checks, the prompt. **Before:** the
prompt and the checks. The texts stand on the page, without a box around them.

**Checks** is one list with one line for each thing that was checked, and its state
as a small mark at the end. A press on a line opens what there is for it in place:
a picture, an output, a report, the problems that a review has found.

- The lines come from several sources: the requirements with what the agent has
  shown (`requirementChecks.ts`), the hooks, the test, the review. A source gives
  lines of the one type in `checks.ts`, and the list does not know what they are.
- What the agent shows is its word, so it has a grey mark. Green and red are for
  what Wallfacer itself has run.
- In the backlog there are only requirements, so the list is called that, and it
  has no marks.
- A review is a line with its worst problem in one sentence. Open, it has a line for
  each problem: the file and line, one sentence, and what became of it. A press on
  that shows why it matters, how to see it, and what the reviewer and the agent said
  about it. `faults.ts` reads this out of the texts of the debate; what it cannot read
  is shown as it was written, at the end.

## Activity

One story, the oldest first and live at its end (`story.ts`): what the person wrote,
what the agent said, its steps, and what has happened to the task ("Started",
"Test started", "Done"), each at its place. What has happened is a quiet line
with its time.

- **Headings.** The phases of the summary are the headings, each with its time and
  how long it took. Where there is no summary (yet) the turns are. A heading folds
  the steps below it. What the person wrote and what has happened to the task stands
  between the headings, so the folded story is the summary of the task.
- **What is open.** Phases are folded and turns are open, because the name of a phase
  says what happened and the number of a turn does not. What has happened while the
  person was looking stays open, so nothing closes under their eyes.
- **Earlier attempts** are folded at the beginning.
- **Agents.** Where several agents share the work, each heading names the one that did it.
- **Views**, at the right of the head: *Steps*, *Timeline* (the drawing of the workflow, the
  bars, and the usage by activity), *Raw output*. The filter of the steps and the log are in the same head.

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
the focus. The field is one line until somebody uses it or something goes with the
message. It becomes one line again after a press elsewhere is over, because a tab
that is read at its end moves with it and the press would miss. When the field
grows, a tab that is read at its end stays there (`ui/keptEnd.ts`) and any other
does not move.

## Modules

| Module | What it does |
|---|---|
| `checks.ts` | the one type for a line of Checks, and for a source of them |
| `requirementChecks.ts`, `testCheck.ts`, `reviewCheck.ts` | the sources |
| `faults.ts` | the problems of a review, out of the texts of its rounds |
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
