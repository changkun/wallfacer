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

Wallfacer is a program with a console in the browser. A native app for the Mac is to come, and on
a Mac it takes the place of `wallfacer run`: a person opens the app, and there is no command to
type, no address and no browser. Both need the same tasks, agents and settings, so what Wallfacer
does is written once, below the API, and what shows it stands above.

## The layers

```mermaid
flowchart TB
  subgraph mac["The app on a Mac, later"]
    swift["Windows, menus, notices<br/>SwiftUI"]
  end
  subgraph run["wallfacer run: today, and on Windows and Linux"]
    console["Console<br/>Vue, in a browser"]
  end
  subgraph go["In Go, the same for both"]
    api["API of a computer<br/>edge, handler, apicontract"]
    core["Core<br/>core, work, runner, store, agentsession, …"]
    system["System<br/>processes, terminal, notices, sleep"]
    files[("Files<br/>~/.latere, the repositories")]
    api --> core --> system
    core --> files
    api --> system
  end
  subgraph shared["wallfacer web: where a team meets"]
    page["Pages of the server<br/>Vue, in a browser"]
    serverapi["API and rules of the server<br/>server, apicontract"]
    db[("Postgres")]
    page --> serverapi --> db
  end
  latere["Latere<br/>sign-in, models"]
  swift --> api
  console --> api
  api -->|"with the sign-in of the computer"| serverapi
  api --> latere
```

| Layer | Packages | Knows | Never |
|---|---|---|---|
| Core | `internal/core` and what it uses: `work`, `runner`, `store`, `agentsession`, `workspace`, `envconfig`, `spec`, … | tasks, chats, projects, automation, agents, settings, git | a request, a route, a page, or which program it is in |
| System | `internal/awake`, `internal/notice`, `internal/executor`, `internal/pkg/pty`, … | the operating system | tasks |
| API | `internal/handler`, `internal/apicontract`, `internal/failure`, `internal/reply` | how a request becomes a call of the core, and what is answered | decides something that the automation or another client needs too |
| Programs | `internal/edge` for a computer, `internal/server` for a team. A command of `internal/cli` starts either, and the app starts the first | who asks, what is mounted, what the computer has | each other, or the command that started them |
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

### Where it is kept

- **A computer has files and no database**, with the app as with `wallfacer run`: tasks, chats and
  settings in `~/.latere`, code and specs in the repositories. The core reads and writes
  them. A client asks the API and opens none of them itself.
- **The server has a database**, because many people change the same there. It runs no agent and
  has no code, so it needs no `internal/core`. What it has to decide in the same way as a computer
  is in packages that both use: `teamboard`, `rules`, `joining`, `coordinator`.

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
| `computer` | the app or `wallfacer run` | code, tasks, agents, chats, files, terminal, calendars, settings of this computer |
| `server` | `wallfacer web` | people, organizations, invitations, rules, boards that a team shares, what they spend |

No address is on both, apart from `/api/live`, which carries the streams of whichever program is
asked. A client therefore needs one description of the API, with one way to call it
and generated types, and the address of a route tells it whom to ask.

What runs on a computer asks only the computer. What the server has of it, such as a team's
board, comes through the computer, which holds the one sign-in, keeps what it has read for the time
without a network, and hides what the person may not see.

## The app for the Mac

Not built yet. What follows is what the layers have to allow.

```
Wallfacer.app
  Contents/MacOS/Wallfacer          SwiftUI: windows, menus, notices, shortcuts
  Contents/Helpers/…                the Go part: API of the computer, core, system
```

- **The app is all that a person has.** It starts the Go part when it opens and ends it when it
  quits, and nobody sees that it is a process of its own. Closing a window ends nothing: the app
  stays in the Dock and the agents go on.
- **The Go part is `edge.Start`,** which `wallfacer run` calls too. The command only reads its
  flags and opens a browser. Without a build of the console it serves the API alone
  (`TestStart_WithoutAConsole`).
- **It speaks the contract.** Types and calls in Swift are generated from the same source as those
  of the console, next to `internal/apicontract/tstypes`.
- **It uses less than all of it.** The app has its own windows to choose a folder, its own
  notices, menu bar and shortcuts, so it leaves out `PickFolder` and everything that is about a
  browser. The rest is the same: tasks, chats, streams, terminal, settings.
- **It reaches the server through the Go part.** The person signs in once for the computer. What
  the app keeps for a person on every computer, and what it asks of Latere, goes the way of a
  team's board: the core has the sign-in and the last copy, and the API gives it to the app.
- **It takes over what is there.** The folder with the tasks and settings is the same one, and
  only one program has it at a time (`internal/running`). An app that finds `wallfacer run` at work
  asks to end it.
- **A phone goes on using the console.** A person who lets other devices in, in the settings, has
  the Go part serve the console to them, as `wallfacer run` does.

## Steps

| # | Step | State |
|---|---|---|
| 1 | The contract has the routes of both programs, and each says where it is answered. | done |
| 2 | The core has no type of `net/http`'s server side at its border: `core.Host` and refusals. | done |
| 3 | `internal/core` has everything that works without a request: boards, automation, chats, projects, shipping, what is shared with a team. `internal/handler` is the API above it. | done |
| 4 | What only requests use so far and changes something moves down, one subject at a time. A subject is moved when the next change is made to it. | |
| 5 | Types and calls in Swift are generated from the contract. | with the app |

## Decisions

**The Go part is a process inside the app.**

| Way | What speaks for it | Why not |
|---|---|---|
| The Go part as a C library in the process of the app (`go build -buildmode=c-archive`) | One process and no connection between them. The API can stay the border, called without a network. | Needs cgo, which the repository builds without. A fault of the window ends the agents at work, and a fault of the Go part ends the window. |
| The core written again in Swift | Native throughout | Two implementations of what decides about code and credentials |
| The console in a window (WebKit) | Nothing to write | It is not a native app. It stays possible for single pages, such as a diff. |
| **A process of its own, started and ended by the app** | The border exists, is typed and tested. After a fault of one, the other goes on: the app starts the Go part again, and one that is opened again finds its agents at work. | Two processes, and a connection between them that others must not use |

**How the two speak is decided with the app.** `wallfacer run` needs a port, because a browser can
open nothing else. The app does not, and a socket in its own folder keeps out the network and every
page in a browser. `edge` listens in one place (`listen`). What needs the port there is the return
of a sign-in to the browser, the previews, the settings for other devices, and the check of the
page that a request comes from.

**The app asks the server through the computer and not itself.** Two sign-ins on one computer would
end at different times, and the app would have to know which tasks a team may see. The way over the
Go part costs one step on the same computer.

**The API keeps the name `internal/handler`.** The core leaves it instead, so that addresses,
tests and types of the API stay where they are.

**A rule of the core never asks who calls it.** A button that only one client has needs no switch
in the core, and what a client may not do is decided by the identity and the rules of the
organization.
