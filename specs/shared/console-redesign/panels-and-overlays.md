---
title: Panels and Overlays
status: complete
depends_on:
  - specs/shared/console-redesign/shell.md
affects:
  - frontend/src/ui/AppDialog.vue
  - frontend/src/ui/AppMenu.vue
  - frontend/src/ui/AppSelect.vue
  - frontend/src/ui/ConfirmDialog.vue
  - frontend/src/ui/Toaster.vue
  - frontend/src/shell/CommandPalette.vue
  - frontend/src/shell/PaletteRow.vue
  - frontend/src/shell/PaletteTypes.vue
  - frontend/src/terminal/
  - frontend/src/files/
  - frontend/src/styles/dock.css
  - frontend/src/styles/modal.css
effort: large
created: 2026-09-05
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Panels and Overlays

## Overview

What lies over a page or stands beside it: dialogs, menus, the search, notices,
the terminal, the files of the workspace and the editor. They come in three
shapes, so that all of them look and behave alike. The keys and the focus of what
lies over the page belong to the stack of layers, which the [shell](shell.md)
describes.

| Shape | Class | Used for |
|---|---|---|
| Popover, a lifted card near its button or at the top of the window | `.pop`; the menus and lists of `ui/` draw the same surface | Search, menus, lists of a select, notices |
| Dialog, a card in the middle of the window | `.dialog` | Questions, forms |
| Panel, a region at an edge of the page | `.dock-region` | Terminal |

## Popovers

A popover has a hairline, the radius `--r-lg` and the shadow `--sh-pop`. What does
not fit scrolls inside it.

- **Search** (`CommandPalette.vue`, 720 px wide, at most 76% of the height of
  the window, near its top): a field without a frame, the types and groups of rows.
  The chosen row lies on `--bg-active`. The ground of a row reaches a little beyond the
  edge that the field, the types and the headings share. On a phone the panel is the
  window: the rows, then the types once something is typed, then the field, which ends
  above the keyboard. The field and the cross beside it are two round pieces, and the rows
  fade out before them.
  How it finds things is part of the [shell](shell.md).
- **Menus and lists** (`AppMenu.vue` for commands, `AppSelect.vue` for a value):
  `ui/place.ts` puts them beside their button and keeps them inside the window.
  A panel at the side of what was pressed, such as an open event, grows downwards: it opens where
  there is room for that (`room`), and moves up only when it would leave the window.
- **Panels at a control** (`AppPanel.vue`) hold a few fields or switches that belong to
  it. `ValuePanel.vue` is one with its control, for a line of values under a text; a
  value that is chosen from a list stands in the same line as an `AppSelect` that is
  `inline`. ⌘Enter in a panel closes it and sends the form that its control is in.
- **Notices** (`Toaster.vue`): in the corner at the top right, below the bar and beside a pane
  at the right, so that they lie over no button of a bar and no field to write in. There are at
  most five, each with a dot in the color of its kind. A notice may carry one button. It goes by
  itself after six seconds unless its sender says otherwise. What the server tells is kept for two
  weeks (`internal/notice/record.go`) and listed on the page Inbox, below what waits. A notice about
  something that the Inbox lists (`Notice.Waits`) is none of them: the number in the navigation has it.

## Dialogs

`AppDialog.vue` draws the ground behind the dialog, the title with the close
button, the body that scrolls, and the foot with the buttons. Its content owns
the rest.

| Size | Width | Used for |
|---|---|---|
| small | 440 px | Signing in with a code, the comments of a spec on a narrow screen |
| wide | 720 px | A new task, the trash, a workspace, the shortcuts |
| full | up to 1440 px | An enlarged diagram |

A dialog with `paper` is a sheet to write on, with the parts of `styles/sheet.css`: one field with
its button in it, and a row for each value. It is as high as these and has no foot. On a phone the
field is below the rows, stays in sight while they scroll, and stands on the keyboard while that is
up. `--sheet-side` is the distance of all of them from the edge. [A new
task](agents-move-the-work.md#a-new-task) says what is where.

On a phone a small dialog, and a wide one with `sheet`, lies at the foot of the window and is as high
as its content, with the page in sight above. It is 8px inside the window, with round corners (`--r-sheet`). The
others take the whole window. Neither is glass, because what is written there is read and changed.

The title, the buttons beside it and the cross are centered on one line, `--head-line`, whatever their
height.

**One dialog is seen at a time.** A dialog that opens another one steps aside for it
and comes back when that one closes. `ui/layers.ts` knows which one lies under which,
so that who opens a dialog need not. A dialog that was replaced is transparent and not
hidden, because it has to take the focus when it comes back.

The cross, Escape and a press beside the dialog close it, so the foot has no button
that only does the same. It has one where leaving means something else than closing,
such as **Not now**. All ways out ask the content first. On a phone a full dialog is a page:
it has an arrow at the left in the place of the cross.
A dialog that holds text which the person typed asks before the text is lost. At
720 px or less, a dialog lies at the bottom of the window, and the wide and full
ones fill it.

`ConfirmDialog.vue` draws one question at a time: a confirmation, a message or a
prompt for one line of text. Over a page it is a small dialog. Asked by a dialog, it
is a part of that one: it lies at its foot, on the same width, and what is above it
waits. The button that
goes on has the focus, except when the action destroys something: then Cancel
has it, and the other button is drawn in the color of danger.

## A task beside or over a page

An open task is none of these. It is a panel beside the page that it was opened on, or takes all of its
place: the navigation is in use beside it, the shortcuts go on, and Tab leads out of it. `usePageOver`
in `ui/layers.ts` gives it the focus, has Escape leave it when no layer is open, and gives the focus
back. In a field, Escape leaves the field first. What it is for is in [Task Detail](task-detail.md#panel-and-full-width).

## Terminal

`DockWorkspace.vue` holds the page in the middle and a region at each edge. The
terminal can be docked at any of them, by its buttons or by dragging its head,
and can fill the whole page card. The line between a region and the page sets
the size, 120 px at least. Edge, size and state are remembered
(`terminal/layout.ts`, `terminal/dock.ts`).

The terminal has one tab for each shell, over a single connection
(`terminal/connection.ts`). The last 100,000 bytes of each shell are kept, so its
text can be drawn again when its tab is chosen. After a lost connection the text
stays and the console connects again. The panel is mounted once and moved
between the edges, so a move or a close ends no shell. Its edge is the one of a
list (`ui/PaneEdge.vue`), so a finger and the arrow keys change its size too. The ground, the text and
the cursor have the colors of the console (`terminal/theme.ts`).

## Files and Artifacts

`ArtifactsPage.vue` shows what agents made to be looked at as small pictures (`ArtifactCards.vue`), or the
one that is open. A picture is the artifact itself in a frame without rights, drawn at a fifth of its size.

`FilesPage.vue` has the list at the side and the open files beside it. Without an open file it
begins with what agents did (`FilesStart.vue`): the files that tasks changed last, each below its task
(`TouchedFiles.vue`). The server finds the task of a file
(`shipping.Touched`): it is the one whose commit is the newest of the file. A file with a later
commit of somebody else, or with changes that are not committed, is not in the list, because the
task no longer answers for what it holds. The address owns what is open: a file, a folder, or
nothing. The page first
stood beside the board; [One Purpose for Each Page](../one-purpose-per-page.md)
says why it is a page of its own. `FileTree.vue` lists every folder of the
workspace as one tree, each folder under its name, open at first. `fileTree.ts`
holds which folders are open, so they are the same when the page comes back.
Git's own data is left out. A folder that is loading, empty or could not be read
says so in its place.

The tree works from the keyboard as the ARIA pattern describes: one row takes the
focus with Tab, the arrow keys go on from there, Space looks at a file and Enter
opens it to write in. A click looks at a file, a double click keeps it.

`CodeComments.vue` stands below the tree. The comments are closed until the person opens them and take less than half of the
height, so that the files keep theirs.

The edge of the list (`ui/PaneEdge.vue`) sets its width, with the pointer and with
the arrow keys, between 200 and 520 px; the width is remembered, and drawing the
list narrower than 150 px folds it away. What shows it again is in the bar after the name of the page
(`ui/ShowList.vue`), so that the page has the width of the list.

## Edges

What a person can pull to another size has one edge, `ui/PaneEdge.vue`, with the pull of `ui/pull.ts`: the
sidebar, the lists of Files and Plan, the pane of a project, the panel of an open task and the terminal.

- It is caught 3 px before the line and 4 px behind it, more at a panel that floats, and more with a finger. The
  pointer is `col-resize` or `row-resize`, and a thin line shows under it and with the focus.
- The arrow keys move it by 20 px. A double click gives the pane its usual size.
- A pull selects no text. A press alone chooses no size.
- The size is kept in the browser. In a window without the room for it the pane is smaller, and the choice stays.

The lists of Settings and of Docs have a fixed width, and so have the columns beside a spec, a commit and
the map.

A window of 900 px or less has no tree and no tabs. A folder is a page there
(`FolderPage.vue`), with its name and what can be done with it in the bar, and a way back to the
folder above it; the first folders are below what agents did. The rows have no menu. An open file
is its text alone, without line numbers. Comments that are not resolved are open below their lines, since nothing
beside the lines tells of them, and **Comment** in the menu begins one at the cursor. At
the foot of a phone, `chat/AskField.vue` asks an agent about the file, in a chat of its own.

## Editor

Open files are tabs (`EditorTabStrip.vue`); without an open file there is no
strip. **Save** is there only while something is not saved. A file that was only
looked at has its name in italics, and the next one takes its place. A dot marks
text that is not saved, and closing such a file asks first.

`editorTabs.ts` holds the text of each file, so that nothing is lost when the
editor is taken away and another page is opened. A file belongs to a folder of a workspace;
while another workspace is open its tab is hidden and its text is kept.

The editor shows the text exactly as it is on disk: its line ends, a mark at its
beginning, and JSON as it was written. What is not UTF-8 text is named as a
binary file with its size, because a save would destroy it. A file above the limit
is named with its size and the limit.

| What happens | What the editor does |
|---|---|
| The file changes on disk, nothing is unsaved | It shows the new text and keeps the place in it. |
| The file changes on disk, there is unsaved text | One line names the task that changed it, if one did, and has **Compare**. The dialog shows both texts and has **Reload** and **Overwrite**. There is no Save until the person has chosen. |
| The file is deleted | A bar says so and offers to save the text again. |
| A save finds another version than it started from | As for a change with unsaved text. Nothing is overwritten. |
| A save fails | The reason stands above the text, which stays unsaved. |
| The person goes on writing during a save | What came after stays unsaved. |

**Overwrite** names the version that the person was told about, so a still newer
change is told as well. In a git repository each save makes a commit, and the
editor says that before the save.

The line of the cursor shows at its end who changed it last, when, and the subject of the
commit (`lineHistory.ts`). It is no part of the text: it cannot be selected or copied, takes no
room in the line, and is cut where the window ends. The tooltip has the date and the short hash.
A file that git does not track shows nothing, and neither does a phone.

`historyHere.ts` asks for all lines of a file at once (`GET …/explorer/blame`), when its lines are
first seen and again for each new version of it. The answer names the version that its numbers are
of, and one of another version is left out. What is written after that is followed through the
changes of the editor, so a line keeps its commit when others are written above it. A line that was edited is
"Not committed yet" until it is as before or saved. A failure is silent, because nobody has asked for it.
The server says whether an author is the person who works in the folder, by the address in the
settings of git, and does not send the addresses. It gives up after 20 seconds.

`folderChanges.ts` keeps one stream of changes for the tree and all open files.
It rests while the page is out of sight; when it begins again, everything is read again. A file is read
when a folder that holds it has changed, and its version tells whether it is new.

## Tests

- `ui/layers.test.ts`, `ui/AppDialog.test.ts`, `ui/AppMenu.test.ts`,
  `ui/AppSelect.test.ts`, `ui/ConfirmDialog.test.ts` and `ui/toast.test.ts`: the
  keys, the focus, and what may refuse to close.
- `shell/CommandPalette.test.ts` covers the keys, the focus and the menu of the
  search, `shell/usePaletteRows.test.ts` its groups and what the server adds, and
  `shell/palette.test.ts` how a name is matched.
- `terminal/*.test.ts`: the arrangement, the drag to an edge, and the connection
  with several shells.
- `files/files.test.ts` uses the tree, the tabs and the editor as a person does,
  against a server that checks versions. `files/compare.test.ts` covers the
  differences between two texts, `files/lineHistory.test.ts` who changed the line of the
  cursor, `files/editorTheme.test.ts` the colors of the editor.
- `tests/designSystem.test.ts`: no blur but that of the [glass](tokens-and-primitives.md#glass) of a phone, the bars that a page scrolls
  beneath, and colors only from the tokens.
- The browser checks (`frontend/scripts/ui-shots/`) open `search`,
  `search-type`, `search-typed`, `search-nothing`, `search-actions`, `shortcuts`,
  `trash`, `workspaces`, `workspaces-path`, `first-start`, `first-start-other`,
  `first-start-nothing`,
  `terminal`, `board-files`, `task-prompts`, `file-open`, `file-history` and `file-changed`.

## Decisions

- **Keys are drawn as key caps** (`kbd.key`). A dot with a word stands for a state,
  and a key is none.
- **A question without a title has no head.** The message is then the first thing
  in the card.
- **The ground behind a dialog is a tint and has no blur**, on a phone too: what lies below stays the
  page that the person was on.
- **The editor has a theme of its own** (`files/editorTheme.ts`), made of the
  tokens, so that code follows the palette and light or dark like everything else.
- **Who changed a line is no link.** The page of the commit exists, but a press behind the end of
  a line puts the cursor there, and the second press of a double click would leave the file.
- **Each browser check has its own browser context.** What one screen remembers,
  for instance an open chat window, cannot cover the controls of the next.
