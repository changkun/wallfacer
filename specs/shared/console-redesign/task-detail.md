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
Control, or a link. The dialog answers three questions in this order: where
does the task stand, what can I do next, and what has happened.

## Dialog

`task/open/TaskDialog.vue` is an `AppDialog` of full size. It takes the task and
the name of the open tab, and reports a change of tab to the page. The board
keeps both in the address, so a link leads to a tab and the back button closes
the task.

Above the title stand the state, its age, and the notes that the card shows too
(`task/notes.ts`): why the task waits or failed, and the verdict of its test.
Below it are two parts. On a phone the first stands above the second.

```mermaid
flowchart LR
  D[TaskDialog] --> S["TaskSide<br/>next step, settings,<br/>waits for, pull request"]
  D --> F["ReplyForm<br/>the next message"]
  D --> T["tabs"]
  T --> O[Overview] & A[Activity] & C[Changes] & V[Verification] & H[History] & L[Timeline]
  C -- "comments on lines" --> R[reply.ts]
  F -- "text and files" --> R
  R -- "one message" --> G[agent]
```

A task that has never started has only Overview and History.

## What can be done

`task/actions.ts` says which actions a task offers in its state, which of them
moves it forward, what each one asks before it acts, and which request it
sends. The card, the open task and the search all use it. The action that moves
the task forward is the one filled button; actions that throw work away stand
at the end and ask first.

A task that has stopped at a limit offers **Raise the limit** in place of
Resume. `LimitsDialog.vue` proposes what was spent plus the old limit, saves it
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

## Tabs

| Tab | Content | Module |
|---|---|---|
| Overview | the reason a task has stopped, its text, the last answer | |
| Activity | summary of the phases, the agents of a run that hand work to each other, every step or the output as it came | `transcript.ts`, `graph.ts`, `steps/` |
| Changes | commits, then all changes by file, with comments | `diff.ts`, `highlight.ts` |
| Verification | the result of the test, the rounds of the review | |
| History | events by day, cost by kind of work, earlier runs and texts | `events.ts` |
| Timeline | the steps on an axis of time with the cost, and the longest ones as a list | `spans.ts` |

Each module is plain TypeScript that reads what the server answers and is tested
without a page. What an agent did is read by `steps/`, from events
that are the same for every program. The chat uses it too.

While an agent works, the task changes on the live stream and `live.ts` asks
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
presses what a person presses. `diff`, `events`, `spans`, `reply`, `graph` and
`transcript` have tests of their own, and `dialogs.test.ts` covers the dialogs
that change a task. `lib/markdown.test.ts` holds the rules for text from
agents. The scenes `task-…` in `frontend/scripts/ui-shots/scenes.mjs` open tasks in
their states in a browser.

## Decisions

- The dialog lies over the page and is not a page of its own, because a person
  goes from task to task and back to the board.
- History is ordered by time, the latest first. Grouping events by kind hid what
  led to what.
- The dialog keeps no copy of the task. It shows the one in the store, so it can
  never differ from the card.
- The field for the message is not a part of a tab. On each of them at another
  height, it looked like several fields, and Activity, where a person watches the
  agent, had none.
- The choices about waiting work (Done, Resume, Test) are not repeated in the
  tabs. They stand in one place that is always visible.
