---
title: Secondary Screens
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/analytics/
  - frontend/src/routines/
  - frontend/src/mission/
  - frontend/src/whiteboard/WhiteboardPage.vue
  - frontend/src/styles/whiteboard.css
  - frontend/src/artifacts/ArtifactsView.vue
  - frontend/src/docs/LocalDocsPage.vue
  - frontend/src/styles/docs.css
  - frontend/src/lib/mermaidRender.ts
effort: large
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Secondary Screens

## Overview

The six screens a session visits less often: Analytics, Routines, Mission
Control, Whiteboard, Artifacts, and the local docs. Each is small on its own
and none justifies its own spec, but together they carry 900 lines of scoped
CSS and the largest hex count in the app (Mission Control alone has 48). They
land as one child so the console has no old screen left after it.

## Current State

- `WhiteboardPage.vue` (Excalidraw host, 32 scoped) + `whiteboard.css`.
- `ArtifactsView.vue` (259 lines, 157 scoped, 2 hex): artifact cards.
- `LocalDocsPage.vue` (553 lines, 275 scoped) + `docs.css`: doc nav and
  prose; `lib/mermaidRender.ts` theme map.

## Components

### Analytics

`AnalyticsPage.vue` is a `PageFrame` of reading width with two tabs, Cost and
Time, and one period for everything on it. The period is in the address
(`?days=`, 0 is all time) and starts as the server's
`agent_session_window_days`. The names of earlier tabs (`usage`, `analytics`,
`timing`) still open the tab that has their content.

- **Cost** is drawn from one answer of `/api/stats`: six figures in a row, the
  cost per day, tables by kind of work, by status and by folder, the ten most
  expensive tasks, why tasks failed, and the chats of all workspaces.
- **Time** is drawn from `/api/debug/spans`: how many tasks ended and how long
  they took, the tasks done per day, and the steps of a task in the order in
  which it goes through them.

The rows of the three cost tables add up to the total below them. What cannot
be attributed has a row of its own ("Not recorded", "Chats", "No folder"). Rows
without any use are left out. All tables are `FigureTable.vue`: numbers at the
right with digits of one width, and columns that line up from table to table.
On a narrow screen the numbers scroll and the names stay.

`DayChart.vue` draws the days as bars in HTML, without a library: an axis from
zero with round marks, a day written below every few bars, the value on hover
and with the arrow keys, and the same numbers as a table for a screen reader. A
long period joins several days in a bar and says so. For all time the server
sends the last 30 days, and the title says that. Days are the person's own
calendar days, as the server names them.

While another period loads, the numbers of the last one stay, fainter. When it
cannot be loaded they are taken away. A period without use says so and leads to
all time.

### Routines

`RoutinesPage.vue` is a `PageFrame` of reading width with one card of rows. The
routines are the tasks of that kind in the task store, so the list follows the
server's stream and shows a change made on the board or in another window. The
store's own error is shown when the list could not be loaded.

A row (`RoutineRow.vue`) has the name, the next and the last run and the fleet,
and at its end the interval, the switch, Run now, Edit and Delete. On a narrow
screen the controls go under the name. `schedule.ts` holds how an interval and a
run read and the two requests for them; the board's card uses it too. Deleting
is an action of `task/actions.ts`, with the trash and Undo.

`RoutineDialog.vue` makes and changes a routine with `task/TaskForm.vue`, plus a
field for the name. The form has a mode for routines, which leaves out the
choice of a start. `routineForm.ts` turns the form into requests: the text and
the limits go to `PATCH /api/routines/{id}`, the interval to its `/schedule`.
The API takes the fleet and the tags only when a routine is made, so the dialog
names them for one that exists. Closing it asks before changes are lost.

### Mission Control

`MapPage.vue` is a `PageFrame` of full width: the graph at the left and a panel
of 320px at the right, both as high as the window. Below 1180px the panel goes
under the graph. The graph is the answer of `GET /api/graph` with the generated
types, asked for again when a task changes. `graph.ts` holds what the page makes
of it without drawing: names, the filter, the neighbors of a node, its next step,
and the name and color of every state.

`GraphCanvas.vue` draws it as SVG. `layout.ts` puts the nodes into layers, folds
a long layer into columns, and puts the nodes without any link beside or below;
of all foldings it takes the one that fits the area at the largest scale.
`view.ts` has the arithmetic of the part in sight. The graph starts with
everything in sight and is fitted again when the window changes, unless the
person has moved it. Marks and names keep their size on the screen, and
`names.ts` leaves out the names that would cover others, the important ones
last. The mouse, one and two fingers, and the keyboard all reach everything:
one node is a stop for Tab, and the arrow keys go to the others.

The panel has the selected node (`NodeDetails.vue`), the states as checkboxes
with the meaning of the signs (`StateFilter.vue`), and the critical path and the
next steps as lists (`NodeList.vue`). The hidden states are kept in the browser.

What can be done with a task comes from `task/actions.ts`, and with a routine
from `routines/schedule.ts`. For a spec the server names the actions;
`specActions.ts` labels them, asks before a dispatch over open dependencies and
before an undispatch, and shows the reason of a refusal. The text of a spec is an
`AppDialog`, and a task opens as `TaskDialog` over the page. The page has no chat
button; Discuss gives the spec the focus and opens the chat.

### Whiteboard

The Excalidraw host takes `theme` from the prefs store (it already does) and
the toolbar frame is a `.card` on `--bg`. `whiteboard.css` reduces to the
frame.

### Artifacts

Artifact cards are `.card`s in a grid of `minmax(240px, 1fr)`: preview,
name 13px 600, kind `.pill-neutral`, age `.muted`, open as `.link`. Empty
state is a centered `.eyebrow` plus one sentence.

### Local docs

The doc nav is the plan child's tree row on `--bg-sunk` at 260px; the reading
column is the same 76ch prose as the focused spec, so `docs.css` is shared
without a second set of rules. `mermaidRender.ts` maps its theme variables to
the ramp and the surfaces.

## Testing Strategy

- `src/mission/MapPage.test.ts` drives the page: names and states, the filter,
  every action with its questions and refusals, the keyboard. `layout.test.ts`,
  `view.test.ts` and `names.test.ts` cover the drawing without a page.
- `src/routines/RoutinesPage.test.ts` drives the page as a person does: the list
  that follows the store, a failed load, the schedule, a new routine and a
  changed one.
- `src/analytics/analytics.test.ts` drives the page as a person does, and
  `days.test.ts` covers days, bars and marks. `docsIndex.test.ts` stays.
- `tests/designSystem.test.ts`: every listed file has no hex literal; `.vue`
  guard turns on for all of them, which completes the app-wide `.vue`
  assertion.
- `checks.mjs` scenes `analytics` (figures, a chart with an axis, tables aligned),
  `routines` (rows, switches), `mission` (every node in sight,
  the details of a selected one), `whiteboard` (Excalidraw mounts), `artifacts`
  (grid, empty state), `docs` (nav 260, prose ≤ 76ch). Screenshots for each,
  light and dark.

## Outcome

**What shipped** (`0d1c2b81`, `fab2d54a`, `b84aaff0`, `384240a1`, `92fb38b2`).
The whiteboard variables, the artifact viewer, the
local docs (a 260px nav of tree rows, the article at 76ch as the shared
`.prose-content`) and the mermaid theme read tokens only. The guard
covers all of these files. Scenes
`analytics`, `routines`, `mission`, `whiteboard`, `artifacts` and `docs`
replace the analytics smoke; `make ui-test` passes twenty scenes.

**Decisions made during implementation.**
- Analytics tables are `<table>` elements and not `.rows`: columns of numbers
  need real column alignment, which the scene asserts cell by cell.

**Deviations from the spec.** Artifacts keeps its preview-first layout (a
picker, a tool bar and the iframe) instead of a grid of cards: artifacts have
no thumbnails, so a grid would show sixteen identical placeholders.

**Follow-ups.** None beyond the verification child.
