---
title: Board
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/board/
  - frontend/src/task/
  - frontend/src/styles/search.css
effort: medium
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Board

## Overview

Four columns of tasks: Backlog, In progress, Waiting, Done. The board shows
what needs a person, and lets the person move work forward without opening it.

## Page

`BoardPage.vue` holds the columns, the files of the workspace beside them, and
the open task above them (see [Task Detail](task-detail.md)). An open file takes
the place of the board under a tab of its own; the board stays alive behind it.
The page puts its controls into the top bar (`BoardActions.vue`): the filter,
the files, the automation and the trash.

`board.ts` sorts the tasks of the store into columns, through the filter and in
the order of the backlog. A workspace without a task shows the four columns, with **New task**
in the first one, and above them the board that the team has for the same repository
(`TeamOffer.vue`).

## View

`BoardViewMenu.vue` offers three arrangements in the menu **View** (`ui/ViewMenu.vue`): **Columns**,
one for each group; **List**; and **Lanes**, the states as columns with a lane across them for each
group. Each is a small drawing (`ui/ViewDrawing.vue`) with a block for each task that the filter
leaves, in the color of its state, at the place where the arrangement puts it. A press changes the
page behind the menu at once. The drawings are one group of radio buttons: Tab reaches the chosen
one, and the arrows choose.

Below them are **Group**, **Order** and, where there are cards, **Cards**: Small, or Large with
the text, the cost, the spec and all notes. A group is offered when it divides the tasks of this
moment, and stays offered while it is chosen. `grouping.ts` decides what is shown: without anything
that divides the tasks there are no lanes, neither in the menu nor on the page, and a list without
groups becomes columns by status, since one column would be a list. The lanes and the columns each
keep their own group, so that a look at the lanes changes nothing of the columns. In a list, a
group with nothing in it goes; a column stays.

The browser keeps what differs from the usual view (`stores/display.ts`), and what is no choice
any more counts as not chosen. What was kept before there were lanes is taken over once in
`convert.ts`.

## Columns

A header has the dot of the column's color, the name, the count, and what concerns the whole state
(`GroupControls.vue`): how many tasks may run; and for Done a menu with which finished tasks are
shown, All, Week or None, and **Archive**. While some are not shown, the header says how many, and a
press brings them back. While a filter is on, the count is "shown of all". **Archive** takes the
tasks that are shown, and says so when these are not all.

Dragging does two things. Inside the backlog it changes the order. From the
backlog into In progress it starts the task, and the card stays where it was
until the server has started it. In the order by impact, tasks cannot be moved
within the backlog, since the place would mean nothing.

Under Done stands the archive (`ArchivedTasks.vue`), closed at first and loaded
in pages, so its size never slows the board down.

Below the width of four columns they stand side by side and snap. A phone shows one at a time. It
has no menu **View**, and the columns by status whatever was chosen in a wide window.
The names of all of them, with their numbers, are above it (`BoardFrame.vue`): a press brings a
column into view, and the one in view is marked. A column does not repeat its name there, and
what can be done with all of its cards stands at its end. The bar keeps the filter, and **New task** is
the round button over the end of the column.

## Card

From top to bottom, each line only when there is something to say:

1. The title, which is the link to the task and covers the card.
2. Notes with a dot in the color of their tone (`task/notes.ts`): why it waits,
   why it failed, the verdict of its test, what it waits for, how far the base
   branch has gone on.
3. The question or the answer of the agent, or the error.
4. Tags as quiet text, priority and impact first. A press filters by the tag.
5. The place in the backlog, the model if it was chosen, the turns,
   the cost, the age. With a [budget](../../local/budgets.md), what is used of it
   stands in the place of the cost.
6. The next step as a button, with the other steps beside it. The rest is in the
   menu at the top right.

On a phone a tag is not pressed: it is too small for a finger, and the card around it opens.

The state is not written on the card, because the column says it. Color is spent
on notes, and on the short bar before a tag that a person gave, which has the
color of its name.

The arrow keys go from card to card, Enter opens one, and the filter finds words
in the title, the text and the tags, marking them on the card.

## Writing a task

`NewTaskDialog.vue` and `EditTaskDialog.vue` share `TaskForm.vue`. What is typed
lives in `newTask.ts` and in the storage of the browser until the task is added.
`taskForm.ts` turns the form into requests: one task, one for each paragraph, or
a routine when the task is to start again and again.

There is one button. When the task starts is one of its options: Later, Now, Date or Repeat. The
button is called after it, Start or Add, and the last choice between Later and Now is kept in the
browser.

The text is the window: it has no label and no frame. On a phone the text of a new task is
written [at the foot](shell.md#the-bar-at-the-foot-of-a-phone) with its options right above,
and that of a task that exists takes all of the height. Under it is one line (`OptionLine.vue`) of controls that show their value. One
that nobody has changed is grey, a changed one is ink. Tags, Blocked by, Requirements and
Budget are not there until somebody adds them from **+** or the task has them, and leave
when they are closed empty (`options.ts`). Requirements are text, so they are a small
field between the prompt and the line, and it leaves only by its cross: a field that goes
when the person presses elsewhere would move the button that they press.

The form on the board of a team (`team/TeamTaskFields.vue`) is made of the same parts.

## Automation

`AutomationMenu.vue` opens the six switches (`AutomationSwitches.vue`), which
the Settings show too. A switch shows what the server has stored. The button is
marked while one of them is on.

## Tests

The tests in `src/board/` and `src/task/` drive the columns, the card, the
filter, the order, the archive, the trash and the forms through what a person
sees and what the server is sent. The scene `board` in
`frontend/scripts/ui-shots/scenes.mjs` opens the board in a browser.

## Decisions

- A new task is written in a dialog, reachable from every page with `n`, and not
  in a card at the top of the backlog. The form needs the width, and the board
  behind it does not move.
- Failed tasks stand in Waiting. Both need a person.
- The arrangements are drawn from the real tasks. A symbol of columns says nothing about one's own
  board, and the drawing shows what a group would do before it is chosen.
- What a card shows is not ticked in a menu. Two sizes are a choice between whole cards.
- Which finished tasks are shown is chosen where they are, and not among what concerns all tasks.
- The archive is a part of the Done column and not a filter over it, so archived
  tasks are never mixed with current ones.
- One filled button per card. Two of them would make the person decide what the
  board already knows.
