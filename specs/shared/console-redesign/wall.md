---
title: The Wall
status: complete
depends_on:
  - specs/shared/console-redesign/chat.md
  - specs/shared/console-redesign/tokens-and-primitives.md
affects:
  - frontend/src/wall/
  - frontend/src/chat/ConversationView.vue
  - frontend/src/shell/AppRail.vue
  - frontend/src/styles/tokens.css
  - internal/handler/wall.go
effort: medium
created: 2026-12-29
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# The Wall

## Overview

The mark of Wallfacer is a person at a wall that is being built. The console says the
same with real work: every task that has landed is a brick, an agent at work lays the
next one, and what waits for the person hangs above its place until they have decided.
Whoever opens Wallfacer sees in one look how much has been built, what is going on and
what is held up by them.

The wall stands above the field of a new chat, which is where a day begins. It is a
picture of the workspace and no decoration: each brick is a task, has its title and
opens it.

## What is seen

| On the wall | Means |
|---|---|
| A brick | A task that has landed. The longer the agents worked on it, the wider it is. |
| A brick through which light runs, with the name of the task above it | An agent works on it. How far it is nobody knows, so nothing says so. |
| An amber brick that hangs above an empty place | It waits for the person: a review, a question. |
| A broken red brick at an empty place | It failed. |
| The blue circle | The person. It stands at the lowest open place, and the wall grows towards it from both sides. |

The number above the person, where the sky is always free, counts the tasks that landed in the last seven days. In a
workspace in which nothing has landed the person stands on the ground before the outline
of a wall, and one sentence in the place of the number says what a brick will be.

The field asks what to work on, so the page has no title above it. Below the field are the
tasks that need the person, at most four, each a row with its reason that opens it. When
there are none, the ways to begin a chat are there instead. Names are said once: a task
that is at work has its title on the wall and is not in the list of the rail while it is
there, and one that waits has it in the list.

## How bricks are laid

`wall/lay.ts` computes the wall from the widths of the bricks, in the order in which
the tasks landed, and the width of the page.

- **A new brick takes a free place and moves no other.** The person comes to know
  where things are, and the fall of one brick is seen.
- **A brick lies on others over its whole length.** The sides are therefore stairs.
  The slopes differ, because a wall that is its own mirror looks like a pattern, and
  they are flatter in a wide window, so that the wall keeps its height.
- **The view follows the person**: two courses below the place where they stand are
  in sight.

The server sends the last 100 to 200 tasks that landed. They begin at a multiple of
100, so that the wall stays the same until 100 more have landed. A change of the
width lays it anew.

What waits longest for the person hangs nearest to them. A task at work does not stand in
the course of the person, where its name would lie over them. The name begins at the brick
and goes on towards the middle, where nothing is above the wall, and a brick hangs less
high than a name, so that nothing lies over another thing.

## Server

`GET …/tasks/wall` answers `{landed_lately, bricks: [{id, title, worked_ms, landed_at}]}`
for the tasks that the caller may see, archived ones included and deleted ones not. The
time is that of the last landing. A task that was accepted without a change is not
among them, because nothing was built.

The console asks again when a task has landed, was taken back or was deleted. What is
at work and what waits it knows already from the stream of tasks.

## Rules that hold

- The wall is one picture for a screen reader, with the numbers in its name. Bricks
  are a second way to tasks that the board, the archive and the search reach with the
  keyboard. What is at work is a link.
- The height is fixed before anything is loaded. A wall that cannot be loaded leaves
  its room empty and says so in one line; the field works without it.
- A brick falls once, when it lands while the page is open. With reduced motion it is
  there at once.
- With the first message the wall goes, and the conversation takes the page.

## Tests

- `lay.test.ts`: no two bricks overlap, each is carried, a new one moves no other, and
  the person has room, for widths from a phone to a wide screen and up to 200 tasks.
- The page: a brick opens its task; a task that lands while the page is open is on the
  wall; work and what waits are told apart; an empty workspace; a failed load.
- The handler: the order, the first brick at a multiple of 100, what a person without
  access does not get.
