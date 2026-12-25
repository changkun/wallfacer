---
title: Secondary Screens
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/analytics/
  - frontend/src/routines/RoutinesPage.vue
  - frontend/src/styles/routines.css
  - frontend/src/mission/MapPage.vue
  - frontend/src/mission/GraphCanvas.vue
  - frontend/src/mission/MapNodePopup.vue
  - frontend/src/whiteboard/
  - frontend/src/artifacts/
  - frontend/src/docs/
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

- `RoutinesPage.vue` (210 lines) + `routines.css` (175): routine rows,
  schedule, enable toggle, run now.
- `MapPage.vue` (529 lines, 187 scoped, 21 hex), `map/GraphCanvas.vue` (16
  hex), `map/MapNodePopup.vue` (11 hex): the task dependency map.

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

Routines are `.rows` in one `.card`: name, schedule as `.pill-neutral` mono,
next run `.muted`, enabled as the two-state `.seg`, Run now as
`.btn.sm.ghost`. The editor is the dialog from the panels child.

### Mission Control

The map canvas reads every color from the ramp (node fill `--bg-card`, stroke `--rule-2`, state
color on the dot and edge, selected `--accent`). The node popup is a `.pop`
with the task's state pill, title and a `.btn.sm` Open. The legend is `.rows`
of dot plus label. The 48 hex literals go to zero.

### Whiteboard

Each workspace has one drawing, and each drawing a canvas of its own
(`WhiteboardCanvas.vue`), so nothing of one can reach the other. `canvas.ts` puts
Excalidraw, a React component, into one element of the page and loads it when the
whiteboard is opened. `excalidraw.css` gives it the colors and letters of the
console. Its library belongs to the browser and is shared by its windows.

`drawing.ts` keeps the drawing and the server the same. It saves a second after
the last change, and every ten seconds during long work. Excalidraw also reports
changes of the view; only a changed shape or a changed setting of the canvas is
saved.

A save names the version that the drawing was made from. When the server has
another one, both drawings are put together and saved again (`merge.ts`):

- Excalidraw's `reconcileElements` decides about a shape that both sides have, by
  its version.
- A shape that only one side has is new there, or was deleted on the other side.
  The versions of the last common drawing tell which. A shape that was changed on
  one side and deleted on the other stays.

The windows of one browser tell each other of each save, and a window that comes
into sight again reads the drawing. The server gives the drawing of the workspace
that is open, whichever that is; before two drawings are put together, the page
therefore asks which one is open.

What has not reached the server is kept in the browser as a draft
(`drafts.ts`), one for each window: when a save fails, when the page is left, and
when another workspace is opened. The next canvas of that workspace adds the
drafts to the drawing. Only when the browser has no room for a draft does it ask
before the window is closed.

The top bar says **Saved**, **Saving…** or **Not saved**. A failed save has its
reason above the canvas and is tried again after 2 seconds, then after longer
times up to 30. A drawing that the server refuses is sent again only after a
change or by **Try again**. A failed load shows the reason and no canvas, since
an empty one would invite to draw over what is there.

### Artifacts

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
`LocalDocsPage.vue` shows the list of pages by section, the page at reading width,
and the contents beside it.

A link or an address with a section opens the page there. The section keeps its
place while pictures and diagrams above it load, until the reader scrolls. The
contents mark the last heading that has passed a line near the top, or the first.
In the last windowful of the page the line moves down to its end, so that each of
the last headings is marked once.

The contents go into a menu when the text beside them would have fewer than some
60 letters in a line. On a phone the list of pages is a field to choose from. An
address without a page says so and leads to the first page.

`mermaidRender.ts` takes its colors from the tokens.

## Testing Strategy

- `src/analytics/analytics.test.ts` drives the page as a person does, and
  `days.test.ts` covers days, bars and marks. `docsIndex.test.ts` stays.
- `docs/docs.test.ts`, `artifacts/artifacts.test.ts` and
  `whiteboard/whiteboard.test.ts` do the same for their pages; the last one has a
  stand-in for Excalidraw, which needs a real browser, and a server that checks
  versions.
- `tests/designSystem.test.ts`: every listed file has no hex literal; `.vue`
  guard turns on for all of them, which completes the app-wide `.vue`
  assertion.
- `checks.mjs` scenes `analytics` (figures, a chart with an axis, tables aligned),
  `routines` (rows, seg toggles), `mission` (canvas renders nodes, popup
  opens inside the viewport), `whiteboard` (Excalidraw mounts), `artifacts`,
  `artifacts-list`, `docs`, `docs-page`, `docs-section`, `docs-list`. Screenshots for each,
  light and dark.

## Outcome

**What shipped** (`0d1c2b81`, `fab2d54a`, `b84aaff0`, `384240a1`, `92fb38b2`).
Routines is an 860px column with a create card (the prompt as a
`.field`, Every and Agent graph selects, the ink button) and a `.card` of
rows: the title, an `every N min` pill, the agent graph, the countdown and
the last fire, then the interval select, the Off / On switch, Run now and a
danger delete; `lib/routineTime.ts` holds the countdown wording the board
card also uses. Mission Control's head carries the lede with `kbd.key` hints
and a search field; the inspector is 300px of cards on `--bg-sunk` (selection
with state and kind pills, ready and critical lists as rows, the legend as a
two-column grid); the node popover is a `.pop`; `map/nodeColors.ts` maps
every state to a token expression on the ramp, applied through `style` so
`color-mix` works on SVG. The mermaid theme reads tokens only. Tests:
`routineTime.test.ts`, `RoutinesPage.test.ts`, the
rewritten `nodeColors.test.ts`; the guard covers all sixteen files. Scenes
`analytics`, `routines`, `mission`, `whiteboard`, `artifacts` and `docs`
replace the analytics smoke; `make ui-test` passes twenty scenes.

**Decisions made during implementation.**
- Analytics tables are `<table>` elements and not `.rows`: columns of numbers
  need real column alignment, which the scene asserts cell by cell.
- The routine schedule edits inline in the row. The schedule endpoint accepts
  the interval and the enabled flag only, so a dialog would hold one field.
- The map's color map keeps a distinct expression per state (mixes toward a
  neighbor where two states share a ramp hue) so the legend never shows two
  identical dots.
- The mission chrome moved from `docs.css` into `mission.css`; `docs.css`
  keeps the screenshot pair rules only.

**Deviations from the spec.** The inspector is 300px rather than the 272px it
had; the spec set no width.

**Follow-ups.** None beyond the verification child.
