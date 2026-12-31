---
title: Console Redesign
status: complete
depends_on: []
affects:
  - frontend/src/styles/
  - frontend/src/ui/
  - frontend/src/lib/
  - frontend/src/shell/
  - frontend/tests/
  - frontend/scripts/ui-shots/
  - docs/guide/
effort: xlarge
created: 2026-09-05
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Console Redesign

## Overview

The console is the tool in which a person gives work to agents, watches it, and
decides on the result. It is open all day beside an editor, on a wide screen and
now and then on a phone. This spec says how it looks, how its code is arranged,
and what every screen of it promises. Each screen has a spec of its own.

The look follows from the use. Many tasks in several states are on one screen,
so color is kept for things and hardly ever spent on a control: a few colors for what the
system reports, a few for the names that people give, and one rare accent.
Everything else, buttons and switches included, is ink on a neutral ground. Only what merges is green.
Surfaces are matte. A hairline separates what lies side by side, a fill marks what
is open, what floats over the page has a shadow, and a field has a faint one. A bar that a page
scrolls beneath has the ground of the page, and letters run out into it. Rank is drawn with the
grey of the text, so that a screen full of names stays calm. For the same reason
a control inside the content is words and not a box: a screen has one ink button
and few frames.

## Parts

```mermaid
flowchart TB
  T["styles/<br/>tokens, palettes, primitives"]
  L["lib/ · api/<br/>formats, names, the server"]
  U["ui/<br/>dialogs, menus, icons, loading, actions"]
  S["shell/<br/>rail, top bar, search, panels"]
  F["one folder for each feature<br/>board, task, plan, chat, agents, routines, …"]
  T --> U
  L --> U
  U --> F
  U --> S
  F --> S
```

A folder of a feature holds its screens, stores, functions and tests together.
What two features need goes down into `ui/` or `lib/`, which know no feature;
`tests/structure.test.ts` holds that. The website in `site/` is built from the
same source and uses the tokens, but has styles of its own.

| Spec | What it covers |
|---|---|
| [tokens-and-primitives](console-redesign/tokens-and-primitives.md) | Colors, sizes, shadows, and the shared classes |
| [shell](console-redesign/shell.md) | Rail, top bar, search, workspace, layers, requests |
| [board](console-redesign/board.md) | The board, its cards, and writing a task |
| [task-detail](console-redesign/task-detail.md) | An open task |
| [plan](console-redesign/plan.md) | Specs, their tree and their comments |
| [chat](console-redesign/chat.md) | Conversations with an agent |
| [agents-and-workflows](agents-and-workflows.md) | Agents and workflows |
| [secondary-screens](console-redesign/secondary-screens.md) | Analytics, Routines, Map of the plan, Whiteboard, Artifacts, Docs |
| [settings](console-redesign/settings.md) | Settings |
| [panels-and-overlays](console-redesign/panels-and-overlays.md) | Dialogs, menus, files, editor and terminal |
| [text-fields](console-redesign/text-fields.md) | Fields in which Markdown is written |
| [verification-and-docs](console-redesign/verification-and-docs.md) | Tests, browser checks and pictures |

## The page

```mermaid
flowchart LR
  subgraph window["window, --bg-deep"]
    direction LR
    rail["rail, 228px or 52px"]
    subgraph main["page card, 8px from the edge, radius 12px, --bg"]
      direction TB
      topbar["top bar, 46px"]
      content["page, and the panels docked beside it"]
    end
  end
  rail --- main
```

The page is one card on the ground of the window. All blocks of a page share one
left and one right edge (`PageFrame`), and text keeps a width in which it can be
read.

**Below 860px the page is that of a phone.** It has no rail and no card: it is white, black in the
dark, goes up to the edges of the window, and scrolls beneath what steers it. That floats over the
page as pieces of [glass](console-redesign/tokens-and-primitives.md#glass): round buttons at the top,
the field to write in, and [the bar at the foot](console-redesign/shell.md#the-bar-at-the-foot-of-a-phone).
A finger presses 44px, one edge of 16px holds for all that is on the page and over it, and what is
one line high is a capsule.

## What every screen promises

- **What is loaded has four states**: loading, failed with the reason, nothing
  there with what can be done, and the content. A failure never looks like an
  empty list.
- **What a person does runs once and is answered.** The button is busy
  meanwhile. When the server refuses, its sentence is shown, and the screen shows
  what is stored, not what was hoped for.
- **What lies over the page is a layer.** Escape closes the one on top, the focus
  goes in and comes back, and the page behind takes nothing.
- **Every text can be read** on the ground it lies on, with a contrast of 4.5 to
  1, in every palette, in light and dark. Text that is cut off has its full form
  in a tooltip or one press away.
- **Every control has a name and can be reached** with the keyboard, and it lies
  inside the window at every width.
- **One thing has one name and one format** on all screens (`lib/labels.ts`,
  `lib/format.ts`). No value of the server is shown as it is.
- **A screen has only what is needed there.** No sentence repeats its title,
  explains the design, or says what the next control says itself. A badge marks an
  exception; what every row has is a word in grey. No box has a colored line at
  its left.
- **Nothing moves by itself.** What is loaded later has its room before, and one
  skeleton is used for all of it.
- **A row opens by a press anywhere on it**, and a dialog opens no dialog.
- **A movement says something**: that work is going on, where a thing came from,
  or where it went. Nothing moves for its own sake. What a person does counts at
  once and waits for no movement, and with reduced motion everything stands still.

## Decisions

- **Only a phone has glass, and only what floats over its page.** A window on a computer has room
  for bars beside the page, and there a bar that lets the page through is a blot that changes with
  every line. A phone has no such room: a solid bar takes a tenth of the page away at each end, and
  the system around the page, the browser as well as every other app, floats over what it shows.
  Three ways were compared there. Solid bars look like a page of the computer made narrow. Clear
  glass has no fixed contrast. Glass so thick that words on it have 4.5 to 1 over anything, also over
  the ink of a button, keeps the promise of every screen and still says that the page goes on. The
  cost of the blur is that of a few small pieces and not of a whole bar.
- **No logo on a working screen.** The person knows which program is open; the
  first line of the navigation is for what changes, the workspace. The mark is in
  the browser tab and under Settings › This computer.
- **The mark is a letter n with a ball in its door**: two flat shapes in two colors, the
  letter in ink and the ball in gold. On a dark ground the letter is light. The colors are
  its own (`--brand` and `--brand-ball`), and no palette changes them. Pressed, the ball
  rolls out of the door and back, once, and nothing else moves.
- **The mark is drawn once**, in `ui/brand.svg`. The console and the website show that
  file, and `ui-shots/icon.mjs` makes the icons from it: for the app, which a notification
  and the home screen of a phone show, the light mark on a square of ink, and for the tab
  the mark alone, dark or light by the theme of the browser.
- **The accent is not the color of the main button.** The button that starts work
  is ink in every palette, and so is a switch that is on. The accent marks links,
  the focus and what is new. With the colors for states beside it, a colored button
  would read as a state.
- **What merges is green, and what is merged is purple.** These are the colors of GitHub, which people know
  from there, and a merge is the one step that changes the branch of the person. The button has a green of its own
  (`--merge`), darker than that of a state, so that white words on it can be read. A task whose changes were merged says
  Merged in purple, and one that had none to merge says Done in green.
- **The accent of Graphite is ink, and no palette is orange like the earlier one.**
  That orange is the color of the maker of one of the harnesses, and the console
  belongs to none of them. Since a link has no color of its own then, a link in a
  text is underlined in every palette. The other palettes keep a hue for the accent.
- **States are clear colors in small places**: a dot, a note, a pill. Five of them
  appear on one board and still rank behind the text, because nothing around them
  has a color. As text they are drawn towards the ink, because a color that works
  as an area is too light for small letters.
- **The parts are the console's own**, and so is the store of the session. No
  package is shared with another product. Dialogs, menus and lists have to agree
  on focus and keys, which one package per part cannot do. The session took one
  function from such a package, which came from a repository and brought 24
  others that nothing used.
- **Folders by feature, not by kind.** A change to a screen touches its
  component, its store and its test, and those stand beside each other.
