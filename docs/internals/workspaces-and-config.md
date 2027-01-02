# Workspaces and Configuration

This page explains what a workspace is and when the server keeps one open, how it picks a harness and a model for an agent, how settings are stored, and how the prompts of the agents can be replaced.

## Workspaces

A **workspace** is a set of folders with a board, chats and settings of their own. The records are in `~/.latere/workspaces.json`. The code is in `internal/workspace`: `groups.go` has the record, `manager.go` opens the tasks, `manager_crud.go` changes records. In names such as `LoadGroups`, a group is a workspace.

A record keeps three things apart:

| Field | Meaning | Changes |
|---|---|---|
| `id` | What the API calls the workspace. A random UUID | Never |
| `data_key` | Where its data is: `data/<key>/` for tasks, [notes](notes.md), drawings and [pages](data-and-storage.md#pages), `agent-sessions/<key>/` for chats | Never |
| `folders` | The folders the agents work on | Whenever the user edits them |

So a user can add, remove or move folders without losing the history, and two workspaces may have the same folders and separate histories. The key is random and says nothing about the folders.

The record also has the limits for parallel tasks, five of the [automation switches](automation.md#the-watchers), in `notes_hidden` whether its agents are kept from knowing of the [notes](notes.md#what-agents-are-told), in `organization` to whom it [belongs](auth-and-identity.md#the-organizations-of-a-computer), in `team_board` the [board of a team](team-boards.md) that it shows, in `shipping` how its work [lands and is released](shipping.md#the-choices), in `hooks` the [commands](hooks.md) that run at the moments of a task, in `specs` and `specs_of` [where its specs are](plan-mode.md#where-the-files-are), in `linear_teams` the teams of Linear whose [issues](shipping.md#a-task-for-an-issue) it offers (none for all of them), and in `created_by` who made it.

`opened_at` is when a person last went to the workspace. `GET /api/workspaces` sorts by it, the latest first, and a console that is opened without a workspace in its address begins with the first one that has a folder. It decides an order and nothing else: also which workspace `wallfacer status` prints, which one is taken when several have the same folder, and which opens first when the server starts. One that nobody has opened comes after the others, in the order of the file.

A workspace marked `dormant` was made for data that no record named, when what an earlier version had stored was [converted](data-and-storage.md#what-earlier-versions-have-stored). Its history can be seen, and the user has to set its folders before anything can run there.

### Open Workspaces

The server has no current workspace. The [address of a request](api-and-transport.md#the-address-of-a-workspace) names the one it is about, and any number can be open.

A `Board` (`internal/core/board.go`) is one open workspace with all that belongs to it alone: its tasks, its chats, its routines, the switches and breakers of its [automation](automation.md) and the work in flight. `App` has what all of them share, such as the settings, the runner and the caches, and `internal/core/boards.go` opens and closes them:

- **A board opens when it is needed**, by a request about its workspace. `Manager.Open` reads the tasks, and the runner [settles the interrupted ones](task-lifecycle.md#crash-recovery) through the functions registered with `OnStoreOpen`, before anybody sees them. Whoever asks for the same workspace meanwhile waits; other workspaces do not. A workspace whose folders are not all there is refused.
- **It stays open while it is used or has work.** A request, a stream and a job in the background are uses. Work is a switch that is on, a routine that has a next time, and a task that is in progress, committing or waiting, or has landed in the last day and whose [issue has still to be closed](shipping.md#closing-it). Without any of these it closes about a minute after its last use (`BoardIdleTimeout`), and its tasks leave the memory.
- **At the start of the server every workspace with folders opens once**, the one used last first. Those that have work stay open, so their automation and routines go on although nobody looks.
- **A board closes at once when its workspace is deleted.** The requests about it end, and with them the streams of every page that shows it.

An agent keeps the tasks of its workspace open by itself, also when the board has closed. The runner finds the store and the folders of a task with `homeOf` (`internal/runner/home.go`), and `holdHome` keeps the store open while something runs for the task.

`POST /api/workspaces/{id}/open` answers what the console needs to show a workspace and notes `opened_at`. It moves nobody else.

### Limits

The record of a workspace has three limits: `max_parallel` and `max_checks`, see [Parallel Tasks](automation.md#parallel-tasks), and `max_turns_alone`, the turns in a row that a task takes because [other tasks write to it](task-lifecycle.md#messages-between-tasks). For each, a missing value means the default and 0 means no limit. `turns_alone` in the answers of the API is the number that counts, so that the console does not have to know the default.

### Opening a Folder

`POST /api/workspaces/open` takes the path of a folder and opens the workspace that has this folder and no other. `Manager.ForFolder` looks for it among those the caller can see and makes one if there is none, under one lock, so that two requests at the same time make only one. When several have the folder, it takes the one opened last. `~` stands for the home folder of the server's user, here and wherever folders are set.

The path comes from the folder window of the system (`POST /api/workspaces/pick-folder`) or from the user. `folderWindow` in `internal/edge/folderpicker.go` knows where there is no such window, and `folder_window` in the answer of `GET /api/workspaces` tells the console. In the console, `shell/useFolderChoice.ts` does this for the menu, the first page and the settings of a workspace.

The repository in which the person started the server is proposed on the first page, until a workspace has it. `started_in` in the same answer has its folder, the branch that is checked out, and whether there is a file of a program in it. The last two are only looked up while it is proposed.

### Changing and Deleting

Changing the folders of an open workspace does not reopen it. `Board.Folders` and the runner ask the manager each time, so tasks that start later and the next message of a chat get the new folders. Tasks that have a working copy keep it.

`DELETE /api/workspaces/{id}` removes the record, the tasks and the chats for good. Agents that work on its tasks are stopped, and the working copies and task branches are removed, also when they hold work that was never committed to the main branch. The files in the user's folders are not touched. A page that shows the workspace says that it is gone and goes to the next one.

Every change of the records goes through `mutateGroups`, which holds a lock while it reads, changes and writes the file. The file is written to a temporary file first and then renamed.

## Projects

A project is one goal in a workspace, with what is known about it. `internal/project` keeps them in `projects.json` in the data of the workspace. What a person sees is in the [guide](../guide/projects.md).

**The first project has no ID.** Every workspace has it, and what says nothing about its project belongs to it. So nothing had to be changed on the disk when projects came, and `projects.json` exists only once somebody has made or renamed one. In an address the first project is `first`.

| What | How it says where it belongs |
|---|---|
| A task, and a routine, which is one | `Task.Project` |
| A chat | `project` in its record. One about a task has none that counts: it belongs to the project of the task (`Board.projectOfChat`) |
| A note | `project` in its `note.json` |
| A spec | It is a file of the repository and says nothing. The project names it in `specs`, and it stands for those below it. `OfSpec` takes the project that names the nearest one |

- **What comes from something belongs to the project of that**, and to the first one when that is closed (`Board.ProjectAfter`). The console says `project` only for what a person begins from nothing.
- **The specs that a chat writes** go to its project. `Board.newSpecsTo` compares the specs before and after the turn, and leaves out those below one that a project names.
- **`POST …/projects/{project}/work` moves** tasks, chats, notes and specs. Everything is looked up before the first is changed, so a request with an unknown ID changes nothing.
- **A project is closed only without open work**: tasks that are neither done nor cancelled, and routines that are switched on. The refusal has their number in `details.open`. The first one is never closed.
- **On the [board of a team](team-boards.md#projects)** the projects are on the server as well, and `team-projects.json` has what both sides had last. The tasks of others count as open work.

### What an Agent Is Told of It

An agent is told what its project is about, and of the others only whom it can write to:

| Told | Where |
|---|---|
| The goal and the specs of the project | `Folder.Tell`, in the first prompt of a task and in each turn of a chat. Nothing when nobody has written a goal and no project names specs |
| The tasks of the project | `tasks` in [`board.json`](task-lifecycle.md#the-board) |
| The short ID, the title and the project of each open task elsewhere | `other_projects` in the same file |
| The notes of the project | the path of [its list](notes.md#what-agents-are-told) |
| That a task changes the same file | a message, also between projects |

With one project and no goal, the prompts are what they would be without projects. This is a matter of what is said. An agent has the rights of its person, and nothing keeps it from reading the folder of another project.

### In the Console

`projects/projects.ts` has the projects, which come with the [stream of tasks](api-and-transport.md#the-stream-of-tasks), and the one that is shown. Lists ask `shows(project)`, forms begin with `forNew`, and `nameBeside` gives the name that a card shows. While there is one project, `several` is false, and only the sidebar and its own page name it. Both, the projects and the choice, are also in `localStorage` for each workspace, so that the bar and the lists do not change when the answer of the server comes. The order of the backlog is one for all projects, so `board.ts` moves a card among all cards and not among those that are shown.

The sidebar and the page of the projects on a phone show the same rows (`projects/projectRows.ts`). What waits in each comes from `inbox/inbox.ts`, which has the answer of the server that the page Inbox shows. A project is behind **More** when its newest chat, its newest task on the board and the day it was made are older than 30 days (`projects/unused.ts`). The console works this out, and stores for each workspace only the last result, so that no row goes away once the tasks and the chats have come.

## Instructions for Agents

Wallfacer adds no instruction file. An agent runs in its working copy and reads the `AGENTS.md` or `CLAUDE.md` of the repository as it would without Wallfacer.

## Choosing What an Agent Runs On

A person chooses a **model**. It belongs to an **account**: `latere`, `claude`, `openai`, `grok` or `others`. The program that runs it, the **harness**, is found by the server, unless the person has chosen one with the model. `internal/account` names the accounts, and `internal/harness/models.go` has their models and the harnesses that run them; nothing else in the repository lists these. What a harness is made of is on the page [Agents, Workflows and Harnesses](agents.md#harnesses).

### What Was Chosen

A choice (`harness.Choice`) is a word such as `opus`, `openai` or `ollama/qwen3-coder`. `AccountOf` reads it: the name of an account, of a model, or both with a slash between them. A name that tells nothing about its account belongs to that of the default model.

A choice can also name its harness, as `pi:openrouter/kimi-k3`, or `pi:` for the model that the harness takes. `Computer.settle` takes it apart. Names of models have colons too, such as `qwen3:32b`, so what stands before one counts only when it is the ID of a harness. The list of models writes this form for OpenCode and Pi, which share an account; for the others it stores the model alone. A task that a request has made can also have a harness in the field `sandbox`, and an agent file in `harness`: a screen reads both and writes neither. There is no isolation behind the word sandbox.

The console gets the accounts with their models and the programs that run them from `/api/config` (`accountsOf` in `internal/core/models.go`). `frontend/src/models/models.ts` is the only place there that reads a choice.

`choiceFor` in `internal/runner/routing.go` takes the first of these that says something:

1. The agent definition.
2. The task's harness for this activity (`sandbox_by_activity`), for titles, summaries and commit messages. Only the API sets it.
3. For the work on a task, the task's own model, and then the settings. What a reviewer runs on is chosen by its hook, see [How a Review Runs](hooks.md#how-a-review-runs). For titles, summaries and commit messages it is `WALLFACER_SMALL_MODEL`, and then the small model of the account that has the default model (`Provider.Small`). An account has none when `models.go` names none, when its address is not one of the provider, or when the name of the default model says nothing about its account: nobody then knows what is there, and the default model does it.
4. The default, `WALLFACER_MODEL`.
5. The first account that is ready, in the order of `taken`, and the [agent at latere.ai](agents.md#the-agent-at-latereai) only when there is no other.

### What Runs It

`Computer.For` gets the choice and what the work needs (`harness.Need`), and returns a harness with the name that it has for the model. It takes the first harness of the account whose program is on this computer, that can use the account, and that can do the work. The need says whether it is work on a task, whether the conversation goes on after the answer, whether the agent should have no tools, and whether a small model is enough.

- **A task that waits stays on its harness** (`Computer.Stay`), because only that one knows the session. It moves when somebody chooses another model for the task, or when the harness is not ready any more. The new one is told the task and what happened.
- **A chat moves with the model.** When another harness answers, it gets the conversation so far in its prompt.
- **An agent that names a model** of its own runs on it, whatever the task says.

### Whether It Can Be Used

An account is ready when a harness of it has its program and can use the account. Claude Code and Grok Build keep their sign-ins where only they can read them, so they are taken at their word, and a missing sign-in shows when the agent runs. Codex needs the sign-in in `~/.codex/auth.json` or in the keyring, or an API key in the settings. Pi needs the key of the account. All this is looked up each time, so a program that was installed or signed in a moment ago counts without a restart.

`App.canRun` refuses a task or a message for which somebody has chosen what is not ready. The reason is a sentence for the person (`NotReadyError`), and the settings show the same one. Without a choice nothing is refused: the task runs on the default, and if that is not ready, its program says why.

`wallfacer doctor` lists the accounts in the same way.

## Settings

Settings are in `~/.latere/.env`, one `KEY=value` on each line. The console writes the same file. All variables are listed in the guide [Configuration](../guide/configuration.md). `internal/envconfig` reads and writes it:

- `Parse` returns a typed `Config`. It ignores what it does not know. A number that cannot be read counts as not set.
- `Update` changes the given keys and leaves all other lines, comments included. For each key, no value (`nil`) keeps the line, an empty value removes it, and anything else replaces it. `PUT /api/env` uses this so that a form can leave out a secret without deleting it.
- The file is replaced in one step, so no reader sees half of it.

**When a change takes effect.** The runner reads the file again for every agent it starts. Agents that run keep what they started with. The limits for parallel tasks are read again after the settings were saved. Settings that shape the server itself, such as the address, the sign-in and the number of agents, are read once at the start.

**The environment of the server wins over the file** for the sign-in (`AUTH_*`) and the coordinator (`WALLFACER_COORDINATION*`), so `AUTH_URL=… wallfacer run` works for one run. An agent gets the environment of the server, then the values of the file, then those that the runner sets.

**The credentials of the providers can be in the system keyring** instead of the file, with `WALLFACER_SECRET_STORE=keyring`. The file then holds only a reference to a bundle in the keyring. A change writes a new bundle, checks it and then replaces the reference, so a failure leaves the old one valid. If the keyring cannot be read, no agent starts. A key that somebody tests before it is saved is in neither: `envconfig.With` keeps it in memory, and the agent gets it in its environment, so nothing of it is left when the server is killed.

If the file was given with `--env-file` or `ENV_FILE` and is gone when an agent starts, `~/.latere/.env` is used in its place. Without that file too, the start fails with an error that names the file.

## Prompts

What the agents are told is in templates (`internal/prompts/*.tmpl`), which are compiled into the program. A user can replace eight of them with a file `~/.latere/prompts/<name>.tmpl`, or in the console under Settings › Instructions:

| Name | Used for |
|---|---|
| `title` | The title of a task |
| `oversight` | The summary of a run |
| `commit_message` | The commit message |
| `conflict_resolution` | The message to the agent about a conflict, in a landing or a sync |
| `review` | A [review](hooks.md#how-a-review-runs) of finished work, other than a debate |
| `task_prompt_refine` | The chat that improves the text of a task |
| `spec_system_empty`, `spec_system_nonempty` | The planning chat, without and with specs |

A `Manager` with a prompt directory reads the file each time it renders a prompt, so a change counts at once. A template that cannot be parsed or executed is logged, and the built-in one is used. `PUT /api/system-prompts/{name}` also tries the template with sample data before it saves it, so a misspelled field is refused.

The manager of the runner has the prompt directory, and tasks, reviewers and chats are told what it renders. The templates that cannot be replaced, for notes, reviews of pull requests, evidence and the draft of an agent, are rendered by `prompts.Default`.

A variable that a template had in an earlier version keeps its meaning, because somebody's own template may use it: `{{.ActivityLog}}` of `oversight` is what `{{.Record}}` is now.

### Long Material

An agent pays for its whole prompt, again with every request that it makes, and seldom needs all of a long text. So a prompt has no long material, such as the record of a task or a diff. `internal/material` decides it for all prompts: `Folder.Tell` returns the text itself when it has at most 4,000 characters, and otherwise writes it into a file and returns the sentence that names the folder, the file, its size and, where there is one, its time. The agent then starts in that folder and has only the tools that read (`agentRun.readFrom`, `PermissionLook`); without a file it gets no tool at all. The folder is removed when the agent has ended.

An agent that works in the folder of a task gets no copy of its changes. `sayChanges` (`internal/runner/changes.go`) names the commit at which they begin and the git commands that show them, for each folder of the task.

Three prompts have their long material in them. The transcript of a meeting (`note.tmpl`) and what a brief is written from (`brief.tmpl`) are needed whole for one answer, so a file would only add requests; a transcript that is too long is written up in parts. A pull request comes from people whom nobody has checked, so its reviewer has no tool at all: it gets a part of the change and asks for the rest (`pull.tmpl`). All of it is marked as data.

### The Cache of a Model

A model reads the beginning of a request from its cache as far as it is the same as before: first the tools, then the system prompt, then the conversation. To write there can cost twenty times as much as to read. These rules keep the beginning the same:

- A session keeps its model, its tools and its command line from turn to turn. A tool that an agent must not use in a copy of its session is refused by a rule and stays in the list (`claudeHarness.Launch`).
- Nothing is added to the system prompt. What an agent is told stands in its messages, so a change in it costs only the new message.
- An agent of a chat is told each instruction once in a session (`agentsession.Instructions`), and an agent of a task how to show its [evidence](task-lifecycle.md#evidence). What changes, such as what is used of a budget, stands at the end of a message.
- An agent that only answers has no tools and runs on the small model of its account. The list of tools of an agent that works is many times longer than such a prompt.
