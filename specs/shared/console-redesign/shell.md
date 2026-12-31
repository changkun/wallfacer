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
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Shell

## Overview

The frame around every page: the rail on the left, the bar on top, the page, the
panels docked beside it, and the dialogs that every page can open.

```mermaid
flowchart LR
  L[AppLayout] --> R["AppRail<br/>workspace, ways back and forward, branches,<br/>new chat, search, pages,<br/>projects, chats, account"]
  L --> B["on a phone instead:<br/>BottomBar and MoreSheet"]
  L --> M["page card"]
  M --> T["Topbar<br/>name of the page, what is open in it,<br/>its tools, chat, terminal"]
  M --> D["DockWorkspace<br/>page and terminal"]
  L --> O["dialogs, search, chat window, notices"]
```

## Rail

Its width is `--rail-w`, folded `--rail-w-fold`; whether it is folded is
remembered. Its edge is pulled between 200 and 360 px (`shell/railWidth.ts`), which is remembered as well and
comes back when it is unfolded. [Edges](panels-and-overlays.md#edges) says what every edge does. It lies on the ground of the window, and the page beside it is a sheet with round corners and a
hairline, except on a phone. Everything in it is a row of one height without
a frame, with one line for the marks and one for the words: the workspace, a new chat, the search, the pages,
the projects, the chats and the menu at the foot. The branch is lower and paler, because it belongs to the
workspace above it. The row of the open page has a fill, also when the rail is folded, and is the
only one of them in medium weight.
From top to bottom:

- **The workspace** (`WorkspaceMenu.vue`) with the state of the connection, and
  beside it the way back (below) and the button that folds the rail. A long name ends with an ellipsis before them. The menu (`WorkspaceList.vue`) shows the workspaces, the one opened last first, and
  what goes on in them, opens one, and leads to its settings. Its field finds one
  by name or path and takes the path of another folder; "Open a folder…" opens
  the folder window of the system. A folder that has no workspace gets one.
- **Branches** (`WorkspaceBranches.vue`): one row for each folder that is a git
  repository. The branch opens a menu to switch or create one. At the right
  of its line stands one button, `SyncButton.vue`, with the commits to get and to send; while a
  task resolves a conflict of the branch, it leads there. Rebase stands below.
- **New chat** and **Search**. New chat opens an empty chat that belongs to no project, on the page of these chats ([Chat](chat.md#where-a-chat-stands)),
  with the cursor in its field, and has the key `newChat` of `ui/shortcuts.ts` on every page (`shell/newChat.ts`). The chat is
  made with its first message, so pressing again only puts the cursor back. Its row is marked while such a chat is open and nothing was sent. On a phone the keyboard waits for a tap on the field.
- **What is about the workspace**: Inbox, Schedule, Ideas, Library. Inbox has the number of what waits for the
  person, in gold (below). Ideas and Library stand for several pages each, and lead to the one of them that was
  used last ([below](#ideas-and-library)).
- **Projects**, each a way to its page (`projects/ProjectRow.vue`, on `ui/NavRow.vue`), with a tile in a color that follows from
  its ID (`ProjectTile.vue`). At its end is how much in it waits for the person, or a moving mark while a
  task or a chat of it is at work. That gives way to the menu of the row, Edit and Close, while it is pointed
  at or has the focus. **+** makes a project; once one is closed it is a menu, with **Closed** as the other entry.
  The first project comes last, because it holds what is in no other.
- **All projects**: Board, Shipping. They have no number, because their work is counted at its project and
  at Inbox already. A dot at Board says that tasks have come up.
- **Chats** (`chat/ChatRows.vue`): the chats of no project, the newest first, without those in the archive and those of
  a task. Eight at most; with more, **All chats** leads to the list of them, and is marked while that or a chat without a row is open. The names begin on
  the line of the marks. At the end of a row is what the list of chats shows there: the agent answers, an answer was not seen, a task waits.
  It gives way to the menu of that list (`chat/chatActions.ts`). The row of the open chat is marked, and no project is.
  Without such a chat the group is not there.
- **The person and the settings**, in one row at the foot. The button of the person (`AccountMenu.vue`) has their picture
  or initials, their name and the organization they work for. Without a sign-in it has the icon of a person and says so. Its menu has Usage with
  what was spent lately, Docs, the shortcuts, the theme, and the account with its organizations where the server has a sign-in. It is marked
  while one of its pages is on screen. The gear beside it opens the settings with one press. The folded rail has no room for it in that row, and a row of its own would move
  the agents above it, so the menu has the settings then.

**Projects that nobody uses are behind More.** Nothing stores when a project was used last. It follows from its
newest chat, its newest task on the board and the day it was made (`projects/unused.ts`); after 30 days without
any, the project is behind **More**, which opens by itself while the page is about one of them. The first
project is always there, and so is one in which something waits or runs. An archived task and a note are not
known to the console at that point, and do not count.

**The plan has no entry.** It marks the project that it is about: that of the open spec, or the one it shows
(`projects/here.ts`).

**Folded**, the rail has the marks alone, and each of them is where it was: folding moves the edge of the
rail and nothing in it. The heading of a group keeps its height and is a short line there, or its **+**; the
button that folds the rail takes the place of the branch. A number lies over the corner of its mark, outside
of the letter. Where the branches need another height than what there is to do with them, all below them goes
to its place in one movement (`useSlide`).

The chats have no marks, so they are not in the folded rail. When it was scrolled down to them, the room they leave
stays below the last row (`shell/heldScroll.ts`), so that what was on screen does not move.

**The ways back and forward** are two arrows to the view before and to the one that was left with the first,
for whoever was brought to a page by a notice or a link (`ui/visited.ts`). They do what Back and Forward of the browser do, so a
pane that keeps where it was read (`ui/keptScroll.ts`) is there again. Each is grey while this tab has no such view. The folded
rail has no room for them: there they stand at the left of the bar of the page, once there is a view to go to. A phone has only
the one that leads back, because its browser has a gesture for both. A page with a way back of its own there keeps that one, so
there are never two. The arrows have no key, because those of the browser differ by system.

`nav.ts` lists the pages, and is the one source for the rail, the menu, the
name in the bar, the title of the browser tab and the search.

Below 860 px there is no rail.

**A number is what waits for the person**, on every device, and only Inbox and the projects have one. All of
them, and that at the beginning of the title of the browser tab, come from `useInboxStore` (`inbox/inbox.ts`), so
no two can disagree. What runs is not counted: it asks nothing. `PageSign.vue` draws the number, the mark and
the dot, for the rail, folded or not, and for the bar of a phone.

## Ideas and Library

Two entries stand for several pages each:

| Entry | Its pages | What they have in common |
|---|---|---|
| Ideas | Notes, Whiteboard | What a person has in mind, before it is work |
| Library | Files, Artifacts | What there is as a file |

`PAGE_GROUPS` in `nav.ts` lists them, so a further page is one more line there and a route. Each page keeps its
own address. `shell/pageGroups.ts` finds the group of the open page and keeps for each group which page was used
last, in this browser. The rail and the sheet of a phone lead there.

In the bar the names of the pages stand as tabs in the place of
the name of the page (`GroupTabs.vue`), and the open one is the `h1`. So no page gets a second bar. A line
divides them from what is open. A phone has them too, except where one thing is open: a note, a drawing, a file and
an artifact have the way back there.

## The bar at the foot of a phone

Below 860 px `BottomBar.vue` floats over the end of the page: Inbox, Projects, Board, Schedule
(`PHONE_PAGES` in `nav.ts`) and **More**. Projects is a page with the list of the rail (`projects/ProjectsPage.vue`), with the
closed ones below; it is marked on the plan too, and shows its list also when there is one project only. More is marked while a page is open that is behind
it only. Each entry is an icon without a word: the page that it opens has its name at the top in large
letters. The name is what a screen reader says and what a pointer shows (`title`). The numbers and dots are those of the rail. The top bar has no menu button then, so the navigation is
there once.

**More is a sheet that comes from there** (`MoreSheet.vue`), under the thumb that opened it. It
has what the bar has not, and nothing twice. The workspace is its title, a button that opens the
menu of workspaces, and below are its branches, the
other pages (Ideas, Library, Shipping, Settings, Docs), a newer version, the account where the server has a sign-in, and at its foot the search and **New chat**. The chats
of no project are on the page of the first one, because the sheet does not scroll to a list. The
pages are entries like those of the bar (`PageTile.vue`), each with one press and with its name below the icon, also Settings and
Docs, which the rail has in a menu. While the page shows one thing and the bar is away, the
button at the top opens it, and it has the pages of the bar as well. It closes with a change of
the page or the workspace. "Open folder" of the search opens it with the menu of workspaces.

**What a person does most on a page is beside it**: a round button in ink with a **+**, as high as the bar
(`FootButton.vue`), for a new task, project or event. It comes and goes with the page, and the bar gives it the room.

**A project has its parts there.** Chat, Work, Plan and Notes take the place of the pages while a project is
open (`usePartsAtFoot` in `ui/bar.ts`), Work with the number that waits, and **+** beside them makes what the open
part has. The arrow at the top leads back to the list of projects, and with it to the pages. So the thumb that
goes from page to page also goes from part to part, and the top of the window has one bar.

**It steps aside for one thing.** A page that shows a single thing calls
`useOneThing(() => …)` (`ui/bar.ts`) with the way back from it, `{ label, to }`, or with `true`
when it is in no list. The bar at the foot is gone then, and `PageBar` has the way back as an
chevron in a round button at the left, without words. An open chat, spec, file, artifact, note, commit, review, agent and workflow do so. A
drawing and an open terminal are in no list: the menu button stands at the top there.

**A wide window has it too where the list is not beside the thing.** A task at full width, an open note, commit,
review, artifact, agent and workflow stand in the place of their list and say so with `over`: the bar of a wide window has the
way back then, with its words, "‹ Shipping", in place of the name of the page. A
spec and a file have their list beside them and need none. With `afterName` the bar keeps the name
and has the way back after it, because what it names is still there: the list of the settings beside
a workflow, the tabs over an open note or artifact. The code is in `ui/WayBackLink.vue`.

While the keyboard is up (`lib/keyboard.ts`) the bar moves out of the window and keeps its
place, so nothing on the page moves.

**What scrolls under it ends above it.** `--foot-room` is the height that a list leaves free at
its end: that of the bar while it is there, else `env(safe-area-inset-bottom)`. A page adds it to
the padding of what scrolls. `inspect.mjs` fails on a page whose end stays under the bar.

**What a person writes stands at the foot, within reach of the thumb.** `ui/FootPlace.vue` is
the place for it: the frame, every dialog and the window of the chat have one after what
scrolls, directly above the bar at the foot, or on the keyboard while that is up. A page puts
something there by `<AtFoot>` and positions nothing itself. In a wider window `AtFoot` leaves
its content where the page has it.

| `as` | What | When it is away |
|---|---|---|
| `field` | what a person writes in: a note, a message, a comment | while another field was asked for later; `leave` gives it a way out |
| `step` | the main step of what is open, such as "Merge", above the field | while somebody writes |
| `button` | what is done with a selection, such as "Comment" | with the keyboard |

The place sets `--foot-room` to its own height, so what is behind it ends above it. At rest a
field is one line: **+**, its placeholder and the microphone
([Text fields](text-fields.md#the-shape)). It grows to 40% of what is seen. A
text that is a page of its own, such as a note or a file, stays in the page (`stays`). A sheet needs
no place for its field, because it lies at the foot itself ([a new
task](agents-move-the-work.md#a-new-task)). `inspect.mjs` fails on a field for something new in the upper half.

**A search or a filter is no field in a tight bar** but an icon that opens one over the bar
(`BarSearch.vue`, and `SideFilter.vue` for a project), with a cross beside it that closes it. Where the bar has room it is a word among the other tools, without a frame, and
gets a ground and its width while somebody searches (`SearchField.vue`).

**What a finger presses is 44px high.** `--touch` is 44px below 860 px and 0 above. A row takes
`min-height: max(28px, var(--touch))`; what must stay small to look at has the class `.reach`,
which makes the room around it part of it. Small buttons, tabs and segments have that without the
class ([Shape](tokens-and-primitives.md#shape)).

## Top bar

It is `--h-topbar` high and has the ground of the page, which begins at the upper edge of the card
and scrolls beneath it ([Bars and feet](tokens-and-primitives.md#bars-and-feet)). It is one line, and the only bar of a page. `ui/PageBar.vue`
draws it, here and on the console of a server, whose frame (`server/ServerApp.vue`) is itself
what scrolls. From left to right:

| Place | What is there |
|---|---|
| Way back | That of the one thing on a phone, or the one to the view before where the rail does not have it |
| Name | The page, as `nav.ts` calls it, or the tabs of [Ideas or Library](#ideas-and-library). Not the workspace, which the rail names. The page of a project names itself. |
| `beside` | What is open in the page: a drawing, the files, the tabs, the project |
| `tools` | What can be done with the page or with what is open |
| After a hairline, in a wide bar | The chat window and the terminal, the same on every page |

On a phone the bar has no ground, and its parts are pieces of [glass](tokens-and-primitives.md#glass) over
the page. A page of the bar at the foot has its name there in large letters, at the left. A project has
its mark and its name in the middle. The name of a thing that has a heading of its own, such as a task,
comes there once the heading has scrolled away. A name has no piece, because it is not pressed.

A page puts its parts there with `<InBar place="…">`, a `Teleport` that needs no
registration: the part belongs to the page, and goes with it. Where there is no bar,
or no room (`off`), the part stands where the page has it.

- **The name is the `h1`** unless the page has a heading of its own, which says so
  with `usePageHeading`. `PageFrame` drops a title that is the name in the bar, and
  then puts its actions into the bar. A heading that names something else, such as a
  spec or a note, stays in the page with its actions.
- **Below 560px the bar is tight** (`barIsTight`): what is open takes the place of
  the name, `.topbar__word` hides the word beside an icon, and what has no room goes
  into the one "…" menu at the right. The bar measures itself, since the rail and a wide
  window decide as well.
- **The "…" menu** has what the page puts there: `BarMenu` is the menu of a page that joins it
  in a tight bar, `useBarCommands` adds single commands, and `useBarPanel` a panel such as
  View. After a line it has the chat about what is open, and the terminal. The bar itself
  keeps two or three tools.
- `.topbar__yields` marks the one part that gets narrower, such as a search.

`shell/pages.test.ts` opens each page and holds it to one heading, and the rules
"the name of the page stands twice" and "a second bar" are in `inspect.mjs`.

### The chat button

It is the one way from a page to the chat. A page with something open that can go
with a message calls `useSubject` (`chat/subject.ts`), and the button then opens the
window with that attached. It stands above the field, and one press removes it. In a window that is open already, the field offers to attach it. So no page
has a button of its own with the icon of the chat.

## Search

`CommandPalette.vue` finds everything in the workspace by a few letters, from
every page: tasks, projects, chats, specs, files, routines and docs, and the actions,
which are pages, commands and other workspaces.

```mermaid
flowchart LR
  P[CommandPalette] --> R[usePaletteRows]
  R --> T["paletteTasks<br/>tasks, routines"]
  R --> O["paletteSources<br/>projects, chats, specs, files, artifacts, docs"]
  R --> S["useServerSearch<br/>archived tasks, text of the docs"]
  P --> Y[PaletteTypes]
  P --> W["PaletteRow, with AppMenu"]
```

From the top it has the field, a row of types (All, Tasks, Projects, Chats, Specs,
Files, Artifacts, Routines, Agents, Notes, Events, Docs) and the rows in groups. There is no
foot that names the keys: they are under Shortcuts. On a phone the field is at the
foot, above the keyboard and under the thumb that opened it, and the types come
with the first letter, because before it the overview is what is looked for.

| Type | Nothing typed | A text |
|---|---|---|
| All | Waiting: tasks that need the person (`needsPerson` in `task/now.ts`), each with why. Running: tasks and the chat that answers, with for how long. Recent: the tasks and chats changed last. Actions: where work begins. | A group for each type, then the actions |
| One type | Its things, the newest first | What it has for the text, the best first |

A group without rows is not shown, and one that shows only its first rows says
how many there are. When there is nothing at all, one sentence says so.

What the browser has is found at once. The server adds archived tasks and the
text of the docs, from two letters on; when it does not answer, the panel names
what was not searched. The chats and the artifacts are loaded each time the
panel opens. Archived chats are not listed, because the server opens none.

**What comes first** (`lib/nameScore.ts`, `find` in `palette.ts`): a name that begins
with the text, one that has it at the start of a word, one that has it anywhere, one
that has all its words, a thing that has the words in its text, and last a name that
has only the letters in order. That last one counts from four letters on: two or
three are in order in almost every name. For the same reason a word with up to three
letters counts only where a word begins (`lib/wordPlace.ts`), for finding and for marking.

**Rows.** A row has an icon, the name and a short context: the state and the age
of a task, the path of a spec, the section of a page of the docs. A task has the
mark of its state in place of the icon, and the state in words in the context;
under a heading that says the state, the context says why it has it. The words of
the text are marked in the name, and a match outside the name shows its place in what is left of
the line, without the marks of Markdown. So every row is one line, and the list does not
jump between two heights. The pointer and the arrows choose a row,
and a press anywhere on it opens it. The chosen one has a button for the menu of its
other actions; on a phone it has none, since the opened thing has them. There the
context and the place of the match are a second line below the name.

**Keys.** The focus stays in the field.

| Key | Does |
|---|---|
| ↑ ↓ | The row before or after, round the ends |
| Enter | Opens the row |
| ← → | The type before or after, when the caret is at that end of the text and nothing is selected |
| Alt+Enter | The other actions of the row |
| Escape | Closes the menu when it is open, else the panel |

While an input method composes a word, the keys belong to it.

## Workspace

`useWorkspaceAddress.ts` keeps the workspace in the address, so a copied link
opens the same one. The bare address leads to the page that was open last, the first time to that of the
first project (`shell/home.ts`). `useLiveTasks.ts` follows the stream of the server: tasks,
and a workspace that another tab has opened.

A page has one connection for everything it follows (`lib/live.ts`): a browser
opens six to a server for all of its tabs, and streams of their own would use
them up. `lib/connection.ts` knows from it whether the server is there. When it
is away for more than a second, a bar over the page says so and why the page may
be out of date. The bar is the only place that says it: a panel that could not be
loaded looks as if it were loading (`LoadState`), and one that has content keeps it. The page asks at least every eight seconds whether the
server is back, and then loads whatever failed for lack of an answer, without a
press (`onReturn`).

**Without a workspace** the first page (`FirstRunPage.vue`) is in the place of those that need one,
and the frame leads nowhere that would be empty: the rail has the product (`BrandHome.vue`)
where the workspace was, and the menu with Settings and Docs. There is no top bar, for it would name
a page that is not there. A phone has no bar at its foot, and the sheet has the same as the rail.

The first page has one main button. It opens the repository in which the server was started
(`FoundFolder.vue`), which is shown with its path and its branch. Below stands what happens then: an
agent looks through it and proposes three tasks. That is `/next` in a chat of the first project, sent with the same press.
It is only announced, and only done, while there is code and a model is connected. Another folder is behind a quiet
button; opening that starts no agent, because nothing there says so. Where no repository was found the main button is
**Open folder…**, and no field for a path is there before somebody asks for it.

The workspaces of the computer are below. On a phone they come first: its person is not where the
folders are, and goes on with what is there.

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
like an empty list. What is on its way is drawn by `ui/LoadingLines.vue` and by nothing
else. It has as many lines as what comes needs, so that nothing moves when it is there.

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

- The rail belongs to Wallfacer, and the session behind it (`stores/auth.ts`).
- Settings, Usage and Docs stand at the foot and not in the list, because
  they are opened now and then, and the pages of the work all day. Settings have a button of their own,
  because people look for a gear, and not in a menu under their name. The button of the person is called
  "Account and docs", so that the docs are found without an account.
- The bar at the foot of a phone has icons without words. A thumb presses the same five places all day,
  and a word of 10px below each made the bar higher and repeated the name at the top of the page. The
  sheet behind More has the words, because its pages are opened now and then.
- There is no status bar. What it showed stands where it belongs: the connection
  and the branches at the workspace, the counts at the Board.
- The types of the search are a group of radio buttons, since one of them is
  always chosen. The rows are a grid and not a list of options, because a row has
  buttons of its own.
- The panel of the search has the same height with every text and type, so that
  the rows stay where the eye is.
- The name in the bar comes from `nav.ts`. Pages do not write it, and the workspace is
  not there, because the rail names it on every page.
