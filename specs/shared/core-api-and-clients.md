---
title: A Core, Its API, and More Than One Client
status: validated
depends_on:
  - specs/cloud/local-edge-and-server.md
  - specs/local/typed-answers.md
affects:
  - internal/core/
  - internal/handler/
  - internal/screen/
  - internal/edge/
  - internal/server/
  - internal/apicontract/
  - internal/cli/
  - frontend/src/
  - docs/internals/
effort: xlarge
created: 2026-12-31
updated: 2027-01-01
author: changkun
dispatched_task_id: null
---

# A Core, Its API, and More Than One Client

Wallfacer is a program with a console in the browser. Native apps are to come: for the Mac first,
where the app takes the place of `wallfacer run`, then for the iPhone, and later for Windows, Linux
and Android. Each has to feel like the best apps of its system, so each draws with what its system
has for that. All need the same tasks, agents and settings, so what Wallfacer does, and what it has
to say about it, is written once in Go. Above it stands only what shows it.

## The layers

```mermaid
flowchart TB
  subgraph apps["Native apps, later"]
    apple["Mac, iPhone<br/>Swift"]
    others["Windows, Linux, Android<br/>each in its own way"]
  end
  subgraph run["wallfacer run: today, and where there is no app"]
    console["Console<br/>Vue, in a browser"]
  end
  subgraph go["In Go, the same for all"]
    api["API of a computer<br/>edge, handler, apicontract"]
    screen["What a screen says<br/>screen"]
    core["Core<br/>core, work, runner, store, agentsession, …"]
    system["System<br/>processes, terminal, notices, sleep"]
    files[("Files<br/>~/.latere, the repositories")]
    api --> screen --> core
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
  apple --> api
  others --> api
  console --> api
  api -->|"with the sign-in of the computer"| serverapi
  api --> latere
```

| Layer | Packages | Knows | Never |
|---|---|---|---|
| Core | `internal/core` and what it uses: `work`, `runner`, `store`, `agentsession`, `workspace`, `envconfig`, `spec`, … | tasks, chats, projects, automation, agents, settings, git | a request, a route, a page, or which program it is in |
| System | `internal/awake`, `internal/notice`, `internal/executor`, `internal/pkg/pty`, … | the operating system | tasks |
| Screens, to be built | `internal/screen` | what there is to say about a task, a chat or a project, and what a person can do with it now | a layout, a color, a platform, a request |
| API | `internal/handler`, `internal/apicontract`, `internal/failure`, `internal/reply` | how a request becomes a call of the core, and what is answered | decides something that the automation or another client needs too |
| Programs | `internal/edge` for a computer, `internal/server` for a team. A command of `internal/cli` starts either, and the app starts the first | who asks, what is mounted, what the computer has | each other, or the command that started them |
| Clients | `frontend/`, later the apps | the contract, and how its platform looks and feels | a rule of its own about what may be done, or about what is said |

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

### What a screen says

A card of the board says why its task waits, what came of its checks and when it starts, and it
offers the one button that moves the task forward. An open task tells what has happened in which
order. None of this depends on a platform, so none of it is decided in a client. `internal/screen`
makes it from what the core has, and the API answers with it:

```go
// Package screen is what Wallfacer says about what it has, and what a person can do with it now.
// It knows no layout, no color and no platform.
package screen

// A Card is what a board or a list says about a task.
type Card struct {
	Task    uuid.UUID
	Name    string
	Column  Column   // in which it stands, such as Waiting
	Notes   []Note   // the one that matters most comes first
	Actions []Action // the one that moves the task forward comes first
}

// A Note is a few words: why a task waits, what came of its checks.
type Note struct {
	Text Text
	Tone Tone // neutral, good, warning or bad
	More Text // all of it, for whoever points at the note
}

// An Action is something that a person can do now.
type Action struct {
	ID   ActionID  // such as start or merge. A client has a symbol and a shortcut for each
	Name Text      // one or two words
	Asks *Question // what the person is asked before it is done
}

// A Text is a sentence in English with its values. The client shows it in the language of the
// person, and writes numbers and times as its system does.
type Text struct {
	Say  string // "Starts {0}"
	As   string // which of two meanings, where the English has two
	With []any  // a text, a number or a time
}
```

| Decided in Go | Decided by a client |
|---|---|
| what is said and in which order, what matters most, what a person can do now, what they are asked first | where it stands, its symbol, color and motion |
| in which column, group or section something is | which of them are open, how wide they are, what is selected |
| what an action does, and what it refuses | that a press is seen at once, and is taken back when the action is refused |
| all sentences about tasks, agents, checks and errors | its menus, and the words that only its platform has |
| what the steps of an agent mean | how a step looks, how the list scrolls |

A card comes in the stream of its workspace, and again whenever something about it changes. One
that changes with the time, such as a start that was missed, is sent when that moment comes. A
client never works out a sentence or a button from the fields of a task.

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

## The apps

None is built yet. What follows is what they are held to, and what the layers have to allow.

### What native means

- **Everything is what the system has for it**: windows, menus, lists, text fields, context menus,
  drag and drop, sheets. So input methods such as Pinyin, spelling, dictation, the keyboard and a
  screen reader work as in the apps of the system.
- **An app opens with what it knew last** and shows that before the Go part has answered. A press
  is seen with the next frame, whether or not an answer is there.
- **It follows the system**: light and dark, the accent color, the size of text, less motion.
- **What a person reads and writes is no web page.** That holds for chats, diffs, code, notes,
  specs and the terminal. Three things stay web content inside a native window: the whiteboard,
  whose file is that of Excalidraw, a diagram that is written in Mermaid, and a page that an agent
  has made, which is a web page.

Each app is measured against this on a real device before people get it: the time until it shows
something, the frames while a long chat scrolls, and the time from a press to its effect.

### What each is made with

| App | Made with | Where the Go part is |
|---|---|---|
| Mac | SwiftUI, and AppKit for long lists and text | in the app |
| iPhone | SwiftUI, and UIKit for the same | on the computer that the phone is connected to |
| Windows | Decided with the app. Microsoft recommends WinUI 3 for new ones | in the app |
| Linux | Decided with the app. GTK 4 comes closest to a standard there | in the app |
| Android | Decided with the app | on the computer that the phone is connected to |
| Browser | Vue, as today | on the computer that opened the page, or that the device is connected to |

The Mac and the iPhone share types, calls, texts and the parts that are the same on both, such as a
card. Their windows and their ways through the app are their own. A phone is a client only: it runs
no agent and has no code.

The console stays, for a browser and for each system that has no app yet.

### The app for the Mac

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
  of the console, next to `internal/apicontract/tstypes`, and its texts from the same tables.
- **It uses less than all of it.** The app has its own windows to choose a folder, its own
  notices, menu bar and shortcuts, so it leaves out `PickFolder` and everything that is about a
  browser. The rest is the same: tasks, chats, streams, terminal, settings.
- **It reaches the server through the Go part.** The person signs in once for the computer. What
  the app keeps for a person on every computer, and what it asks of Latere, goes the way of a
  team's board: the core has the sign-in and the last copy, and the API gives it to the app.
- **It takes over what is there.** The folder with the tasks and settings is the same one, and
  only one program has it at a time (`internal/running`). An app that finds `wallfacer run` at work
  asks to end it.
- **It lets other devices in,** when the person wants that in the settings. Its Go part then serves
  the API to their phone, and the console to a browser, as `wallfacer run` does.

## A computer elsewhere

Tasks and agents are to be on the computer of a person or in the cloud, as the person likes. This
is a direction, and nothing of it is built.

**A computer in the cloud is the same Go part on a machine of its own, one for each person.** The
core reads and writes files: code, worktrees, chats, specs. It works there as it does at home, and
the agents of two people are apart because their machines are. The server of a team still runs no
agent. The other way, one core for many people on a database, would need most of the core to be
written again, and a way to keep their agents apart besides.

To be decided before it is built:

- **How a client reaches a computer.** Today it is asked at the address that the client has come
  from, which takes the same network or Tailscale. A server can pass it on, and then code and the
  output of agents go through the server, against the
  [data boundary](../cloud/data-boundary-enforcement.md), unless they are encrypted from end to end.
- **How a client shows more than one computer**, and names the one that it asks.
- **How a task moves** from one to another. For a [team](../cloud/local-edge-and-server/shared-board.md)
  the text, the messages and the branch go along, and the conversation with the agent does not.
- **What wakes a machine** that has stopped because nobody used it, when a routine is due.
- **Whose accounts** the agents use there.
- **Where the machine comes from.** The sandboxes of Cella keep their files over a stop. This has
  been read and not tried.

## Steps

| # | Step | State |
|---|---|---|
| 1 | The contract has the routes of both programs, and each says where it is answered. | done |
| 2 | The core has no type of `net/http`'s server side at its border: `core.Host` and refusals. | done |
| 3 | `internal/core` has everything that works without a request: boards, automation, chats, projects, shipping, what is shared with a team. `internal/handler` is the API above it. | done |
| 4 | What only requests use so far and changes something moves down, one subject at a time. A subject is moved when the next change is made to it. | |
| 5 | `internal/screen` says what the console works out by itself today, one subject at a time, and the console shows that and drops its own. First the card and the actions of a task (`task/actions.ts`, `task/notes.ts`, `board/facts.ts`), then the steps of an agent and the story of a task (`steps/`, `task/open/story.ts`), then projects, shipping, the schedule and the Inbox. | |
| 6 | Types, calls and texts in Swift are generated from the contract and the tables of texts. | with the app for the Mac |
| 7 | The app for the Mac, and after it the one for the iPhone. | |

## Decisions

**Each system gets an app of its own, made with what it has.**

| Way | What speaks for it | Why not |
|---|---|---|
| The console in a native window, on every system | One interface to write. Claude for the desktop is made like this | Text, menus, scrolling and motion are those of a browser, and come close to the system without reaching it |
| One toolkit that draws everywhere, such as Gio, Flutter or Compose | One interface, and no browser | Its controls are its own on most systems and not theirs |
| **An interface for each system** | The only way to what [native](#what-native-means) asks for | Up to five interfaces beside the console to write, test and keep alike |

The cost of the last one is why [what a screen says](#what-a-screen-says) is not theirs: every rule
that is left in a client is written and repaired up to six times. Ghostty is made in this way: one
[core for all systems](https://ghostty.org/docs/about), with an interface in Swift on the Mac and
in GTK on Linux. Its core is a library in the app, because a terminal may end with its window. An
agent at work may not, so the Go part is a process of its own, see below.

**Go says what and the client says how.** A server that also sends the layout would make every
client look the same, and would have to know the sizes and habits of each. One that sends only the
fields of a task leaves the rules to the clients.

**Texts are translated by the client, from one set of tables.** They are those of the console, and
the files that each system has for texts are made from them. If the Go part answered in the
language of the person, a stream that two clients read would exist once for each language, and a
client needs the tables for its own words anyway.

**The Go part is a process inside the app.**

| Way | What speaks for it | Why not |
|---|---|---|
| The Go part as a C library in the process of the app (`go build -buildmode=c-archive`) | One process and no connection between them. The API can stay the border, called without a network. | Needs cgo, which the repository builds without. A fault of the window ends the agents at work, and a fault of the Go part ends the window. |
| The core written again in Swift | Native throughout | Two implementations of what decides about code and credentials |
| **A process of its own, started and ended by the app** | The border exists, is typed and tested. After a fault of one, the other goes on: the app starts the Go part again, and one that is opened again finds its agents at work. | Two processes, and a connection between them that others must not use |

**How the two speak is decided with the app for the Mac.** `wallfacer run` needs a port, because a
browser can open nothing else. The app does not, and a socket in its own folder keeps out the
network and every page in a browser. `edge` listens in one place (`listen`). What needs the port
there is the return of a sign-in to the browser, the previews, the settings for other devices, and
the check of the page that a request comes from.

**An app asks the server through a computer and not itself.** Two sign-ins on one computer would
end at different times, and the app would have to know which tasks a team may see. The way over the
Go part costs one step on the same computer. A phone goes the same way over the computer that it is
connected to.

**The API keeps the name `internal/handler`.** The core leaves it instead, so that addresses,
tests and types of the API stay where they are.

**A rule of the core never asks who calls it.** A button that only one client has needs no switch
in the core, and what a client may not do is decided by the identity and the rules of the
organization.
