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
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Task Detail

## Overview

A task opens as a panel at the right, beside the page that it was opened on, and at full width if the person wants. **Each fact has one place in it.** Before, whether the work
holds stood on two tabs and above the title, and what had happened was told three
times. The parts are divided by the question that a person has:

| The question | The place |
|---|---|
| Where does it stand, and does it need me? | the line under the name, with the numbers of its pull requests, open or merged, as links to GitHub |
| What helps to decide: whose work is it, what was it asked for in, what has it taken? | the same line: the logo of the model, the spec, the time and the cost, and an issue only where it could not be closed. It goes on in a second one where the window is narrow |
| What else is known: model, project, workflow, tags, issue, branch, dates? | the details, at the end of **Overview** |
| What came out, what is open, what is proven, what was asked? | **Overview** |
| What has happened? | **Activity** |
| What has changed? | **Changes**, and **Preview** where the app can run |
| What can I do now? | at the right of its name in the panel, in the bar at full width; on a phone in its one menu, and the main step at the foot |

## Panel and full width

The address `/board?task=…&tab=…` shows a task, and `/plan?view=map&task=…` one that was opened on
the map of the plan (`taskIn` in `lib/links.ts` tells whether an address does). Every link to a task
leads to the board, from wherever it is.

`task/open/OpenTask.vue` shows the task while the address names one. It loads the
task, knows the way back, and shows `TaskPage.vue`, which takes the task and the name of the open
tab, and reports a change of tab. The names of tabs that are gone lead to where their content is
now: `verification` to Overview, `events` to Activity.

**A panel at the right.** `TaskPlace.vue` is a lifted card, 8 px from the edges of the page, and the
page goes on at its left. A press on another card shows that task in the panel, so a person reads
one after the other without going back.

- Its left edge is pulled to another width, 440 px at least and with 240 px left for the page. It is caught
  over all of its height, from 6 px outside of the border to 4 px inside. The bar is above the panel in depth, so
  the part beside the bar is in that (`panelEdge` in `asidePane.ts`). The width is remembered. `asidePane.ts` tells the page how much is taken: each page leaves that room at
  its right, the board and its lanes scroll by that much further, and the chat window stands beside the panel.
- What leads to the open task is marked (`useIsOpenHere`) and is brought into sight: a ring around a
  card, a filled row.
- A pane that the page has at its right, such as the work of a project, is hidden below the panel.
- **It is moved by its head**, by all that is not pressed there, the name included. From 4 px on a press is a
  pull. A moved panel keeps its width and stays inside of the page, 8 px from its edges. It stands below the bar,
  whose buttons stay in reach, and the page has all of its width and its own pane at the right again. Let go
  within 32 px of its place it is docked, and so it is by a double click. Escape during the pull puts it back.
- How far it is from its place is in `place.ts` for as long as the tab is loaded, also for the next task. In a
  window that becomes narrower it is moved as little as needed, and goes back when there is room.
- A card that goes to another column passes below the panel, docked or moved (`--z-moving`, `--z-panel`).
- The head has the name, the actions, **Full width** and the cross. A task that was opened from
  another page, or from a task that it is a part of, has the way back above its name.

**Full width** is chosen with the button in the head, and **Side panel** in the bar leads back.
`place.ts` keeps the choice while a task is open, also over a reload; the next task that is opened is
a panel again. A window up to 1100 px has no room for two panes, so a task takes all of the page there.

**The page below stays as it is.** At full width it is mounted, hidden (`.is-below`) and inert, so it is
there at once with all that was scrolled, filtered and dragged. What it has in the bar goes, with the
shortcuts of that. The navigation beside it is neither dimmed nor locked, since the task is no layer.

**The way back** is in the bar at full width, with the name of the page that it leads to:
"‹ Board", "‹ Shipping".

- It leads to the page before the first of the open tasks. From one task to the next, as by "Blocked
  by" or the list Running, it stays the same, and Back of the browser goes through the tasks one by one.
- What was before is read from the history of the tab, which a reload keeps. An address that was
  opened by itself leads back to the board.
- Escape goes the same way (`usePageOver` in `ui/layers.ts`), unless a dialog or a menu is open, which
  it closes, or the person writes beside the panel. In a field it leaves the field first. A message that was begun is kept in any case, see
  [Replying](#replying).
- The focus goes to the page, so that the arrow keys scroll it, and back to the card.
- A task that is deleted while it is open is left the same way. When another workspace is opened, its
  board is shown, because the page before belongs to the last one.

**One left edge.** The name, the tabs, all text and the field for the message are in a column of
760 px. **Changes** and **Preview** begin on the same edge and end with the window, because code and an
app need the width. The tabs stay below the bar while the rest scrolls, and the bar has the name of
the task once its heading is out of sight.

Under the name stand the state and since when ("Waiting for 2h", "Done 3h ago"), and beside them only what needs
the person or tells when it goes on (`task/notes.ts`, `besideState`): blocked, files to review. What
a check has found and why a task has failed are in Overview and not there.

```mermaid
flowchart LR
  P[OpenTask] --> D[TaskPage] --> S["TaskFacts<br/>one line"]
  D --> N["TaskActions<br/>what can be done"]
  D --> F["ReplyForm<br/>the next message"]
  D --> T["tabs"]
  T --> O["Overview<br/>result, open, proven,<br/>task, details"] & A["Activity<br/>the story"] & C[Changes] & V[Preview]
  O --> Q["AgentQuestion"] & K["TaskChecks<br/>lines of several sources"]
  C -- "comments on lines" --> R[reply.ts]
  F -- "text and files" --> R
  R -- "one message" --> G[agent]
```

## Overview, the tab

A task that waits is a handover: the page says what came out and what is left, and
the reading ends with a decision. The order is the same in every state, so that
nothing jumps when the state changes; only what stands first differs. The question of the agent
(`AgentQuestion.vue`) is before all of it, on the ground of what waits for the person. It is taken out
of the result (`question.ts`), so that it is there once. **Reply** leads to the field; a phone has the
field under the thumb, and no button for that.

| State | First |
|---|---|
| backlog | the text of the task, what it is blocked by, the requirements |
| at work | what the agent does now, and its last words, in a room of a fixed height (`WorkingNow.vue`) |
| waiting | the question, and the result (in `ui/LongText.vue`, which cuts a long one) |
| done | the result, and where it went (`TaskShipping.vue`) |
| failed | the reason, once: not also under the name |

Then follow what is open, one line for the rest of the checks, and closed **Task** and
**Details**. A long result is cut at half of the window, because what is open must be
seen without scrolling past the text; **More** opens it.

**Open** has a line for each thing that a person decides or the agent puts right: a merge that was
stopped, a pause after the turns without a person (these two are in `toSettle.ts`), a failed check,
each problem of a review by itself, a requirement without proof. Each line ends with one action: **Fix** sends the agent
exactly this line, **Rerun** repeats a check that could not run, **Retry merge** tries the merge again
(**Retry** where the work goes into a pull request), and **Resume** ends a pause. The actions are pale words at the right
edge, which are ink on the line under the pointer or with the focus; the one button with a frame is **Fix all**. Below a stopped merge are the output
of git and the files that Wallfacer can commit. The report of a check is in the inbox of the task already and goes to the agent with the next message,
so the text of Fix is short.

**A row of the page is a mark, words and an action.** Its mark, or its first word where it has none, is on the edge of the
column, and it is as high as a control (`--h-control`). There is no hairline between two rows. This holds for the lines of the
checks, the folded parts, the headings of the story, the commits and the bars of the timeline.

A row that has something behind it is pressed anywhere and has an arrow after its last word; one without has none. A
closed line of the checks has two lines of text at most, and where its words are cut, "…" stands in the place of the arrow.
Mark, logos and action stand beside the first line of the text.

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

One story, the oldest first and live at its end (`story.ts`): what the person wrote, the text of the task first,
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

`ReplyForm.vue` is there once, at the foot of the page, beside the pane in which the tabs scroll. A tab that has something for the message (what the app printed, what
others said) puts it into the store and emits `write`; the page gives the field
the focus. The field is one line until somebody uses it, and has no button to send until there is something to send. The
comments that go with the message are counted above the field, with a list of them on every tab but Changes, where they stand at their lines. It becomes one line again after a press elsewhere is over, because a tab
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

`TaskPage.test.ts` opens tasks in every state against a stand-in server and
presses what a person presses. `TaskActivity.test.ts` and `TaskChecks.test.ts` do it
for the story and the checks. `OpenTask.test.ts` goes to tasks and back over the board, with the history of a
browser, and to the panel and back to full width, and pulls the panel by its edge and its head. `diff`, `events`, `spans`, `faults`, `story`, `reply` and
`transcript` have tests of their own, and `dialogs.test.ts` covers the dialogs
that change a task. `lib/markdown.test.ts` holds the rules for text from
agents. The scenes `task-…` in `frontend/scripts/ui-shots/scenes.mjs` open tasks in
their states in a browser.

## Decisions

- An open task is no dialog. As a window over a dimmed page it was a frame around a
  frame, and locked the navigation while somebody read for minutes.
- It opens as a panel, because most visits are short: somebody answers a question and goes on to the
  next card. A page that covers the board has them go back each time.
- Full width is a choice, for the changes and the preview. It lasts while a task is open, so that the
  next visit to the board begins with the board in sight.
- The panel stands on the page and the page makes room, in place of a column that divides the card: the
  board keeps the width of its columns, and nothing in it moves when a task is opened.
- Where the panel was moved to is not remembered over a reload. It is moved to see what it covers now, and a
  panel that is found in the middle of a board later looks like a fault.
- The menu of the head has no commands to move it, because all in it is about the task. With the keyboard the
  panel is docked, and its width is set there.
- The task keeps the address of the board. Links in notices, messages and pull requests name it.
- No tab *Verification* and no tab *History*. Whether the result holds is a part of
  what came out, and the history of a task is what its agent did.
- The story is ordered by time, the oldest first, as a chat. An earlier version had
  the events the latest first and beside the steps, so a person had to put the two
  together.
- A phase of the summary has only its name, its text and its steps. The lists of its
  commands and tools said again what the steps show.
- The page keeps no copy of the task. It shows the one in the store, so it can
  never differ from the card.
- The field for the message is not a part of a tab. On each of them at another
  height, it looked like several fields, and Activity, where a person watches the
  agent, had none.
- The choices about waiting work (Done, Resume, Test) are not repeated in the
  tabs. They stand in one place that is always visible.
