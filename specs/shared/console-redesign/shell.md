---
title: Shell
status: complete
depends_on:
  - specs/shared/console-redesign/tokens-and-primitives.md
affects:
  - frontend/src/shell/
  - frontend/src/ui/
  - frontend/src/stores/
  - frontend/src/terminal/
  - frontend/src/styles/rail.css
  - frontend/src/styles/topbar.css
effort: large
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Shell

## Overview

The frame around every page: the rail on the left, the bar on top, the page, the
panels docked beside it, and the dialogs that every page can open.

```mermaid
flowchart LR
  L[AppLayout] --> R["AppRail<br/>workspace, branches, search,<br/>pages, account"]
  L --> M["page card"]
  M --> T["Topbar<br/>where you are, controls of the page,<br/>chat, terminal, shortcuts"]
  M --> D["DockWorkspace<br/>page and terminal"]
  L --> O["dialogs, search, chat window, notices"]
```

## Rail

Its width is `--rail-w`, folded `--rail-w-fold`; whether it is folded is
remembered. From top to bottom:

- The name of the product and the button that folds the rail.
- **The workspace** (`WorkspaceMenu.vue`) with the state of the connection. The
  menu (`WorkspaceList.vue`) shows the workspaces, the one opened last first, and
  what goes on in them, opens one, and leads to its settings. Its field finds one
  by name or path and takes the path of another folder; "Open a folder…" opens
  the folder window of the system. A folder that has no workspace gets one.
- **Branches** (`WorkspaceBranches.vue`): one row for each folder that is a git
  repository. The branch opens a menu to switch or create one. Beside it stands
  how far it is ahead of the remote or behind it, with the step that evens it
  out.
- **Search**, Artifacts and Routines: what is looked for and what comes by
  itself.
- **Workspace**: the pages in which the work is planned, done and looked at.
  Board has the number of tasks that run or wait, over all of the workspace and
  without regard to the filter.
- Who is working.
- **The menu at the foot** (`AccountMenu.vue`): Settings, Docs, the theme, and
  the account with its organizations where the server has a sign-in. It is there
  without one, too. It is marked while Settings or Docs is on screen.

`nav.ts` lists the pages, and is the one source for the rail, the menu, the
crumb, the title of the browser tab and the search.

Below 860 px the rail is a drawer that the top bar opens.

## Top bar

It is `--h-topbar` high. On the left stands the workspace and the page. In the
middle a page may put its own controls: it registers a component with
`ui.setTopbarActions`, which is taken away when the page is left. On the right
are the chat window, the terminal and the list of shortcuts.

## Search

`CommandPalette.vue` finds tasks, commands, pages, workspaces, specs and docs
(`usePaletteRows.ts`). What the browser has is found at once; the server adds
archived tasks and text inside docs. The focus stays in the field while the
arrows move through the rows, so typing always goes on. The row that is chosen
shows what else can be done with it.

## Workspace

`useWorkspaceAddress.ts` keeps the workspace in the address, so a copied link
opens the same one. `useLiveTasks.ts` follows the stream of the server: tasks,
and a workspace that another tab has opened. When the connection is away for
more than a second, a bar says that the page may be out of date.

Without a workspace, pages that need one show the first steps
(`FirstRunPage.vue`); Settings and Docs stay open.

## Layers

`ui/layers.ts` keeps the stack of everything that lies over the page: dialogs,
menus, lists. Escape closes the one on top. Focus goes into a layer when it
opens and back to where it was when it closes. While a dialog is open, the page
behind it takes no key and no press. `AppDialog`, `AppMenu` and `AppSelect` are
built on it, and no other part handles these things itself.

`ui/shortcuts.ts` is the one table of keys. The listener, the list that `?`
opens and the hints on buttons read it. A key counts only without modifiers it
does not name, and never while the person types.

## Requests

`ui/action.ts` runs whatever a person does that reaches the server: the button is
busy meanwhile, and a failure is always said with the reason of the server.
`ui/resource.ts` with `LoadState.vue` does the same for what a page loads. An
answer that comes late never replaces a newer one, and a failed load never looks
like an empty list.

## Panels

The terminal can be docked at any edge (`terminal/layout.ts` holds the
arrangement, `connection.ts` the shells). Its shells and their text survive that
the panel is closed or moved.

## Tests

The tests in `src/shell/`, `src/ui/`, `src/stores/` and `src/terminal/` cover
each part above by what a person does. `tests/structure.test.ts` holds the order
of the folders: `api`, `lib` and `ui` know no feature. The browser
checks (`frontend/scripts/ui-shots/`) see the frame with every screen, in four
windows.

## Decisions

- The rail belongs to Wallfacer. Of `latere-ui` only the session is used.
- Settings and Docs stand in the menu at the foot and not in the list, because
  they are opened now and then, and the pages of the work all day. The button
  says "Settings and docs" to somebody who is not signed in, so that they are
  found without an account.
- There is no status bar. What it showed stands where it belongs: the connection
  and the branches at the workspace, the counts at the Board.
- The crumb is derived from the workspace and `nav.ts`. Pages do not write it.
