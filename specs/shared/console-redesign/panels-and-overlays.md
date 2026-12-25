---
title: Panels and Overlays
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/shell/CommandPalette.vue
  - frontend/src/shell/WorkspacePicker.vue
  - frontend/src/shell/WorkspaceEditModal.vue
  - frontend/src/shell/WorkspaceRequired.vue
  - frontend/src/components/ConfirmDialog.vue
  - frontend/src/components/Toaster.vue
  - frontend/src/shell/KeyboardShortcutsModal.vue
  - frontend/src/shell/DeviceSignInModal.vue
  - frontend/src/board/TrashModal.vue
  - frontend/src/terminal/DockWorkspace.vue
  - frontend/src/terminal/TerminalPanel.vue
  - frontend/src/files/
  - frontend/src/styles/command-palette.css
  - frontend/src/styles/workspace-picker.css
  - frontend/src/styles/dock.css
  - frontend/src/styles/modal.css
effort: large
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Panels and Overlays

## Overview

Everything that floats over or docks beside a page: the command palette, the
workspace picker and editor, confirm dialogs, toasts, the shortcuts and
device sign-in and trash modals, and the dock workspace with its terminal,
explorer and file editor. They share three shapes: a popover `.card`, a
centered dialog, and a docked panel. This child defines those three once and
moves every overlay onto them.

## Current State

- `CommandPalette.vue` (597 lines, `command-palette.css` 210 with 5
  `backdrop-filter`): input, grouped results, kbd hints.
- `WorkspacePicker.vue` (702 lines, 127 scoped, `workspace-picker.css` 459):
  folder browser, group composition, limits. `WorkspaceEditModal.vue`,
  `WorkspaceRequired.vue`.
- `ConfirmDialog.vue` (5 hex), `Toaster.vue` (2 hex),
  `KeyboardShortcutsModal.vue`, `DeviceSignInModal.vue` (3 hex),
  `TrashModal.vue`.
- `DockWorkspace.vue` + `dock.css` (163): regions, gutters, maximize;
  `TerminalPanel.vue` (xterm theme from `--terminal-*` tokens).
- `modal.css` overlay and `.modal-card` (the wide variant is owned by the
  task-detail child).

## Components

### Popover

`.pop`: `.card` with `--sh-pop`, radius `--r-xl`, `--bg-card`, max height and
internal scroll, `.rows` content. Used by the command palette (centered top,
640px, the input as a borderless `.field` in `.card-head`, results as `.rows`
with a group `.eyebrow`, selected row `--bg-sunk`, kbd hints `.pill-neutral`),
mention and select popovers from other children, and the toaster (bottom
right stack of `.pop` rows with a state dot and an `.icon-btn` dismiss).

### Dialog

`.dialog`: `--glass-dim` scrim without blur, `.card` centered at 440px
(confirm, shortcuts, device sign-in) or 720px (workspace picker and editor,
trash), radius `--r-main`, `--sh-pop`, `.card-head` title with `.icon-btn`
close, body, foot with `.btn` primary and `.btn.ghost` cancel, danger confirm
as `.btn.ghost.danger`. The workspace picker's folder browser is `.rows` with
chevrons; limits are `.rows` with `.field` numbers. The shortcuts modal is a
two-column `.rows` list with `.pill-neutral` keys. The trash modal lists
tasks as `.rows` with a Restore `.btn.sm.ghost`.

### Docked panel

`.dock-region` on `--bg-sunk` with a 1px `--rule` toward the editor; gutters
4px, `--accent-line` on hover; the maximized state fills the main card. Panel
headers are `.tabs`. The terminal reads the `--terminal-*` tokens.

### Files

`ExplorerPanel.vue` stands beside the board and lists every folder of the
workspace as one tree, each folder under its name, open at first. `fileTree.ts`
holds which folders are open, so they are the same when the panel comes back.
Git's own data is left out. A folder that is loading, empty or could not be read
says so in its place.

The tree works from the keyboard as the ARIA pattern describes: one row takes the
focus with Tab, the arrow keys go on from there, Space looks at a file and Enter
opens it to write in. A click looks at a file, a double click keeps it.

Below the tree, `TaskPrompts.vue` lists the tasks whose prompt can still be
changed. It is closed until the person opens it and takes less than half of the
height, so that the files keep theirs.

The edge of the panel sets its width, with the pointer and with the arrow keys,
between 200 px and half of the window; the width is remembered. A window of 720
px or less shows the panel in place of the board, until a file is chosen.

### Editor

Open files are tabs above the board (`EditorTabStrip.vue`), with the board as the
first; without an open file there is no strip. The strip stands beside the panel,
so the list does not move when the first file is opened. A file that was only
looked at has its name in italics, and the next one takes its place. A dot marks
text that is not saved, and closing such a file asks first.

`editorTabs.ts` holds the text of each file, and not the editor, so that nothing
is lost when another page is opened. A file belongs to a folder of a workspace;
while another workspace is open its tab is hidden and its text is kept.

The editor shows the text exactly as it is on disk: its line ends, a mark at its
beginning, and JSON as it was written. What is not UTF-8 text is named as a
binary file with its size, because a save would destroy it. A file above the limit
is named with its size and the limit.

| What happens | What the editor does |
|---|---|
| The file changes on disk, nothing is unsaved | It shows the new text and keeps the place in it. |
| The file changes on disk, there is unsaved text | A bar says so and offers **See the differences**, **Reload** and **Overwrite**. Save rests until the person has chosen. |
| The file is deleted | A bar says so and offers to save the text again. |
| A save finds another version than it started from | As for a change with unsaved text. Nothing is overwritten. |
| A save fails | The reason stands above the text, which stays unsaved. |
| The person goes on writing during a save | What came after stays unsaved. |

**Overwrite** names the version that the person was told about, so a still newer
change is told as well. In a git repository each save makes a commit, and the
editor says that before the save.

`folderChanges.ts` keeps one stream of changes for the tree and all open files,
because a browser has only six connections to a server. It rests while the page
is out of sight; when it begins again, everything is read again. A file is read
when a folder that holds it has changed, and its version tells whether it is new.

## Testing Strategy

- Existing `stores/dock.test.ts`, `dialog.test.ts`, `toast.test.ts`,
  `useDeviceSignIn.test.ts` stay. `files/files.test.ts` drives the tree, the
  tabs and the editor as a person does, against a server that checks versions;
  `files/compare.test.ts` covers the differences of two texts. Add
  `components/CommandPalette.test.ts`: groups render, arrow keys move the
  selected row, Enter navigates; `components/ConfirmDialog.test.ts`: danger
  variant class.
- `tests/designSystem.test.ts`: all listed components and styles have no hex
  literal and no `backdrop-filter`; `FileEditor.vue` does not import
  `@codemirror/theme-one-dark`.
- `checks.mjs` scenes `palette` (opens on ⌘K, 640 wide, inside the viewport,
  first row selected), `picker` (existing scene kept, dialog 720), `dock`
  (toggle terminal, region on the bottom edge of the main card, gutter drag
  changes height, maximize fills the main card). Screenshots `palette`,
  `picker`, `terminal`, `explorer`, light and dark.

## Outcome

**What shipped** (`6d45e5ac`, `a47db930`, `fdc3daad`, `53ebaac8`). `modal.css`
defines the two floating shapes beside the sheet: `.pop` (a lifted card with
`--sh-pop`, radius `--r-xl`) and `.dialog` (centered, 440 wide, `.dialog--wide`
720, with `.dialog-head`, `.dialog-body` and `.dialog-foot`). The command
palette is a 640px `.pop` at the top of the viewport: a borderless field with
an `esc` key in the head, sections under `.eyebrow` titles, rows at the row
radius with the selected one on `--bg-sunk`, task actions as small ghost
buttons and a key legend in the foot. Toasts are `.pop` rows with a tone dot.
Confirm, keyboard shortcuts and device sign-in are 440 dialogs; the trash and
the workspace picker and editor are 720 dialogs of `.rows` cards. The folder
browser the picker and editor duplicated is one `FolderBrowser.vue` fed the
parent's `useFolderBrowser` state. The dock regions sit on `--bg-sunk` with a
hairline toward the editor and accent gutters; the terminal tab bar is the
underline tab strip; `files/editorTheme.ts` is a CodeMirror theme and highlight
style on the tokens, and `@codemirror/theme-one-dark` is gone. `lib/statusPill.ts` is the one status to pill map for the sheet, the
palette, the trash and the explorer. Tests: `CommandPalette.test.ts`,
`ConfirmDialog.test.ts`, `editorTheme.test.ts`, `statusPill.test.ts`; the
guard covers every listed file. Scenes `palette` and `dock` are new, `picker`
asserts the 720 width, and every scene now runs in its own browser context.
Snapshots gain `picker`, `terminal` and `explorer`.

**Decisions made during implementation.**
- The kbd hints are `kbd.key` from the primitives rather than `.pill-neutral`:
  a key cap is a glyph, not a state.
- The confirm dialog keeps no head when the request carries no title; the
  message is then the first thing in the card.
- The scene runner isolates every scene in a fresh browser context. The dock
  scene had failed only after the chat scene, whose persisted popup covered
  the terminal controls. Isolation is the root fix rather than closing that
  popup.
- The `e` shortcut is guarded by focus, so the explorer snapshot clicks the
  collapsed explorer rail instead.

**Deviations from the spec.** `WorkspaceEditModal` stays at the wide dialog
with cards of rows, as specified, but the picker's list view keeps its rows
in a card rather than bare `.rows` so it reads like the editor beside it.

**Surprises.** An untracked `frontend/package-lock.json` left on the machine
from before the bun switch still pinned latere-ui 1.9.12; running `npm`
against it downgraded `node_modules/latere-ui` and broke the typecheck until
`bun install` restored it. The file is ignored by git and was deleted locally.

**Follow-ups.** None.
