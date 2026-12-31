---
title: Agents move the work
status: validated
depends_on:
  - specs/shared/console-redesign/board.md
  - specs/shared/console-redesign/task-detail.md
affects:
  - frontend/src/board/
  - frontend/src/task/
  - frontend/src/plan/
  - frontend/src/files/
  - frontend/src/whiteboard/
  - frontend/src/shipping/CommitPage.vue
  - frontend/src/ui/ViewMenu.vue
  - frontend/src/lib/display.ts
  - frontend/src/agents/
  - frontend/src/routines/
effort: large
created: 2026-12-29
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Agents move the work

## Overview

The board, the list, the open task and the menu **Display** have the form of an issue tracker:
people move issues by hand and fill in their fields. Here agents move the work. A person does
four things: hands work over, answers, judges, and lets it go out. Every screen begins with the
one of these that is due, and shows what that decision needs.

The names of the states stay on every screen: Waiting, In progress, Backlog, Done.

## The board on a phone

One page that scrolls, without tabs and without a choice of layouts. In this order, a part only
when it has a task:

1. **Waiting**: each card has the reason and what is asked (see below), and the one step that
   fits. It is the first thing on the screen, so the number at **Board** in the bar leads to what
   it counts.
2. **In progress**: one line each, with what its agent does now.
3. **Done**: one closed line with the number. It opens in place.
4. **Backlog**: one line each, in the order in which they start. **Start** is on the page of the task.

The heading of a part is its name and its number, and stays at the top while its tasks scroll by.
[Board](board.md#a-phone) has the shape of a line, which the work of a project has as well.

## A card shows what matters in its state

| State | Below the title |
|---|---|
| Backlog | what it is blocked by, or when it starts |
| In progress | what the agent does now, since when, and a thin bar for a budget |
| Waiting | the question or the last sentence of the agent; or what failed; and how many requirements are proven, "2 of 3" |
| Done | the size of the change, and whether it is on the branch that it was for |

A fact is on a card only when it tells cards apart. The model is there when the tasks on the board
have more than one, the project when there is more than one, the person on the board of a team.
What the columns are made of is not repeated. The age is in the tooltip of the card, except for
Waiting, where it says how long the person has been waited for. One function decides this for all
layouts (`board/facts.ts`); nobody chooses facts one by one.

A routine is a card without a switch and without ▷: both are in its menu, and its next run is its
line.

An empty board on a computer shows its four columns with **New task** in the first.

## View: whole arrangements in place of parts

The menu is called **View**. It offers arrangements as small drawings of the board as it is now:
each task is a block in the color of its state, at the place where the arrangement would put it.
A press changes the page behind the menu at once.

- Board: **Columns** (one column for each group), **List**, **Lanes** (the states as columns, one
  lane for each group).
- Plan: **List**, **Columns** (by status), **Map**.

Below the drawings are two rows: **Group**, with the groups that divide something at this moment,
and **Order**. And **Cards**: Small or Large; large ones have the text, the spec and the cost too.
There are no properties to tick, no switch for empty groups (columns stay, groups of a list go)
and no reset.

Which finished tasks are shown belongs to them: the menu of the column Done has All, Week and
None beside **Archive**. In Plan the status filter is beside the search, and **Archived** is one of
its values.

What a person had chosen before is taken over: rows other than None become Lanes; what has no
place any more is dropped.

## An open task that waits is a handover

In this order, on one page:

1. The question of the agent, if it has one. It is the only part with a ground of its own, that of
   what waits for the person.
2. What the agent says it did, in its own words, at most the height of half a window; the rest
   opens.
3. What is open: each failed check, each problem of a review and each requirement without proof. A
   row has what is wrong and **Fix**, which sends it to the agent.
4. The reply field, always at the foot.
5. What is proven: one line, "5 passed", which opens.
6. The text of the task, closed.

**Merge** is the main button when nothing is open. While something is, it stands among the quiet
actions. The actions are in the bar over the page. On a phone they are in its one menu, and only the
main one has a button at the foot.

The state, the logo of the model, the spec, the time and the cost stand in one line under the name.
Everything else is among the details.

## Changes

A cut in a file is a thin line with the name of the function, never the text of git
(`@@ -25,6 +25,8 @@`). On a phone the page begins with the files, each with a bar for the size of its
change, and a press opens one.

## What agents made

**Files** begins with it and not with an empty editor: the pages as small pictures, then the
files that tasks changed last, each below its task. On a phone a folder is a page of its own and
an open file is its text alone, with a line at the foot that asks an agent about it.

A **drawing** has **Spec** and **Tasks** in the bar, for what an agent makes of it. On a phone it is
there to look at, and the line at the foot has an agent change it. Its tools come after **Edit**.

## A new task

One sheet with one field, which is that of the chat ([Text fields](text-fields.md#the-shape)): the
text, and in its last line **+** for all that can be added, **Aa**, `@`, when the task starts, the model and the button. Without a
frame the text could not be told from words that only stand there. Under the field is a row for each thing that is set, its name at the left and
its value on one line with the others. A row has no frame. What is not set is not there.

On a phone the sheet lies at the foot, and the board stays visible above. There it is the other way
round: what is set stands above the field, which is the lowest thing of the sheet, within reach of
the thumb and on the keyboard. It stays there while the rest scrolls.

When the task starts is a word that says where the task goes: **Backlog**, **Now**, a time or the days of a
routine. The panel behind it has the four ways, each with a line that says what happens (`ScheduleField.vue`). A phone has room for
less of a time, so it shows the day alone, and **Repeat** for a routine.

There is one button. The last choice between **Backlog** and **Now** is kept, and the button is called
after it: **Add** or **Start**. **Clear** is in the head once something is written.

Edit task, New routine, Edit routine, a task on the schedule, the task that fixes an error and the
task of a team are the same sheet. An event is one too, with its title in the place of the text and
rows for its values. The parts are in `styles/sheet.css`: `sheet`, and in it `sheet-write` for what is
written and `options` for the rows. `inspect.mjs` fails on a sheet whose field has no frame, whose
rows have one, and on a phone on one that has something below the field.

## Agents and routines

**Agents** says in one sentence beside each workflow what happens to a task in it, so that a
person can choose one without knowing what a workflow is. Below the workflows and the agents are the
tasks that are on their way, each with who has it now. How a workflow is read and changed is
in [Agents and workflows](../agents-and-workflows.md#the-page).

A **routine** hands over the same work again and again. Its row says what that brought last time and
when it is due next. It is written on the sheet of a new task, with Repeat.

## Tests

Through the components: the order of the parts and what is in them on a phone; a card of each
state; a fact that tells nothing apart is not there; each drawing has a block for each task; a
waiting task with something open has no main button, **Fix** sends exactly that, and one with
nothing open has **Merge**; a cut without the text of git; the button of a new task after each
choice.

## Decisions

- No layouts on a phone: what a person wants there is known, and a choice would hide it behind a
  menu.
- The drawings are made of the real tasks. An icon for "columns" says nothing about one's own
  board.
- Facts are decided by the board and not by the person. Ten boxes to tick ask a person to design
  the card.
