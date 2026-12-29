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

`PlanPage.vue` has two views (`view.ts`): this list with its page (`SpecsView.vue`), and the
map of what depends on what ([Secondary Screens](secondary-screens.md#map-of-the-plan)). The
address decides: `?view=map` is the map, `?view=list` the list, and a spec or a prompt is in the
list. An address without any of them, such as that of the navigation, gets the view that was
chosen last in place of itself (`useWholeAddress`), so that Back leads from one view to the other. Both are the two layouts in the menu
Display (`PlanDisplay.vue`), which is the one of the board (`ui/DisplayMenu.vue`) and stands at
the same place in both.

A list beside a page. The list has everything that can be read in the plan; the
page shows one of it: a spec, the roadmap of a folder, or the prompt of a task.
The person reads, sees what comes next, and does it from the same place.

## What a spec is known by

A workspace has several folders, and two of them can hold the same path. A spec
is its folder and its path, in the store (`stores/specs.ts`), in every request,
and in the address: `/plan?spec=specs/a.md&folder=/home/ada/lib`. The folder is
in the address only where the workspace has several. An address without one means
the first folder that has the path. `/plan?task=<id>` opens a prompt.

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

While the address names no spec and no prompt, the page beside the list is `NextSteps.vue`: the steps that the
map marks as next (`nextSteps` in `map/graph.ts`), in three groups, with the button for each. A
task that waits has no **Done** there, because whether work is good is seen in the task. In a
workspace without specs the same page says what a spec is and begins one in the chat; it has no
heading then, and while there are no tasks either, there is neither a list nor the menu Display.

## List

`SpecList.vue`, from the top: the search, the finished specs whose code has changed, the offer
to add missing headers, the task prompts, then the roadmaps and the specs. By folder, each
folder of the workspace has its tree, closed at first. By status, by project or without groups,
every spec stands by itself in one list over all folders, with the groups open at first: a spec
and the one above it can belong to two groups, and a tree torn apart would show neither.
A project is a group only while several are shown together; a view that has it kept falls back
to the folders.

`useSpecRows.ts` puts together the filter, the groups, the order and what is folded, and
`tree.ts` makes the rows. While a filter narrows the list, everything in it is open, and what is
folded then is forgotten with the next filter.

A row is one line: the name, and at its end the marks (`SpecMarks.vue`), of which the state is
the last. The day, the task and the state have a width of their own and keep it where a spec has
none, so that nothing moves when the tasks load. What the head of a group says is not repeated
in its rows. Before the name are only the controls: the arrow of what has specs below it, and the
box of what can be dispatched. `SpecTree.vue` is one stop for Tab. Arrow keys, Home and End
move, Enter opens, Space selects what can be dispatched, and Shift extends the
selection.

`OutdatedSpecs.vue` is one row that is pressed as a whole. It narrows the list to these specs,
whatever status was chosen, and only then offers to confirm all of them. It looks by itself:
when the plan opens, when the page is seen again, and every five minutes.

The list is 200 to 520 px wide and folds to a strip of 30 px.

## Page of a spec

`SpecPage.vue`: a spec is a text, and it begins at once. Above it are the title and one
line with the status, what speaks against going on, the button for the next step
(`next.ts` names it, and a second one where the question has two answers), and **More**. That
opens the facts (`SpecFacts.vue`): the file, the task, the pull request, what the spec
depends on and affects. A name is shown wherever there is one: the title of a
dependency, the title and state of the task. On a phone the next step is at the foot of the
page (`ui/AtFoot.vue`). What is needed less often is in the menu of the bar
(`SpecMenu.vue`): break down, undispatch, unlink, reopen, archive.

A complete spec whose files have changed is outdated, like one with the status `stale`
(`isOutdated` in `stores/specs.ts`), and has the same word and mark in the list and on the
page. Nobody has to agree first: Reopen makes either a draft again. "Code changed" opens
what has changed (`SpecChanges.vue`): the patch of the files in `affects` between the last
commit before the check counts, the end of the day of the last update, and `HEAD`.

An action that reaches further than this spec asks first and names what it
reaches: archiving with specs below, undispatching a task that runs, breaking
down, dispatching before what should come first.

## Text

`ReadingView.vue` shows a text of any of the three pages. From 820 px on, a
column beside it holds the contents or the comments, and stays in view. Below
that, both are behind buttons above the text, the comments in a dialog. Nothing
lies over the text or the header at any width. A link to another spec opens it
in the plan. The place where a text was left is kept with each step of the
history (`useKeptScroll.ts`).

## Comments

`comments.ts` holds the threads of the repository. Nothing is asked for while
nobody is signed in to a server that has accounts. A thread belongs to lines, so
the whole block is marked (`textLines.ts`), and its card stands at that height or
under the card above it. A comment that was not sent stays in its field with the
reason. Threads whose lines are gone are listed for a person to file away; the
console guesses no new place for them.

## Narrow window

Below 900 px the list and the page take turns, by what the address names. The arrow in the
bar leads back to the list, which stays alive behind the page, with its filter and its place.

## Checks

`PlanPage.test.ts` and `comments.test.ts` drive the page as a person does. The
scenes `plan`, `plan-list`, `plan-prompt`, `plan-roadmap`, `plan-archived` and
`plan-comments` of `frontend/scripts/ui-shots` open it in a browser in three
widths and both themes.
