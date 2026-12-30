---
title: "Website: Try the Console on the Start Page"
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
updated: 2026-12-30
author: changkun
dispatched_task_id: null
---

# Website: Try the Console on the Start Page

## Problem

A film of the console shows what somebody else presses. It cannot say how it feels to give an agent
work and to get it back, and it is out of date with the next change of the console: each film has to
be recorded again, in a light and a dark version. Twenty of them were 12 MB and one long page.

## Decision

The start page has one window with the console itself. A visitor writes a task, watches an agent
work, comments on a line and merges. There is no server behind it: a stand-in inside the window
answers what the console asks.

| Way | What speaks for it | Why not |
|---|---|---|
| Films | Simple to show | Cannot be tried, and is recorded again after each change |
| The console drawn again in HTML for the page | Small and quick | A second console that shows what the first one had last month |
| A server of ours for each visitor | Everything works | Runs programs for strangers, costs money, and somebody has to watch over it |
| **The console with a stand-in for its server** | The same code as the product, no costs, works offline | The answers have to be recorded, and the work of the agents written |

```mermaid
flowchart LR
  subgraph site["changkun.de/tools/wallfacer"]
    page["start page<br/>picture and stories"] -->|"Try it"| frame
    subgraph frame["window (iframe)"]
      console["the console<br/>frontend/src"] -->|"fetch, WebSocket"| stand["stand-in<br/>frontend/demo"]
      stand --> world["the state of the demo"]
      story["what the agents do"] --> world
    end
  end
  real["the real server<br/>on the data of the pictures"] -->|"make demo-answers"| answers["recording"] --> world
```

## The window

- **A picture first.** The page loads a picture of the beginning of the first story, light or dark.
  The console itself is only loaded when somebody presses **Try it** or one of the stories, and then
  looks the same.
- **Stories above it.** Each one opens the page of the console on which it begins, and says
  what to do there:

  | Story | Begins on | What the visitor does |
  |---|---|---|
  | **Ask** | Chat | Sends a message that is already written. The agent proposes a task, and they start it. |
  | **Review** | A task that is ready | Comments on a line. The agent goes on from there, and they merge the result. |
  | **Automate** | Board | Turns on **Start** and **Merge**. The tasks of the backlog are done one after the other. |
  | **Release** | Shipping | Merges a pull request, and releases a version. |

- **Start again** puts everything back. So does a reload: the window keeps nothing. Each beginning
  is a new frame, and the one before it stays until the new one can be used.
- **Full window** gives the console the whole window of the browser, with a line above it that says
  what to do and leads back. The way back of the browser does the same, and what was begun stays. On
  a phone the console always opens like this, because a page that scrolls inside a page that scrolls
  cannot be used with a finger.
- The window follows the theme of the page. The console has its own switch for it as well.

## What can be done in it

Every page of the console opens and has something on it. What a story needs really happens: a new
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
| `wayIn.ts` | What the page around the window and the demo say to each other: that it can be used, and the theme |

The console gets one change: `main.ts` exports `start(history)`, and `page.ts`, which its own page
loads, calls it with `createWebHistory()`. The demo calls it with a history in memory. Nothing else
in `frontend/src` knows of the demo.

An agent of the demo has its work written down for the tasks of the demo data and for the task of
the story **Ask**. For a text of the visitor it goes through the same steps and says that no model
is behind the demo.

**The answers are recorded, not written.** `make demo-answers` starts the server on the data of the
pictures (`frontend/scripts/ui-shots/demo.sh`), opens every page, and writes down what the console
asked and got, in a file for each part of the console. `regen.sh` calls it too, so the demo shows the
same project as the guide. The times of the day are stored as distances to the moment of the
recording, and those of other days as so many days before or after it, at the same time on the
clock: a meeting at ten is at ten for everybody. They are counted from now when the demo opens.

**The recording has nothing of the computer that made it.** The workspace is **Latere** with one
repository, `/home/mara/tally`. A test fails when a file has the name of the user or the computer, a home or
temporary folder, or a key.

**No request leaves the window.** The key is empty, addresses of the API never reach the network,
and pictures that the console names by address are part of the recording. Links to other websites
open in a tab of their own, as in the console.

## Size

| When | At most, compressed |
|---|---|
| The start page with its picture | 400 KB |
| Until the first story can be used | 1.2 MB |

The whiteboard's fonts (17 MB) and the terminal are not part of it. Their pages say that they need
the program, with a link to the guide. The preview of a task says in words where its app runs, and
shows none. The other pages of the console are loaded once the story can be used.

## The page around it

- `site/src/client/demo.ts` puts the frame into the window. The words are in `site/src/text.ts`.
- The page has no films. Its list of what is in the console has a name, a sentence and a link to the
  guide for each part, and a name with an arrow opens that part in the window.
- The title and what Wallfacer is stand beside each other, so that the window begins on the first
  screen.
- The corners are those of the console, and only the window has a shadow. Every block has the same
  right edge.
- A sentence stands on the page only when the window does not show the same.

## Tests

- The build of the demo checks its types against those of the API.
- A test in a browser opens every page of the console in the demo and plays each story to its end,
  light, dark and as wide as a phone. It fails when the console asks for something that nobody
  recorded, when a request leaves the window, or when an error is shown.
- The same test measures what the browser loads until a story can be used. `site/test` holds the
  size of the start page.
- The same test starts the demo on the start page in both languages, changes the theme, starts
  again, makes the window large and goes back. It also measures the corners and the right edges.

## Steps

1. The recording, the stand-in for reading, and every page of the console in the window. Built.
2. The state, the agent and the four stories. Built.
3. The start page around it. Built.
4. The films go. Built.

`make site-dev` shows the page before a release publishes it.
