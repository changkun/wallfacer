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
so color is kept for things and never spent on a control: five colors for what the
system reports, a few for the names that people give, and one rare accent.
Everything else, buttons and switches included, is ink on a neutral ground.
Surfaces are matte. A hairline separates what lies side by side, a fill marks what
is open, and only what floats over the page has a shadow. The bars that a page
scrolls beneath are frosted, which shows that it goes on. Rank is drawn with the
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
| [wall](console-redesign/wall.md) | What has been built, is at work and waits, above the field of a new chat |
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
read. Below 860px the rail becomes a drawer, and below 720px controls grow to a
size that a finger can hit.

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

- **Only bars are glass.** Text over blurred content has no fixed contrast, and
  blur costs the most where it is large and what lies beneath it changes all the
  time. A bar is small, and its ground is so dense that the contrast can be
  computed for the worst that may lie beneath it. No dialog, menu or panel is
  glass, and no bar lies over the terminal or a canvas.
- **No logo on a working screen.** The person knows which program is open; the
  first line of the navigation is for what changes, the workspace. The mark is in
  the browser tab and under Settings › About.
- **The mark is a person at a wall that is being built**: four bricks on a tile
  and a deep blue circle, two courses high, where the next bricks would go. Nothing in
  it is mirrored, because a mirrored one looks like a pattern and not like a wall. The
  bricks are as far from each other as from the circle, and none is cut. One gradient
  goes through the whole wall, from a dull blue to a dull red. The bricks are duller
  than the circle, which is the largest and the brightest thing in the tile and can be
  seen at 16px. White bricks stood out more than it did, and a flat color for each
  course looked like a flag. The tile is white in the light theme and nearly black in
  the dark one; bricks and circle are the same on both. The colors are its own, and no
  palette changes them.
  Pressed under Settings › About, the wall goes, and as it is laid again its first
  course lifts the person back up.
- **The mark is drawn once**, in `ui/brand.svg`, whose tile follows the theme of the
  page. The console and the website show that file, and `ui-shots/regen.sh` makes a
  light and a dark icon from it. The tab takes the one that fits the theme of the
  browser, and the home screen of a phone the dark one.
- **The accent is not the color of the main button.** The button that starts work
  is ink in every palette, and so is a switch that is on. The accent marks links,
  the focus and what is new. With five colors for states beside it, a colored button
  would read as a state.
- **The accent is the blue of the person in the logo, in Graphite ink, and no palette is orange like the earlier one.**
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
