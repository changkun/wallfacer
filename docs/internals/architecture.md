# Architecture

This page gives the whole picture: what the program is, which parts it has, how a task goes through them, and what holds everywhere. Each part has a page of its own, listed in [Technical Internals](internals.md).

Wallfacer is one program written in Go. `wallfacer run` starts a server on the user's computer and opens a console in the browser, which is written in Vue and is inside the program. The user describes work as tasks. The server starts coding agents that do them, keeps what they did, and merges the result when the user accepts it.

## Three Decisions

**Agents are ordinary processes.** The server starts the agent programs that are installed on the computer, such as Claude Code, with the rights of the user. There is no container and no virtual machine. This needs no setup, and the agent finds the same tools and accounts as the user. It also means that nothing but the agent program itself keeps an agent from reading or changing other files.

**Each task has a working copy.** An agent works in a repository of its own that borrows the commits of the user's, on a branch that only this copy has. So tasks can run side by side without touching each other or the user's files. Their changes meet only when a task is committed, and conflicts are handled there.

**Files are the database.** Every task is a folder with JSON files, a spec is a Markdown file in the user's repository, and settings are in one `.env` file. A person can read and repair all of it, and `wallfacer backup` copies the files into one, see [Backups](data-and-storage.md#backups). The server keeps the tasks of open workspaces in memory and writes each change to disk before anybody sees it. Only the server for shared comments on specs uses a database, see [Data and Storage](data-and-storage.md).

## The Words of the User and of the Code

[Concepts](../guide/concepts.md) explains the words of the guide. The code has other names for some of them:

| In the guide | In the code and the API |
|---|---|
| workflow | flow: `internal/flow`, `/api/flows`, the task field `flow_id`. In the record of a workspace and in requests about it, it is `workflow` |
| agent | role: `agents.Role`; `/api/agents`. In `…/agent`, without the s, it is the chat |
| chat | agent session: `internal/agentsession`, `…/agent` below the [address of the workspace](api-and-transport.md#the-address-of-a-workspace) |
| model, account | `harness.Choice`, `harness.Account`. The program that runs a model is a harness, or `sandbox` in the fields of tasks |
| workspace | workspace, and group in the names of `internal/workspace`, such as `LoadGroups` |
| open workspace | `Board` in `internal/core`; the one in `internal/handler` answers the requests about it |
| working copy | worktree |
| summary of a run | oversight |
| review | `internal/review`, a kind of [hook](hooks.md#how-a-review-runs); `internal/adversarial` for the debate |
| Start, the switch | `autoimplement`; the watcher is the auto-promoter |
| budget | `store.Budget`, the field `budget`. The budget for retries (`AutoRetryBudget`) is something else |

The word "container" is in names that files, clients and dashboards depend on: the failure category `container_crash`, the span `container_run`, the fields `active_containers`, `container_circuit` and `running_containers`, the prompt variable `{{.ContainerPath}}`, the metric `wallfacer_running_containers`, and the variables that begin with `WALLFACER_CONTAINER_CB_`. All of them are about processes of agents.

## The Parts

```mermaid
flowchart TB
    Console["Console<br/>frontend/src"]
    subgraph Server["wallfacer run"]
        Edge["edge<br/>puts the server together,<br/>sign-in, terminal, windows"]
        Handler["handler<br/>the API"]
        Core["core<br/>boards and automation"]
        Work["work<br/>changes of tasks"]
        Session["agentsession<br/>the chat"]
        Spec["spec<br/>spec files"]
        Runner["runner<br/>runs and commits tasks"]
        Place["place<br/>what git knows, what a task<br/>has changed, and its agents"]
        Workspace["workspace<br/>which stores are open"]
        Store["store<br/>tasks of one workspace"]
        Executor["executor, harness<br/>start agents, read their output"]
    end
    Agents["Agent programs"]
    Repos["The user's repositories<br/>and working copies"]
    Data["~/.latere"]

    Console -->|"HTTP, event streams"| Edge
    Edge --> Handler
    Edge --> Core
    Handler --> Core
    Core --> Work
    Work --> Store
    Work --> Runner
    Core --> Runner
    Core --> Place
    Runner --> Place
    Core --> Session
    Session --> Place
    Core --> Spec
    Core --> Workspace
    Runner --> Workspace
    Workspace --> Store
    Place --> Executor
    Executor --> Agents
    Agents --> Repos
    Runner --> Repos
    Place --> Repos
    Spec --> Repos
    Store --> Data
    Store -.->|"tells of changes"| Core
```

An arrow means that one part uses another. Six directions are worth knowing:

- `store` starts no agent and knows nothing of git or HTTP. It checks which state may follow which, writes, and tells its subscribers.
- `work` changes tasks for whoever wants it: it makes them, starts them, tells their agents something, and has the work reviewed, brought up to date, accepted or given up. It knows no HTTP and no sentence for a person, and never asks git.
- `runner` works on tasks that `work` has started, and changes them when an agent ends. When a task is started is decided in `core`, for a person or by a watcher of the [automation](automation.md).
- `core` has everything that works without a request. An `App` is what all workspaces share, a `Board` is one open workspace. It imports neither `handler` nor a program, and no server side of HTTP. `handler` reads a request, asks the core and writes the answer, which can also be the [refusal](api-and-transport.md#refusals) of the core. `TestParts` in `internal/cli` checks both.
- Neither `core` nor `handler` runs git or a program, and neither do chats (`agentsession`) and specs (`spec`, `specplace`) for what they commit and read, or `shipping`, `release` and `record` for how far work has come. They ask a [place](#the-border-to-the-code), which also opens the files in the folders of a person for them.
- `edge` puts the parts together. `Start` in `internal/edge/startup.go` shows how they are connected, in the order of the start.

Every package says at its top what it is for: `go doc ./internal/runner` prints it. What other projects of latere.ai use as well, such as git commands, sign-in and the hub that passes changes on, is in the module `latere.ai/x/pkg`. Small helpers of this project alone are in `internal/pkg`.

Beside this server, the same program contains one for several people, who sign in there and share comments over it (`wallfacer web`, in `internal/server`), and small commands that check the setup, create spec files and sign in. [Two parts and a core](auth-and-identity.md#two-parts-and-a-core) says what each may use and what the core knows of them.

### The Border to the Code

`internal/place` is the border between what Wallfacer decides and where the code is. A `place.Place` answers for a folder as git knows it (`Repository`), for the files in it (`Files`) and for the work of a task (`Work`), makes the working copies that tasks have of folders (`Copies`), keeps the folder beside them in which tasks and agents hand each other files (`Beside`), has agents work there (`Ask`), and runs the commands of hooks (`Check`), the programs of an app (`Serve`) and a command whose output is read (`Print`). `internal/place/computer` is this computer, and the only place so far. `edge` makes one for the whole server, because it counts the agents that work at the same time and has the folder of all working copies (`computer.With`). It gives it to the runner and to the list of workspaces (`workspace.Config`), where `core`, the chats and the specs find it. Later [the same core works on a server](../../specs/shared/places.md), where the code is on another machine.

| Asked through the border | Still beside it |
|---|---|
| The branches and the remote of a folder, who changed a line last, and [bringing a branch and that of the remote together](git-worktrees.md#syncing-a-branch) | Writing the long texts of a prompt into a folder of their own, in `material` |
| What a task has changed and committed, where that begins, the branch that it goes onto, whether its files are there, are put away or have landed, and what would be lost with them | |
| Which working copies are lost or in conflict, and how far they are behind | |
| Each step of a [landing](git-worktrees.md#commit-pipeline): committing, finding the base, putting the work onto it, publishing it and moving the branch of the person. Syncing a working copy and merging a part use the same steps | |
| Making a working copy, repairing it, putting its files away and removing it ([Creating a Working Copy](git-worktrees.md#creating-a-working-copy)) | |
| The files of a working copy as they were at a moment, what differs since, and putting them back | |
| Switching a branch, committing a file that was saved in the explorer, and pushing a branch | |
| The versions of specs: what a chat has written, its commit and its undo, the archive, and the log of a folder (`Versions`) | |
| What the commits of a [pull request](shipping.md) change, and what an agent without tools [asks to see](automation.md) of a commit (`Committed`) | |
| The history that [Shipping](shipping.md) shows: where a commit has got to, who wrote lines, and what the newest commits have changed (`Past`) | |
| The tags and what came with each, and making a release with a tag or a command (`Releases`) | |
| Which repository at a host a folder belongs to (`Address`), and the keys that it has there for [boards of a team](team-boards.md#who-may-see-a-board) and for [comments](auth-and-identity.md#the-key-for-comments) (`Keys`) | |
| Starting an agent, for a task, a chat or anything else, and following what it does ([Starting one](agents.md#starting-one)) | |
| Running the command of a hook, and reading the hooks that a repository brings ([Hooks](hooks.md#how-a-command-runs)) | |
| Running the programs of a [preview](preview.md) and finding free ports for them, and the command that prints the [faults of production](shipping.md#what-comes-back-from-production) | |
| The files of a folder (`Files`): what the explorer shows, saves, renames and deletes, the lines under comments, the files that a prompt can name, and the texts of specs | |
| The [folder of a task](task-lifecycle.md#the-folder-of-a-task) beside its working copies (`TaskFolder`): what its agents are given to read, and what they write for others | |

Where the work of a task begins is answered in one file, `internal/place/computer/begins.go`. `TestParts` fails when a package above the border runs git, starts an agent or runs a command line itself. It also fails when `core`, `handler`, `spec` or `specplace` opens a file itself, apart from three sources that the test names with a reason each.

## A Task From the First Click to the Merge

1. **Create.** The console sends `POST …/tasks` to the board of its workspace. The store writes the task in state `backlog`, from which it starts at once if the request says so, and tells its subscribers, one of which is the stream that keeps the board up to date. A small agent finds a title meanwhile.
2. **Start.** The user moves the card, or the automation does when there is room. Both go through `Work.Start`: the state changes to `in_progress`, and `Runner.RunBackground` starts a goroutine for the run.
3. **Prepare.** The runner makes a working copy of each folder of the workspace, on the branch `task/` with the first eight letters of the task's id. The [hooks](hooks.md#before-an-agent-works) for this moment install what the project needs.
4. **Work.** The runner starts the agent in the working copy, follows its output, and stores it with the tokens and commits. Each start is a turn. An agent that was cut off gets another one.
5. **Wait.** When the agent has an answer, the task is `waiting`. A small agent writes a summary. The user reads the changes, answers the agent, or has the work reviewed.
6. **Commit.** When the user or the automation accepts the work, the state is `committing`. The task stands in a line, and when it is its turn the runner commits, puts the work onto the newest commits, runs the [hooks](hooks.md#before-work-lands) that must pass, pushes it if the workspace says so, and moves the user's branch. A conflict goes back to the agent.
7. **Done.** The working copy is removed and the state is `done`. If the task came from a spec, the spec moves on, usually to a comparison of the spec with the changes.

Steps 2 to 5 are on [Task Lifecycle](task-lifecycle.md), step 6 is on [Working Copies and Git](git-worktrees.md#commit-pipeline), and what happens to the spec is on [Plan Mode](plan-mode.md#when-the-task-is-done).

## What Holds Everywhere

- **Several workspaces are open at once, and none is the current one.** Each has a `Board` with its tasks, chats, switches and watchers, and the address of a request says which one it is about. What works for one workspace is a method of `core.Board`, and what works for a task takes the workspace of the task. [Open Workspaces](workspaces-and-config.md#open-workspaces) says how long one stays open.
- **A state changes only through the store**, which refuses a change that its table does not allow. A run that was overtaken, for example by a cancel, notices it there.
- **People and the automation change a task through the same methods**, those of `internal/work`. It asks for room, looks at the task and changes it while nobody else does, writes the history, and tells the board of each change (`Board.moved`), which puts chats about the task away and drops what it knew of its files. Only the runner changes tasks beside it, when an agent ends or work lands.
- **What was found out about a task holds only for that task as it was.** Whoever asks git first hands in the task as they have read it, and `work` refuses with `ErrChanged` when it is another one by now.
- **What a person sees is on disk.** After a crash the next start reads it and settles every task that was in the middle of something, see [Crash Recovery](task-lifecycle.md#crash-recovery).
- **The store tells of every change of a task**, and whoever needs to know subscribes. Watchers also look at fixed intervals, in case a change was missed.
- **An answer to a failed request** has a stable code, one sentence for the person, and the cause for a developer. `internal/failure` writes it. [Refusals](api-and-transport.md#refusals) shows the form.

### What Runs at the Same Time

There is no pool of workers. Each run of a task, each title and each summary is a goroutine that the runner counts, so that a shutdown can wait for them. Each watcher of the automation is one goroutine for as long as its workspace is open. These locks keep them apart:

| Lock | What only one may do at a time |
|---|---|
| `Store.mu` | change the tasks of a workspace; many may read |
| the lock in `work.Server`, one for all workspaces | look whether a task can be changed and change it, so that two decisions together cannot pass the limit of parallel tasks. Nobody outside `internal/work` sees it |
| `Runner.copies`, one for each task | create, repair, put away or remove its working copies |
| `Runner.line`, by repository | land work; other work on a branch takes its turn with `HoldRepository` |
| `Runner.summaries`, one for each task | write the summary of that task |

Never wait for git or an agent while holding `Store.mu` or the lock of `work`: every board would stand still for as long. What is held under the lock of `work` is a few writes to the store, less than a millisecond on a local disk. The conditions and `Moved` that `core` hands in are called under it, so they ask neither git nor the network, and call no method of `work`.

What happens when the server stops is in [Graceful Shutdown](api-and-transport.md#graceful-shutdown).

## The Console

`frontend/src` has one folder for each screen or feature: `board`, `task`, `chat`, `plan`, `files`, `routines`, `analytics`, `settings` and more. Each holds its components, functions and tests. Under them are three folders that know no feature, which a test checks:

- `api` talks to the server. The types of the answers are written from the Go code into `types.gen.ts`, and which route gives which into `routes.gen.ts`; `types.ts` passes the types on, some under a shorter name.
- `lib` has functions without a screen, such as the formats of numbers and the words for states.
- `ui` has the parts that all screens are built from: dialogs, menus, how something loads (`useResource`), and how something is sent (`useAction`).

`stores` holds what several screens need from the server, such as the tasks and the workspace that this tab shows. `shell` is the frame around the pages, `steps` shows what an agent did, and `models` has the field in which a model is chosen. `router.ts` lists the pages. The build makes one `index.html` of it all, and the server hands that out, at every address that is no file. It writes its version into the page, and its key for a caller who may have it (`internal/webserver`, `internal/edge/console_page.go`).

A server on which people meet has a console of its own in `server`: the sign-in, the account, and the members and invitations of organizations. The page says which one it is for (`server: true` in its configuration), and `main.ts` loads that one only. `edge.ts` is the way into the console of a computer, `server/index.ts` into the other.

The board does not ask again and again for tasks. `shell/useLiveTasks.ts` opens one stream, which sends all tasks once and every change after that.

## Seeing What Happens

- **The log** goes to standard output. `internal/logger` has one logger for each part, so each line names where it comes from. `-log-format json` writes it for programs. Of the requests only those to the API that fail are in it; `-log-level debug` adds the others.
- **The events of a task** say everything that happened to it, and can be read in the console or with `GET …/tasks/{id}/events`.
- **The files of a task** hold the raw output of each turn, see [Where the Files Are](data-and-storage.md#where-the-files-are).
- **Metrics** are at `/metrics`, see [Metrics](api-and-transport.md#metrics).

## Where to Start

| To change | Begin at |
|---|---|
| what the program does, for a person or by itself | `internal/core`: a method of `Board` for one workspace, of `App` for all of them |
| a route | the list in `internal/apicontract` and the table in `internal/edge/endpoints.go`, or in `internal/server` for one of `wallfacer web`, then `make api-contract` |
| a field of a task | `internal/store/models.go`, then `go generate ./internal/store/`; another form of what is stored needs a [step that converts it](data-and-storage.md#what-earlier-versions-have-stored) |
| what a person or the automation does to a task | `internal/work`, and `workOfBoard` in `internal/core/task_work.go` for what the board does at each change |
| what a run does | `Run` and `takeTurns` in `internal/runner/execute.go` |
| a landing | `internal/runner/landing.go` for the order of the steps and who hears of a problem, `internal/place/landing.go` for what each step does to the code |
| the commit | `internal/runner/commit.go` |
| how an agent is started | `runOn` in `internal/runner/agent.go`, `Ask` in `internal/place/computer/agents.go`, `internal/executor/host.go` |
| the automation | [Adding a Watcher](automation.md#adding-a-watcher) |
| a harness | [Adding one](agents.md#adding-one) |
| a prompt | `internal/prompts`, see [Prompts](workspaces-and-config.md#prompts) |
| a setting | `internal/envconfig`, see [Settings](workspaces-and-config.md#settings) |
| the sign-in | `internal/edge/signin.go`, `internal/edge/middleware.go`, `internal/auth` |
| the people and organizations of a server | `internal/server`, see [People and organizations](auth-and-identity.md#people-and-organizations) |
| a screen | its folder in `frontend/src` |
