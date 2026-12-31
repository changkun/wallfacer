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
updated: 2026-12-31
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
the files and the automation.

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
keep their own group, so that a look at the lanes changes nothing of the columns. A lane has the
ground that a column has. In a list, a group with nothing in it goes; a column stays.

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
until the server has started it. In an order other than Manual, tasks cannot be
moved within the backlog, since the place would mean nothing.

Right below the last card of Done is the line for what is over: **Archived** (`ArchivedTasks.vue`),
closed at first and loaded in pages, so its size never slows the board down, and beside it
**Trash** (`TrashDialog.vue`), a small sheet with one line for each task. A board without a Done
column has the line below all of its tasks.

Below the width of four columns they stand side by side and snap.

## A phone

At 768px and below, the board is one page that scrolls. It has no tabs, no menu **View**, and the
columns by status whatever was chosen in a wide window (`board.ts`). `folding.ts` gives the parts in
their order (`BELOW_EACH_OTHER` in `columns.ts`): Waiting, In progress, Done, Backlog. A part without
tasks is not there, and Done is closed until somebody opens it. The heading of a part has its name and
number and stays at the top while its tasks scroll by. `BoardFrame.vue` is this page, and also that of
a team and of the shown board of a server.

The **Work** of a project (`projects/WorkTab.vue`) is the same list there, in the same order: Waiting,
In progress, Merged with the button for its release, and Backlog. The backlog stands below what is
loaded for Merged, and comes with it, so that it does not move.

**A task that waits is a card with its steps**, those of `task/steps.ts` in both places, on a line of
their own at the left. Nothing that has to be pressed is at the right, where the round **New task**
button lies over the page. The page ends below that button (`--foot-room`).

**Every other task is a line**, `ui/ListLine.vue` in both places. At its left is the sign of its state.
Beside that is the name, which goes on in a second line and is cut only after that. What there is to
know now is below the name in grey, in one line: what is done and for how long, what the task waits for,
or where its changes are. A line without this is as high as a finger needs, 44px. All of it is one
press, which opens the task. **Start** is the main button of the open task, at the foot of the window.

Neither a line nor a card has a menu: the open task has all of it. What is done with the whole of
Done, **Archive all**, is in the line with **Archived**.

## Card

Below its title a card has what the next decision about its task needs. `facts.ts` decides it for
every layout by the state of the task, and no person chooses single facts:

| State | What the card has |
|---|---|
| Backlog | What the task is blocked by, with names, or when it starts |
| In progress | What is done now (`task/now.ts`), and for how long the agent or the check has worked, in whole minutes; a thin bar for a [budget](../../local/budgets.md) |
| Waiting | The question or the last sentence of its agent (`task/lastWords.ts`), or what has failed; how many requirements are proven; how long the person has been waited for |
| Done | The size of the change; the pull request that it was merged with, or else the branch it went to, "Merged", "Not merged" or "No changes" |

The number of a pull request is a link of its own above the one of the card (`landing/PullLink.vue`),
with a green mark while it is open and a purple one once it is merged. `landing/pulls.ts` says which
belong to a task: those in `pulls`, and those that each of its `merges` has kept. A card has one for
each folder at most, and never a line for it: an open one stands beside why the task waits, whose
note leaves the number out then, and a merged one where the branch would be. In a row it is always
among the facts, because the note there can be cut off.

A fact is there only where it tells the cards of the board apart (`tells` in `board.ts`): the model
when the tasks have more than one, the project when there are several, a tag unless all have it.
What the columns are made of is not repeated on their cards. The age is in the tooltip of the card.
The state is not written on it, because the column says it.

The step that moves the task forward is a button. A waiting task that leaves something open
(`leavesOpen` in `task/notes.ts`) has none for the merge: a check has not passed, a requirement has
no proof, or the agent asks something. The merge is in the menu then. A wait for GitHub or for
another task shows that alone, as the person is not waited for.

The line below the title has the same height whatever it says, so a card at work does not move the
others. While a task is at work, the line is only for what is done now: a check that runs, a conflict that
is resolved, or else what the agent does at this moment, which the
[list of agents](../../../docs/internals/agents.md#what-an-agent-does-at-this-moment) says. `steps/words.ts`
words it as in the open task. The notes stand below it, beside the tags. The time stays at the end of the
line, and the words before it give way. Of a file the line has only the name, and the tooltip of the title
has its folders and all of a long command. A light goes over the words from left to right (`ui/LiveWords.vue`), as in the sidebar under
Running and in the work of a project. It moves only the background, stands still for a person who wants
less motion, and does not run on a card that is out of sight. Large cards have all notes, the text, the spec, the cost and how far the base branch has gone
on, which is asked of the server only for them.

A routine is a card with the time of its next run. Running, pausing and editing it are in its menu,
from the same list of actions as those of a task (`task/actions.ts`).

On a phone a tag is not pressed: it is too small for a finger, and the card around it opens. The
frame of a card changes under a mouse only, since a finger leaves that look behind.

The arrow keys go from card to card, Enter opens one, and the filter finds words
in the title, the text and the tags, marking them on the card.

## Writing a task

`NewTaskDialog.vue` and `EditTaskDialog.vue` share `TaskForm.vue`. What is typed
lives in `newTask.ts` and in the storage of the browser until the task is added.
`taskForm.ts` turns the form into requests: one task, one for each paragraph, or
a routine when the task is to start again and again.

There is one button. When the task starts is one of its options: Backlog, Now, Date or Repeat. The
button is called after it, Start or Add, and the last choice between Backlog and Now is kept in the
browser.

The text is the window: it has no label and no frame ([why](agents-move-the-work.md#a-new-task)).
What is set is a row under it (`OptionRows.vue`), and what is not set is in **+**. Tags, Blocked by,
Budget, Workflow and the issue leave when they are closed empty (`options.ts`). The workflow has no
row while it is the one that the workspace has for new tasks. Requirements are text, so their row is
a field, and it stays while the window is open: one that goes when the person presses elsewhere
would move the button that they press.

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
- On a phone the backlog is the last. A person who takes out the phone looks for what needs them, what
  runs and what can go out; the backlog is the longest part and the one that needs nobody now. Done
  stands before it, where the work of a project has what is merged, and costs one line while it is closed.
- A line on a phone has no button. A ▷ before the names of some tasks moves these names away from the
  edge on which all others begin, and one behind the name lies under the round button.
- On a phone the note stands below the name and not beside it. Beside each other both are cut, and the
  first words of a name do not tell two tasks apart.
- A phone has no tabs for the columns. They hide what waits behind a press, and most of them are
  empty most of the time.
- An empty part is left out on a phone, and an empty column is not left out on a computer: there the
  columns explain the way of a task and take a card that is dragged.
- **Merge** is not offered on a card where something is open. The button would invite to accept what
  nobody has looked at, and a person who has can still find it in the menu.
- What a card shows is not ticked in a menu. Two sizes are a choice between whole cards.
- Which finished tasks are shown is chosen where they are, and not among what concerns all tasks.
- The archive is a part of the Done column and not a filter over it, so archived
  tasks are never mixed with current ones.
- One filled button per card. Two of them would make the person decide what the
  board already knows.
