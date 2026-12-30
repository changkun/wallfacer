---
title: Secondary Screens
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/analytics/
  - frontend/src/routines/
  - frontend/src/plan/map/
  - frontend/src/whiteboard/
  - frontend/src/files/
  - frontend/src/docs/
  - frontend/src/styles/docs.css
  - frontend/src/ui/diagram/
effort: large
created: 2026-09-05
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Secondary Screens

## Overview

The six screens a session visits less often: Analytics, Routines, the map of
the plan, Whiteboard, Artifacts, and the local docs. Each is small on its own
and none justifies its own spec.

## Components

### Analytics

A page of Settings (`/settings?tab=analytics`), because it is looked at now and then and not
worked in. The menu at the foot of the rail leads to it and has beside it what was spent in
the usual period (`SpentLately.vue`, one request when the menu opens). The other settings
hold for the whole computer, so the workspace is named below the heading. Without an open
one the page says that it needs one.

`AnalyticsTab.vue` answers first whether the money was well spent, and only then on what. From
the top: "$18.98 for 16 tasks" beside the one period of the page, how many of these tasks were
merged, wait, failed or were cancelled and what each group cost, the cost per day in bars that
are made of the same outcomes, and the few tasks that cost the most and brought nothing. The
period (`days=`, where 0 is all time) and whether the details are open (`view=details`) are in
the address. All of it stands in groups on the page, without a card
([Classes](tokens-and-primitives.md#classes)). The period starts as the server's `agent_session_window_days`. The former address
`/analytics` leads here with its period; `view=time`, once a view of its own, opens the details.

An outcome (`internal/analytics/outcome.go`) is what has become of a task until now, and holds
for all that it has ever spent. What cannot be merged is "Other": chats, notes, titles of tasks
that have not started, and tasks that ended without a change. These are not among the tasks of
the first line. `outcomes.ts` has the names, which are those of the board, and the colors.

- **Details of the cost** (`CostDetails.vue`) come from the same answer of `/api/stats`: the
  tokens, tables by kind of work, by status and by folder, the ten most expensive tasks, why
  tasks failed, and the chats of all workspaces.
- **Details of the time** (`TimeDetails.vue`) are asked for when they are shown
  (`/api/debug/spans`): how many tasks ended and how long they took, the tasks done per day, and
  the steps of a task in the order in which it goes through them.

The rows of the three cost tables add up to the total below them. What cannot
be attributed has a row of its own ("Not recorded", "Chats", "No folder"). Rows
without any use are left out. All tables are `FigureTable.vue`: numbers at the
right with digits of one width, and columns that line up from table to table.
On a narrow screen the numbers scroll and the names stay.

`DayChart.vue` draws the days as bars in HTML, without a library: an axis from
zero with round marks, a day written below every few bars, the value on hover
and with the arrow keys, and the same numbers as a table for a screen reader. A bar of parts leaves
2px between them, and the value names each part, so that no color stands alone. A bar
without parts is grey, and only today's is dark. A
long period joins several days in a bar and says so. For all time the server
sends the last 30 days, and the title says that. Days are the person's own
calendar days, as the server names them.

While another period loads, the numbers of the last one stay, fainter. When it
cannot be loaded they are taken away. A period without use says so and leads to
all time.

### Routines

The list is a tab of the page Schedule (`routines/RoutineList.vue`), see
[Schedule](../../intent/before-the-prompt/schedule.md). The routines are the tasks of that kind in
the task store, so it follows the server's stream and shows a change made on the board or in
another window. The store's own error is shown when the list could not be loaded.

A row (`RoutineRow.vue`) is one line of the shared look (`.list-row`): the name and, right behind it,
when it runs; at the end what the last run brought, the switch and a menu with Run and Delete. When
the next run is stands in the tooltip, since the calendar has it, and that it is paused is what the
switch shows. What the run brought is the state of its task, which a press opens: "1 task, waiting". A task that ended without
a changed file is "No changes". The tasks that an agent has added to the board are not in that,
since no task records which run has made it. The workflow is named where it is not the default of the
workspace. On a narrow screen the result and the times are a second line under the name. `schedule.ts` holds how
times and runs read and the requests for them; the card on the board uses it too. Deleting is an
action of `task/actions.ts`, with the trash and Undo.

A new routine is written in the window of a new task with **Repeat** chosen (`NewRoutine.vue`), so
there is one form and one draft for all work that is handed over. Without routines, the list has
examples that open it with a text.

`RoutineDialog.vue` changes a routine with `task/TaskForm.vue`, plus its name above the text
(`ui/TitleField.vue`) and its last runs. `routineForm.ts` turns the form into requests: the text and
the limits go to `PATCH /api/routines/{id}`, the interval to its `/schedule`.
The API takes the workflow and the tags only when a routine is made, so for one that
exists they are in the line and cannot be pressed. Closing it asks before changes are lost.

### Map of the plan

`plan/map/MapPage.vue` is the third view of Plan (`/plan?view=map`): what the person can do now
and what follows from it. That is an order, so it is a list first (`WorkChain.vue`), and a
drawing of it only where there is room: a phone has the list alone, a wider window has the
drawing at the left and the list in a panel of 340px at the right, both as high as the window and
on the ground of the page, without a card.
Below 1180px the panel goes under the drawing.

The data are the answer of `GET /api/graph` with the generated types, asked for again when a task
or a spec changes. `useGraph.ts` adds what only the console knows: the state of a spec whose code
has changed, and whether a node waits for the person, which is `urgency` for a spec and
`needsPerson` for a task, as everywhere else. `graph.ts` gives each node one of three parts from
it, open, waiting or done, and `chain.ts` puts the nodes in order: what runs, what waits, what can
begin, and below each what comes after it, once all that it waits for is above it. A spec whose
task is open is one row, that of the task. What contains what does not order anything.

A row has the mark of the state, the name, one reason and one button. The reason of a task is that
of `task/now.ts`, the step of a spec that of `plan/steps.ts`.

`GraphCanvas.vue` draws it as SVG. `layout.ts` puts the nodes into layers, folds
a long layer into columns, and puts the nodes without any link beside or below;
of all foldings it takes the one that fits the area at the largest scale.
`view.ts` has the arithmetic of the part in sight. The graph starts with
everything in sight and is fitted again when the window changes, unless the
person has moved it. Marks and names keep their size on the screen, and
`names.ts` leaves out the names that would cover others, the important ones
last. The mouse, one and two fingers, and the keyboard all reach everything:
one node is a stop for Tab, and the arrow keys go to the others.

The drawing has the mark of `StateGlyph` for a state and one emphasis, a ring in gold around what
waits for the person. Nothing in it is half transparent: what is blocked says so in its row and
to a screen reader.

What is shown are the three parts as boxes to tick (`PartsFilter.vue`), kept in the browser
(`parts.ts`). What is over is hidden at first, and only with it is there a box for the archive.
Above them the panel has the selected node (`NodeDetails.vue`).

What can be done with a task comes from `task/actions.ts`, and with a routine
from `routines/schedule.ts`. The steps of a spec are those of its page (`plan/steps.ts`), and what
is seldom done with it is in the same menu (`plan/specMenu.ts`). The specs come
from the spec store, kept up by the stream of `/api/specs/stream`; the graph is
asked for again when one changes. The text of a spec is an
`AppDialog`, and a task opens as a panel beside the map ([Task Detail](task-detail.md#panel-and-full-width)). A spec that is selected
has the focus, so the chat button of the bar opens the chat about it.

### Whiteboard

*Since then a workspace has several drawings, each with a name, see
[One purpose per page](../one-purpose-per-page.md).*

Each drawing has a canvas of its own (`OpenDrawing.vue`), so nothing of one can reach
the other. `canvas.ts` puts
Excalidraw, a React component, into one element of the page and loads it when the
whiteboard is opened. `excalidraw.css` gives it the colors and letters of the
console, and hides its menu, its hints and its button for help: the menu of the page has the same
commands (`DrawingBar.vue`), the help as Shortcuts, which a phone without keys does not have. On a phone the canvas is in the view mode of Excalidraw until the
person presses **Edit**, and the drawing is fitted into it whenever its size or the drawing
changes. Its library belongs to the browser and is shared by its windows.

`drawing.ts` keeps the drawing and the server the same. It saves a second after
the last change, and every ten seconds during long work. Excalidraw also reports
changes of the view; only a changed shape or a changed setting of the canvas is
saved.

A save names the version that the drawing was made from. When the server has
another one, both drawings are put together and saved again (`merge.ts`):

- A shape that was not changed here is taken as it comes, because an agent may count the
  version of a shape anew.
- A shape that only one side has is new there, or was deleted on the other side.
  The versions of the last common drawing tell which. A shape that was changed on
  one side and deleted on the other stays.
- Where both sides have changed the same shape, each in another way, one of them would
  be lost. The drawing of this window is saved beside the other then, as a drawing of
  its own ("Sign-in 2"), and a notice names it. The same holds for what was drawn while
  an agent changed the drawing.

The windows of one browser tell each other of each save, and a window that comes
into sight again reads the drawing. The server gives the drawing of the workspace
that is open, whichever that is; before two drawings are put together, the page
therefore asks which one is open.

What has not reached the server is kept in the browser as a draft
(`drafts.ts`), one for each window: when a save fails, when the page is left, and
when another workspace is opened. The next canvas of that workspace adds the
drafts to the drawing. Only when the browser has no room for a draft does it ask
before the window is closed.

Beside the name of the drawing the bar says **Saving…** or **Not saved**, and **Saved** once
something was saved in this visit. Who only looks at a drawing reads nothing there; the tooltip of
the name says when the last save was. A failed save has its
reason above the canvas and is tried again after 2 seconds, then after longer
times up to 30. A drawing that the server refuses is sent again only after a
change or by **Retry**. A failed load shows the reason and no canvas, since
an empty one would invite to draw over what is there.

### Artifacts

*Since then these are the pages in Files, see
[One purpose per page](../one-purpose-per-page.md).*

`ArtifactsView.vue` is a full-width `PageFrame`: a line that says what the page
shows and from which folder, the list of files, a link that opens the file alone,
and the file in a frame that takes the rest of the height. Pages stand before the
files that they are made of, the newest first, each with its size and age.

The address names the open file. It stays open when a newer one comes, when the
list cannot be loaded, and when the file is deleted, which the page says. The list
is read again every 5 seconds while the page is in sight, and when it comes back
into sight. A changed file offers its new version and does not load it by itself,
since the reader would lose the place in it.

The frame is black on white for a page without colors of its own, as in a
browser.

### Docs

`page.ts` makes a page from its Markdown: links to other files become addresses
of the console, sections included, and the headings become the contents.
`LocalDocsPage.vue` is a `PageList`: the pages by section, the page at reading width,
and the contents beside it.

A link or an address with a section opens the page there. The section keeps its
place while pictures and diagrams above it load, until the reader scrolls. The
contents mark the last heading that has passed a line near the top, or the first.
In the last windowful of the page the line moves down to its end, so that each of
the last headings is marked once.

The contents go into a menu when the text beside them would have fewer than some
60 letters in a line. On a phone the list of pages comes first and a page has the way
back to it. The first page is Getting started. `usage.md` gives the list its order and
is not in it, since all it has is the list. The search of the console (`Cmd+K`) finds the
words of all pages, so the docs have no field of their own. An address that is no page
says so and leads to the first page.

`ui/diagram/` draws the diagrams, in the colors of the tokens. Each is in a frame,
which in a message or a comment loads no picture of another website. A press on one
opens `EnlargedDiagram.vue`, a dialog in which it is moved and scaled like the map:
`ui/useView.ts` and `ui/view.ts` do both.

## Testing Strategy

- `src/plan/map/MapPage.test.ts` drives the page: names and states, the order, the parts, a phone,
  every action with its questions and refusals, the keyboard. `layout.test.ts`,
  `view.test.ts` and `names.test.ts` cover the drawing without a page.
- `src/routines/RoutineList.test.ts` drives the tab as a person does: the list
  that follows the store, a failed load, what the last run brought, the schedule, a
  new routine and a changed one.
- `src/analytics/analytics.test.ts` drives the page as a person does, and
  `days.test.ts` covers days, bars and marks. `docsIndex.test.ts` stays.
- `docs/docs.test.ts`, `files/FilesPage.test.ts` for the web pages of agents, and
  `whiteboard/whiteboard.test.ts` do the same for their pages; the last one has a
  stand-in for Excalidraw, which needs a real browser, and a server that checks
  versions.
- `tests/designSystem.test.ts`: every listed file has no hex literal; `.vue`
  guard turns on for all of them, which completes the app-wide `.vue`
  assertion.
- `checks.mjs` scenes `analytics` (figures, a chart with an axis, tables aligned),
  `routines`, `routine-new`, `routine-edit`, `mission`, `mission-task`,
  `mission-routine`, `mission-spec`, `mission-spec-text`, `whiteboard`,
  `artifacts`, `artifacts-list`, `docs`, `docs-page` and `docs-section`, each in three
  widths and both themes.
