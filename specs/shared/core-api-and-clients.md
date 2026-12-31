---
title: A Core, Its API, and More Than One Client
status: validated
depends_on:
  - specs/cloud/local-edge-and-server.md
  - specs/local/typed-answers.md
affects:
  - internal/core/
  - internal/handler/
  - internal/edge/
  - internal/server/
  - internal/apicontract/
  - internal/cli/
  - docs/internals/
effort: xlarge
created: 2026-12-31
updated: 2026-12-31
author: changkun
dispatched_task_id: null
---

# A Core, Its API, and More Than One Client

Wallfacer has one client, the console in a browser. A native app for the Mac is to come beside
it. Both need the same tasks, agents and settings, so what Wallfacer does is written once, below
the API, and a client only shows it and asks for it.

## The layers

```mermaid
flowchart TB
  subgraph clients["Clients"]
    console["Console<br/>Vue, in a browser"]
    mac["Mac app<br/>SwiftUI"]
  end
  subgraph computer["wallfacer run: on a person's computer"]
    api["API<br/>edge, handler, apicontract"]
    core["Core<br/>core, work, runner, store, agentsession, …"]
    system["System<br/>processes, terminal, notices, sleep"]
    api --> core --> system
    api --> system
  end
  subgraph shared["wallfacer web: where a team meets"]
    serverapi["API and rules of the server<br/>server, apicontract"]
    db[("Postgres")]
    serverapi --> db
  end
  latere["Latere<br/>sign-in, models"]
  console -->|"HTTP, streams"| api
  mac -->|"the same HTTP, streams"| api
  api -->|"with the sign-in of the computer"| serverapi
  api --> latere
  console -.->|"in a browser elsewhere"| serverapi
```

| Layer | Packages | Knows | Never |
|---|---|---|---|
| Core | `internal/core` and what it uses: `work`, `runner`, `store`, `agentsession`, `workspace`, `envconfig`, `spec`, … | tasks, chats, projects, automation, agents, settings, git | a request, a route, a page, or which program it is in |
| System | `internal/awake`, `internal/notice`, `internal/executor`, `internal/pkg/pty`, … | the operating system | tasks |
| API | `internal/handler`, `internal/apicontract`, `internal/failure`, `internal/reply` | how a request becomes a call of the core, and what is answered | decides something that the automation or another client needs too |
| Programs | `internal/edge` for a computer, `internal/server` for a team, put together by `internal/cli` | who asks, what is mounted, what the computer has | each other |
| Clients | `frontend/`, later the app | the contract | a rule of its own about what may be done |

An arrow goes down only. The core has two things that everybody else holds:

```go
// An App is everything that Wallfacer has and does on this computer: the workspaces, their
// boards, the agents, the settings and the connections of the person.
type App struct{ … }

// A Board is one open workspace with all that belongs to it alone: its tasks, its chats, its
// projects, its routines, and its automation.
type Board struct {
	*App
	…
}
```

The API wraps both, and its methods take a request:

```go
package handler

// A Board answers the requests about one open workspace.
type Board struct {
	*core.Board
	…
}

func (b *Board) CreateTask(w http.ResponseWriter, r *http.Request)
```

### What belongs where

- **The core has what happens without a request**, and what a second caller would have to do in the
  same way: a task is made by a person, by a routine, by the agent of a chat and by an issue, and
  there is one function for it.
- **The API reads and answers.** It decodes the body, asks who it is, calls the core once, and
  writes the answer or the refusal. The shape of an answer that only a screen needs is made there.
- **A refusal of the core is a `failure.Failure`**: a code, one sentence, and its kind, such as
  `failure.NotFound`. The API gives a kind its status. The core writes no answer.
- **Who asks comes as an `auth.Identity`** in the context, and is there also when nobody sent a
  request: work that a person has asked for and that is done later keeps the name of that person.

`TestParts` in `internal/cli` holds the directions: no package of the core imports the API, a
program or `net/http`'s server side, and no client has a route that is not in the contract.

## Where a route is answered

Every route is in one list, `apicontract`, and says where:

| `on` | Answered by | Is about |
|---|---|---|
| `computer` | `wallfacer run` | code, tasks, agents, chats, files, terminal, calendars, settings of this computer |
| `server` | `wallfacer web` | people, organizations, invitations, rules, boards that a team shares, what they spend |

No address is on both, apart from `/api/live`, which carries the streams of whichever program is
asked. A client therefore needs one description of the API, with one way to call it
and generated types, and the address of a route tells it whom to ask.

The console of a computer asks only the computer. What the server has of it, such as a team's
board, comes through the computer, which holds the one sign-in, keeps what it has read for the time
without a network, and hides what the person may not see.

## The app for the Mac

Not built yet. What follows is what the layers have to allow.

```
Wallfacer.app
  Contents/MacOS/Wallfacer            SwiftUI: windows, menus, notices, shortcuts
  Contents/Helpers/wallfacer          the program of today, the same version
        core + API of the computer    started as `wallfacer run -no-browser`
```

- **The app starts the program that it contains**, or uses the one that runs with the same folder
  already. `running/address` in the data folder says where that is, and the key is in
  `server-api-key`. A program of another version is not used: the app says which is older.
- **It speaks the contract.** Types and calls in Swift are generated from the same source as those
  of the console, next to `internal/apicontract/tstypes`.
- **It uses less than all of it.** The app has its own windows to choose a folder, its own
  notices, menu bar and shortcuts, so it leaves out `PickFolder`, the page of the console, the code
  for other devices and everything that is about a browser. The rest is the same: tasks, chats,
  streams, terminal, settings.
- **It reaches the server through the local API.** The person signs in once for the computer.
  What the app keeps for a person on every computer, and what it asks of Latere, goes the way of a
  team's board: the core has the sign-in and the last copy, and the API gives it to every client.
- **The browser goes on working beside it**, with the same tasks at the same moment, because both
  ask the same program.

## Steps

| # | Step | State |
|---|---|---|
| 1 | The contract has the routes of both programs, and each says where it is answered. | done |
| 2 | The core has no type of `net/http`'s server side at its border: `core.Host` and refusals. | done |
| 3 | `internal/core` has everything that works without a request: boards, automation, chats, projects, shipping, what is shared with a team. `internal/handler` is the API above it. | done |
| 4 | What only requests use so far and changes something moves down, one subject at a time. A subject is moved when the next change is made to it. | |
| 5 | Types and calls in Swift are generated from the contract. | with the app |

## Decisions

**The app is a client of a local process.**

| Way | What speaks for it | Why not |
|---|---|---|
| The core as a C library inside the app (`go build -buildmode=c-archive`) | One process, no port | Every function, stream and error needs a second border in C, written and kept beside the API. A fault or an update of the window ends the agents at work. The console and the `wallfacer` command could not use the same tasks at the same time, because one process has a data folder. |
| The core written again in Swift | Native throughout | Two implementations of what decides about code and credentials |
| The console in a window (WebKit) | Nothing to write | It is not a native app. It stays possible for single pages, such as a diff. |
| **The program inside the app, over the API** | One border, which exists, is typed and tested; agents go on while the window is closed | A second process, and a port on this computer that needs the key |

**HTTP on this computer stays the way to speak.** A socket in the file system would keep other
programs of the same person out as little as the key does, and the browser cannot open one.

**The app asks the server through the computer and not itself.** Two sign-ins on one computer would
end at different times, and the app would have to know which tasks a team may see. The way over the
local process costs one step on the same computer.

**The API keeps the name `internal/handler`.** The core leaves it instead, so that addresses,
tests and types of the API stay where they are.

**A rule of the core never asks who calls it.** A button that only one client has needs no switch
in the core, and what a client may not do is decided by the identity and the rules of the
organization.
