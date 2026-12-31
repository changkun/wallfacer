---
title: "Website: The Console at Work on the Start Page"
status: drafted
depends_on:
  - specs/shared/console-redesign.md
affects:
  - frontend/src/main.ts
  - frontend/src/page.ts
  - frontend/demo/
  - frontend/scripts/ui-shots/
  - site/
  - .github/workflows/website.yml
effort: large
created: 2026-12-30
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# Website: The Console at Work on the Start Page

## Problem

Whoever opens the page wants to see in a minute what Wallfacer does, from a request to a release, and what
else is in it. A recording shows that well. It has to be made again after each change of the console, in two
languages, two themes and two widths, and nobody can take over in the middle of it. A console that only waits
for the visitor shows nothing until they know what to press.

## Decision

The start page has one window with the console itself, which plays films of itself. A pointer moves, presses
and writes in the real console, and a stand-in inside the window answers what the console asks. A visitor can
take over at any moment.

| Way | What speaks for it | Why not |
|---|---|---|
| Recordings | Simple to show | Made again after each change, 12 MB for twenty, and cannot be tried |
| The console, waiting for the visitor | Small, always the console of today | Shows nothing by itself, and most visitors do not press |
| The console drawn again in HTML for the page | Small and quick | A second console that shows what the first one had last month |
| A server of ours for each visitor | Everything works | Runs programs for strangers, costs money, and somebody has to watch over it |
| **The console with a stand-in for its server, playing films** | Shows as much as a recording, is the code of the product, and can be tried | The answers have to be recorded, and the films and the work of the agents written |

```mermaid
flowchart LR
  subgraph site["changkun.de/tools/wallfacer"]
    page["start page<br/>cases, steps, progress"] -->|"which film, wait, go on"| film
    subgraph frame["window (iframe)"]
      film["film<br/>finds, presses, writes"] --> console["the console<br/>frontend/src"]
      console -->|"fetch, WebSocket"| stand["stand-in<br/>frontend/demo"]
      stand --> world["the state of the demo"]
      story["what the agents do"] --> world
    end
    film -->|"a part begins, it is over"| page
  end
  real["the real server<br/>on the data of the pictures"] -->|"make demo-answers"| answers["recording"] --> world
```

## The films

The first one goes from a request to a release, in five parts: say what you want, an agent works on it, review
the changes, merge, release. Each of the others shows one function in 7 to 26 seconds: Inbox, Board,
Automation, Models, Review, Preview, Sync, Shipping, Errors, Plan, Schedule, Notes, Files, Whiteboard, Agents,
Search, Terminal, Usage and Phone.

Twenty names in a row are too many to choose from, so the page puts the films together by what somebody wants to do:

| Case | Its films |
|---|---|
| Request to release | the first one |
| Manage tasks | Inbox, Board, Models, Agents, Automation |
| Review and ship | Review, Preview, Sync, Shipping, Errors |
| Plan ahead | Plan, Schedule, Notes, Whiteboard |
| Day to day | Files, Search, Terminal, Usage, Phone |

A film finds its controls by their names in the language of the console, as a screen reader would, and waits
until they can be pressed. When one is gone, the film ends and says which, and the test fails. So a film cannot
fall behind the console without anybody noticing.

## The window

- **As wide as the page.** The cases are tabs above it, in the middle, each with an icon. Below it are the steps of
  the open case, each with an explanation and a bar that shows how far it is. A step of the first case is a part of its film. In the
  others it is a film, with a link to the guide, and its name is a button that plays it. On a phone the tabs have short names,
  and only the present step is shown.
- **It plays by itself.** The next film follows, and after the last one the first. It is loaded while the
  end of the one before it plays, so nobody waits. A tab leads to the first film of its case at once.
- **It rests while nobody sees it**, and when somebody pauses it. For people who want no movement or save data
  it shows a picture until they press play. The same picture is there until the console is loaded.
- **A press on it hands the console over**, as it is at that moment. The films go on with play, a tab or a step,
  and begin anew: the window keeps nothing.
- **It can be as large as the window of the browser**, with a line above it that leads back. The way back of
  the browser does the same. On a phone the console always opens like this when somebody takes over, because a
  page that scrolls inside a page that scrolls cannot be used with a finger.
- The console is never drawn larger than it is. In a window that is less than 1200 pixels wide it is drawn
  smaller, so that it has the room of a computer.
- The window follows the theme and the language of the page.

## What can be done in it

Every page of the console opens and has something on it. What a film shows really happens, also for a visitor: a new
task runs, a message goes to its agent, a comment on a line is answered, work is merged and leaves
the column, a switch takes effect. Everything that changes on the board also changes in the Inbox
and in the numbers of the sidebar, because all of it is read from one state.

Anything else that would change something is refused with one sentence: "The demo cannot do this.
Install Wallfacer to try it." The console shows it where it shows every refusal.

An agent takes 10 to 20 seconds for a task. Its steps come one by one, as they do for real, so that
there is something to watch and nobody waits.

## The stand-in

It is TypeScript in `frontend/demo/`, uses the types of the API (`frontend/src/api/types.gen.ts`)
and is built with the console by a configuration of its own (`frontend/vite.demo.config.ts`), into
`site/dist/demo/`. A type that changes in the server therefore breaks the build of the demo.

| File | What it does |
|---|---|
| `page.ts` | Puts the storage in place, chooses the language and loads the rest |
| `main.ts` | Puts the stand-in in place, then starts the console with a history in memory |
| `transport.ts`, `storage.ts`, `media.ts`, `policy.ts` | Replace `fetch`, `WebSocket`, `localStorage` and the addresses of pictures, and forbid the network |
| `server.ts`, `streams.ts` | Answer a request or a stream: from the state, else from the recording, else with a refusal |
| `routes/` | The addresses that read or change the state |
| `answers.ts`, `clock.ts`, `recording/` | The recording, and its times |
| `world.ts` | The state: tasks, conversations, switches, pull requests. What changes it, tells the streams |
| `work.ts`, `talk.ts`, `shippingState.ts` | What becomes of a task, of a chat, and of what is merged |
| `agent.ts`, `stories/` | What an agent says and does for a task, with its pauses |
| `computer.ts` | Who is signed in, and which accounts are connected |
| `film/` | The films, and how they find, press and write |
| `shell.ts`, `exampleApp.ts` | The terminal, and the app of the example for the preview |
| `wayIn.ts` | What the page around the window and the demo say to each other: which part begins and how long it takes, that a film is over, that it waits or ends, and the theme |

The console gets one change: `main.ts` exports `start(history)`, and `page.ts`, which its own page
loads, calls it with `createWebHistory()`. The demo calls it with a history in memory. Nothing else
in `frontend/src` knows of the demo.

An agent of the demo has its work written down for the tasks of the demo data and for the task of
the first film. For a text of the visitor it goes through the same steps and says that no model
is behind the demo.

**The answers are recorded, not written.** `make demo-answers` starts the server on the data of the
pictures (`frontend/scripts/ui-shots/demo.sh`), opens every page, and writes down what the console
asked and got, in a file for each part of the console. `regen.sh` calls it too, so the demo shows the
same project as the guide. The times of the day are stored as distances to the moment of the
recording, and those of other days as so many days before or after it, at the same time on the
clock: a meeting at ten is at ten for everybody. They are counted from now when the demo opens.

**Three makers are at work.** The recording is of a server without a sign-in, because it is made without the network. The demo adds
what a person would have (`computer.ts`): Changkun Ou is signed in, Latere is connected beside Claude and OpenAI, and five tasks may
run at a time. A task of each account runs when the console opens (`stories/atWork.ts`), so that the sidebar and the board show
that agents of several makers work side by side.

**The recording has nothing of the computer that made it.** The workspace is **Latere** with one
repository, `/home/me/agentlog`. A test fails when a file has the name of the user or the computer, a home or
temporary folder, or a key.

**The person has an address, and no file has it.** The address stands in two parts in the source and
in what is built, so a program that collects addresses finds none. A test looks for it.

**No request leaves the window.** The key is empty, addresses of the API never reach the network,
and pictures that the console names by address are part of the recording. Links to other websites
open in a tab of their own, as in the console. The pull requests and issues of the example do not
exist, so their links lead to the list of these at the repository of Wallfacer, and an address of
which there is no such page says that it is made up (`outside.ts`).

## Size

| When | At most, compressed |
|---|---|
| The start page with its picture | 400 KB |
| Until the first film begins | 1.2 MB |

The whiteboard's fonts (17 MB) are not part of it: the drawing of the example is a picture, and its tools say that
they need the program. The terminal knows a few commands, and the preview has the app of the example in one file.
The other pages of the console are loaded once the film has begun.

## The page around it

- `site/src/client/demo.ts` puts the frame into the window. The words are in `site/src/text.ts`.
- The title and what Wallfacer is stand beside each other, so that the window begins on the first
  screen.
- The corners are those of the console, and only the window has a shadow. Every block but the window has the same
  right edge.
- A sentence stands on the page only when the window does not show the same.

## Tests

- The build of the demo checks its types against those of the API.
- A test in a browser opens every page of the console in the demo, light, dark and as wide as a phone, and
  uses it as a visitor does. It fails when the console asks for something that nobody recorded, when a request
  leaves the window, or when an error is shown.
- It plays every film in both languages, in a wide window and in that of a phone, and fails when a film misses a
  control, does not end, or has other parts than the page describes.
- It measures what the browser loads until a film begins. `site/test` holds the size of the start page.
- On the start page, in both languages, it opens a case and a step, lets a film end and the next one follow, pauses, changes the theme,
  takes the console over, makes the window large and goes back. It also measures the corners and the right edges.

## Steps

1. The recording, the stand-in for reading, and every page of the console in the window. Built.
2. The state and the agent. Built.
3. The films and the start page around them. Built.

`make site-dev` shows the page before a release publishes it.
