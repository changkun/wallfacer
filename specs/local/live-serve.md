---
title: "Preview: Run the App of a Task Before You Accept It"
status: complete
depends_on: []
affects:
  - internal/preview/
  - internal/workspace/
  - internal/runner/
  - internal/handler/
  - internal/edge/
  - internal/webserver/policy.go
  - internal/pkg/livelog/
  - internal/pkg/procgroup/
  - internal/apicontract/routes.go
  - frontend/src/preview/
  - frontend/src/task/open/
  - frontend/src/shell/
  - docs/guide/preview.md
effort: large
created: 2026-03-25
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Preview: Run the App of a Task Before You Accept It

A person reads the changes of a task, tests it, and cannot see it. To try it they look up
where the working copy is, install its packages, find a free port and start it in a
terminal. With three tasks waiting, they do that three times. So they accept work that
they have only read.

A **preview** starts the app from the working copy of a task and shows it in the open
task, beside the changes.

## What it stands on

| Assumption | If it does not hold |
|---|---|
| The console is opened on the computer that runs wallfacer | The page of the app is at `localhost` there. The preview says so and shows its output only |
| The app has a page | A program without one shows its output |
| The program takes a port, or says where it listens | Nothing answers, and the output says why |
| A person knows how their app is started, or a file of the repository says it | They type one line, once for each workspace |

Constraints that the design has to respect:

- **Several run at the same time**, of different tasks and of the person's own folder. So
  no port is fixed.
- **A working copy is fresh.** It has no installed packages and none of the files that git
  ignores, such as `.env`. This is what stops most first attempts.
- **The app needs secrets, and agents must not get them.** An agent works in the same
  folder, so no secret is written there.
- **A preview outlives a turn and must not outlive its copy.** The folder is deleted when
  the work lands. On Windows that fails while a program runs in it.
- **The code was written by an agent and read by nobody yet.** It runs with the rights of
  the person, as the tests of the task do already. A preview starts only by a press.

## Programs

How an app starts is a choice of the **workspace**, because an app can need several of its
repositories: a server from one and a page from another. It is a list of programs, with one
entry in most workspaces:

| Field | For example | |
|---|---|---|
| Name | `web` | Shown when there are several, and part of the variables below |
| Folder | `~/dev/website`, `frontend` | A folder of the workspace, and one below it |
| Start | `npm run dev` | Runs until it is stopped |
| Variables from | `.env.local` | Optional. A file in the **person's** folder |

What has to run before, such as `npm ci`, is a [hook](../shared/task-hooks.md#the-moments) of the working
copy and no field of a program, because the agent needs the packages as well. A preview runs
the hooks that its copy has not had, and none in the folder of the person, who has prepared
it and may be using it.

A program gets, over the variables of wallfacer's own environment without those named
`WALLFACER_…`:

- those of its file. They go to the process and are written nowhere, so neither the copy nor
  an agent has them, and no answer of the API has a value;
- `PORT`, a free port chosen for it. `{port}` in the command is replaced by it, for
  programs that take it as an argument. A start again keeps the port, so a tab that is open
  goes on;
- `API_PORT` and `API_URL` for each other program, here one named `api`;
- `BROWSER=none`, so that no development server opens a tab.

### Proposals

As for [shipping](../intent/shipping.md), wallfacer reads what the repository says
and proposes it. A person takes it with one press, or changes it first. It looks at the
folder, and one level below it where the folder itself names nothing. The first rule that
fits counts for each:

| Found | Hook of the copy | Start |
|---|---|---|
| `Procfile.dev`, `Procfile` | | One program for each line |
| `package.json` with `dev`, `start` or `serve` | The exact install of the package manager whose lock file is there | `npm run dev` and so on, with `--port {port}` for the servers that do not read `PORT` |
| `Makefile` with `dev`, `serve`, `run` or `start` | | `make dev` |
| `manage.py` | | `python3 manage.py runserver {port}` |
| `bin/rails` | `bundle install` | `bin/rails server -p {port}` |
| `index.html` | | `python3 -m http.server {port}` |

The console shows both together, and one press takes them.

An ignored `.env.local`, `.env.development` or `.env` beside it is proposed for the variables.

The installs are those that never change a lock file (`npm ci`, `--frozen-lockfile`),
because a changed lock file would become part of the task.

No agent looks for the command. A file says it in the common cases, and for the others one
typed line is quicker and surer than a run.

## Where the page is

The page is the first that answers of

1. the port that was given;
2. an address of this computer that the program prints. Many servers ignore `PORT`, take the
   next free one, and print it. Addresses of wallfacer itself and of other previews do not
   count.

An address answers when it takes a connection. The page is then asked for once, to learn
from its headers whether it allows to be shown inside another. Where it does not, the
console offers it in a tab of its own.

The browser shares cookies between all ports of `localhost`. Whoever signs in in one preview
is signed in, or signed out, in another of the same app. A name for each preview
(`task.localhost`) would separate them, but Safari does not resolve it.

## A preview

One preview for each task, and one for the folders of the workspace as they are, to compare
with. It has the state of each program:

`preparing` → `starting` → `running`, and `ended` with the code of its exit.

- **Start** starts all programs. **Start again** stops them and starts them on the same
  ports.
- **Stop** ends each program with everything that it started.
- It ends when the copy goes: the task landed, was cancelled, was deleted, or starts over.
  That comes first, and then the folder is deleted.
- It ends with wallfacer, and after eight hours, so that a forgotten one does not empty a
  battery for days.
- At most six run on a computer. The next one is refused with their names.
- A program that ends by itself stays in the list with its output, until it is started again
  or put away.
- The output is kept in memory, the last 256 KB of each program.

A development server sees changed files by itself. For the others the preview says when the
agent has finished a turn after the start, beside **Start again**.

## In the console

**Preview** is a tab of the open task, after Changes, while the task has a copy.

- **Nothing chosen yet**: the proposals, each as one sentence with its commands and **Start
  like this**, and **Something else** for the fields.
- **Chosen, not running**: what will run, and **Start**.
- **Running**: a line with the state, the address, *Reload*, *Phone* or *Full*, *Open in a
  tab*, *Start again*, *Stop*. Below it the page in a frame. With several programs, a choice
  between those that have one.
- **With the change / Without it** goes between the task and the folder of the person.
- **Output** opens above the page. It is open while there is no page, and when a program ended.
  **Tell the agent** puts its end into the field for the next message, where the person
  can change it. Nothing is sent by itself.

A card on the board whose preview runs has a mark that leads to it. The programs of a
workspace are in its settings too.

The frame has another origin than the console, so its scripts reach neither the console nor
its API. It may run scripts, send forms and open windows; it may not take the place of the
console. The policy of the console allows frames of `http://localhost:*` for it.

## API

| | |
|---|---|
| `PUT /api/workspaces/{id}` | `programs`, the whole list |
| `GET …/previews/proposals`, `GET …/hooks/proposals` | How the repositories say that they start, and what their copies need before |
| `POST …/previews/{of}` | Start, or start again. `{"prepare": true}` runs the hooks of the copy again. `of` is a task or `folder` |
| `DELETE …/previews/{of}` | Stop and put away |
| `GET …/previews/{of}/output?program=` | The output as text, and what follows |

The state is sent with the tasks: the event `previews` of `…/tasks/stream` has all previews
of the workspace, at the start and after each change. So no page asks again and again.

`internal/preview` owns the processes and their state. It knows folders and commands, and
nothing of tasks. The runner tells it before it deletes a copy.

A server for several people runs no code, so it has none of this.

## Left out

- **Services** such as a database. `docker compose up -d db` can be a hook of the copy.
  Wallfacer does not stop them.
- **Restarts when a file changes.** Development servers do that better.
- **A preview for others.** `localhost` is on one computer. The preview deployments of pull
  requests are on the [Shipping page](../intent/github.md).
- **Pointing at the page to comment.** It belongs to
  [comments on artifacts](../shared/comments-on-artifacts.md), which is on hold.

## Steps

1. The programs of a workspace and their processes, behind the API.
2. Proposals.
3. The tab, the settings, the mark on the card.
4. Guide, website, checks in a browser.

## Tests

With a real program, which is the test itself started again:

- It listens on the port that it was given; ignores it and prints another one; prints none;
  ends at once; ends later. Each state is seen through the API.
- Two tasks and the folder at the same time have three ports.
- *Stop* ends a program that a program started. The copy can be deleted afterwards, also on
  Windows.
- A task that lands while its preview runs has neither a preview nor a folder left.
- A start again has the same port, also when the program ends slowly.
- The variables of the file reach the program and stand in no answer and in no file of the
  copy.
- A page with `X-Frame-Options: DENY` is offered in a tab.
- Each proposal of the table, in a real folder.
- In the console: taking a proposal, the page in the frame, an end with its output, sending
  it to the agent, the six that run already.
