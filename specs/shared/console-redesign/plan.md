---
title: Plan
status: complete
depends_on:
  - specs/shared/console-redesign/chat.md
affects:
  - frontend/src/plan/
  - frontend/src/stores/specs.ts
  - frontend/src/lib/links.ts
  - frontend/src/styles/prose.css
effort: large
created: 2026-09-05
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Plan

## Overview

`PlanPage.vue` has three views (`view.ts`): this list with its page (`SpecsView.vue`), a
[column for each status](#columns) (`SpecColumns.vue`), and the map of what depends on what
([Secondary Screens](secondary-screens.md#map-of-the-plan)). The address decides: `?view=map`,
`?view=columns` and `?view=list`, and a spec or a task is in the list. An address without any of
them, such as that of the navigation, gets the view that was chosen last in place of itself
(`useWholeAddress`), so that Back leads from one view to the other.

They are chosen in the menu **View** (`PlanViewMenu.vue`), which is the one of the
[board](board.md#view) and stands at the same place in all three. It draws them with the specs, and
the map with the tasks too: the server works out the map, so it is asked for it only while the menu
is open. Below the drawings are the groups of the list, and the order of the list and the columns.
What is searched for stays when the view changes. A phone has no columns.

A list beside a page. The list has everything that can be read in the plan; the
page shows one of it: a spec, the roadmap of a folder, or the text of a task.
The person reads, sees what comes next, and does it from the same place.

## What a spec is known by

A workspace has several folders, and two of them can hold the same path. A spec
is its folder and its path, in the store (`stores/specs.ts`), in every request,
and in the address: `/plan?spec=specs/a.md&folder=/home/ada/lib`. The folder is
in the address only where the workspace has several. An address without one means
the first folder that has the path. `/plan?task=<id>` opens the text of a task.

The address decides what is open. Another page can move the focus in the store
instead, and the address follows (`usePlanAddress.ts`).

## What the server says

The tree that the server sends holds the header of every spec, whether it can be
dispatched, and what it waits for. The console reads no header and has no rules
of its own about it. It cuts the header off the text at the same line as the
server (`specText.ts`), because a comment is kept by its line in the text.

The tree and the open file are streamed, so both follow a change on disk. A tree
that could not be loaded shows an error with **Try again**.

## What comes next

While the address names no spec and no task, the page beside the list is `NextSteps.vue`: the specs that a
person can go on with, each with the one button that its page has too (`steps.ts`). `urgency` in
`next.ts` decides which these are and puts those first that are nearest to their end. Plan is
about specs, so the tasks that wait are one row, which leads to the board. In a
workspace without specs the same page says what a spec is and begins one in the chat; it has no
heading then, and while there are no tasks either, there is neither a list nor the menu **View**.

## List

`SpecList.vue`, from the top, every one a row of the same height and without a line between them: the search with the status beside it, the finished specs whose code has changed, the offer
to add missing headers, the roadmaps and the specs, and below them the tasks (`TaskPrompts.vue`). Where the list is the whole page, the search
and the status are in the bar as on every other page, and the list begins with the row Next steps. A phone
has a field at its foot in place of the button New: a few words, which go to a new chat with the command
for a spec (`chat/AskField.vue`). By folder, each
folder of the workspace has its tree, closed at first. By status, by project or without groups,
every spec stands by itself in one list over all folders, with the groups open at first: a spec
and the one above it can belong to two groups, and a tree torn apart would show neither.
A project is a group only while several are shown together; a view that has it kept falls back
to the folders. The status is one, or **Open**, which is all that is neither complete nor archived.
**All** is without the archived specs, and **Archived** has only them.

`useSpecRows.ts` puts together the filter, the groups, the order and what is folded, and
`tree.ts` makes the rows. While a filter narrows the list, everything in it is open, and what is
folded then is forgotten with the next filter.

A row is one line: the name, and at its end the marks (`SpecMarks.vue`), of which the state is
the last. `marks.ts` decides which there are: only what tells the specs apart that are listed. The
state is there when they have more than one and the head of the group does not say it, the day when
it is what they are ordered by, and the task while somebody works on it. The day, the task and the
state have a width of their own and keep it where a spec has none. Before the name are only the controls: the arrow of what has specs below it, and the
box of what can be dispatched. `SpecTree.vue` is one stop for Tab. Arrow keys, Home and End
move, Enter opens, Space selects what can be dispatched, and Shift extends the
selection.

`OutdatedSpecs.vue` is one row that is pressed as a whole. It narrows the list to these specs,
whatever status was chosen, and only then offers to confirm all of them, at the end of the same row. It looks by itself:
when the plan opens, when the page is seen again, and every five minutes.

The list is 200 to 520 px wide and folds to a strip of 30 px. Its hairline is that of
[every list at the side](tokens-and-primitives.md#a-list-at-the-side).

## Columns

`SpecColumns.vue` has a column for each status that at least one spec has, so that the cards get
the room, and one for the documents. A search moves no column: one without a match stays, empty.
The frame, the columns and folding
them are those of the board (`board/BoardFrame.vue`, `board/BoardColumn.vue`). A card
(`SpecCard.vue`) is a link to the spec, which opens in the list, and Back returns. Below the title
is how many specs block it, the folder or the project where there are several, and the marks of the
list without the state. Archived specs are not there: they are a status of the list.

## Page of a spec

`SpecPage.vue`: a spec is a text, and it begins at once. Above it are the title and one
line with the status, what speaks against going on, the button for the next step
(`next.ts` names it, and a second one where the question has two answers), and **More**. That
opens the facts (`SpecFacts.vue`): the file, the task, the pull request, open or
merged, what the spec depends on and affects. A name is shown wherever there is one: the title of a
dependency, the title and state of the task. On a phone the next step is at the foot of the
page (`ui/AtFoot.vue`). What is needed less often is in the menu of the bar
(`SpecMenu.vue`): break down, undispatch, unlink, reopen, archive.

A complete spec whose files have changed is outdated, like one with the status `stale`.
Every spec in the store has its status as it is shown (`state` in `stores/specs.ts`), so the
list, its groups and filter, the columns and the page have one word and one mark for both. Nobody has to agree first: Reopen makes either a draft again. "Code changed" opens
what has changed (`SpecChanges.vue`): the patch of the files in `affects` between the last
commit before the check counts, the end of the day of the last update, and `HEAD`.

An action that reaches further than this spec asks first and names what it
reaches: archiving with specs below, undispatching a task that runs, breaking
down, dispatching before what should come first.

## Text

`ReadingView.vue` shows a text of any of the three pages. From 820 px on, a
column beside it holds the contents or the comments, two words above it, and stays in view. The
text is 760 px wide at most, and text and column stand in the page as one (`PageFrame`, width `text`), so that the text keeps
its place when the column changes. Below that, the contents are behind a button of the bar (`ContentsButton.vue`), and comments open
in the text, below the block that they are about (`BelowLine.vue`): who reads one sees its
lines. Nothing lies over the text or the header at any width. A link to another spec opens it
in the plan. The place where a text was left is kept with each step of the
history (`ui/keptScroll.ts`).

## Comments

`comments.ts` holds the threads of the repository. Nothing is asked for while
nobody is signed in to a server that has accounts. A thread belongs to lines, so
the whole block is marked (`textLines.ts`), and its card stands at that height or
under the card above it. In a narrow window the mark is a button, and Next comment goes from
one to the next. The one number at comments is how many are not sent; one button sends all of
them, at the foot of a phone, where the next step of the spec gives way to it. To whom they go
is shown only where there is a choice. On a phone the button Comment for a selection is at the
foot too, because the phone has its own menu at the text. A comment that was not sent stays in its field with the
reason. Threads whose lines are gone are listed for a person to file away; the
console guesses no new place for them.

## Narrow window

Below 900 px the list and the page take turns, by what the address names. The arrow in the
bar leads back to the list, which stays alive behind the page, with its filter and its place.

## Checks

`PlanPage.test.ts` and `comments.test.ts` drive the page as a person does. The
scenes `plan`, `plan-list`, `plan-columns`, `plan-view`, `plan-prompt`, `plan-roadmap`, `plan-archived` and
`plan-comments` of `frontend/scripts/ui-shots` open it in a browser in three
widths and both themes.
