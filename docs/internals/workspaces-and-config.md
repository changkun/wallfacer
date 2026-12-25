# Workspaces and Configuration

This page explains what a workspace is and how the server moves from one to another, how it picks a harness and a model for an agent, how settings are stored, and how the prompts of the agents can be replaced.

## Workspaces

A **workspace** is a set of folders with a board, chats and settings of their own. One workspace is open at a time. The records are in `~/.wallfacer/workspaces.json`, the one used last first. The code is in `internal/workspace`: `groups.go` has the record, `manager.go` opens and switches, `manager_crud.go` changes records. In names such as `LoadGroups` and `activeGroups`, a group is a workspace.

A record keeps three things apart:

| Field | Meaning | Changes |
|---|---|---|
| `id` | What the API calls the workspace. A random UUID | Never |
| `data_key` | Where its data is: `data/<key>/` for tasks and the whiteboard, `agent-sessions/<key>/` for chats | Never |
| `folders` | The folders the agents work on | Whenever the user edits them |

So a user can add, remove or move folders without losing the history, and two workspaces may have the same folders and separate histories. A workspace that is created gets a random key. A key that was computed from the folder paths belongs to a workspace that was migrated from an older format, or opened by its paths alone. It names the data directory that already existed.

The record also has the limits for parallel tasks, four of the [automation switches](automation.md#the-watchers), and in `created_by` and `org_id` its owner. Who sees which workspace is decided by `WorkspacesForPrincipal`, see [Sign-in and Identity](auth-and-identity.md).

`opened_at` is when the workspace was last opened. `GET /api/workspaces` sorts by it, the latest first. A record from before this field existed has none and comes after the others, in the order of the file.

A workspace marked `dormant` was found by the migration: its data was there, but no record named it. The user has to set its folders before it can be opened.

### Opening a Workspace

`POST /api/workspaces/{id}/activate` opens another workspace. `Manager.activate` does this in order:

1. It opens the store of the new workspace, or takes it if it is still open.
2. It lets the runner [settle interrupted tasks](task-lifecycle.md#crash-recovery) of a store that it opened, through the functions registered with `OnStoreOpen`.
3. It replaces the current `Snapshot`: folders, store and key together, so that no reader sees the store of one workspace with the folders of another.
4. It tells the subscribers. The handler takes over the switches, and the board stream of each browser goes on with the new board.
5. It closes the previous store, unless a task of it is in progress, committing or waiting, or a background job still uses it.

If a step before the third fails, the current workspace stays open.

`POST /api/workspaces/open` takes the path of a folder and opens the workspace that has this folder and no other. `Manager.ForFolder` looks for it among those the caller can see and makes one if there is none, under one lock, so that two requests at the same time make only one. When several have the folder, it takes the one opened last. `~` stands for the home folder of the server's user, here and wherever folders are set.

The path comes from the folder window of the system (`POST /api/workspaces/pick-folder`) or from the user. `folderWindow` in `internal/handler/folderpicker.go` knows where there is no such window, and `folder_window` in the answer of `GET /api/workspaces` tells the console. In the console, `shell/useFolderChoice.ts` does this for the menu, the first page and the settings of a workspace.

Because of the last step, several stores can be open at once. A task belongs to the store that holds it, whichever workspace is on screen. The runner therefore finds the store and the folders of a task with `homeOf` (`internal/runner/home.go`), and must not ask the manager for the current ones. `holdHome` keeps the store open while something runs for a task.

At start, the server opens the first workspace in the list whose folders all exist. If there is none, no workspace is open, and the console offers to choose folders.

### Changing and Deleting

Changing the folders of the open workspace does not reopen its store. Tasks that have a working copy keep it, and tasks that start later get the new folders.

`DELETE /api/workspaces/{id}` removes the record, the tasks and the chats for good. Agents that work on its tasks are stopped, and the working copies and task branches are removed, also when they hold work that was never committed to the main branch. The files in the user's folders are not touched. If the workspace was open, the server opens the next usable one.

Every change of the records goes through `mutateGroups`, which holds a lock while it reads, changes and writes the file. The file is written to a temporary file first and then renamed.

## Instructions for Agents

Wallfacer adds no instruction file. An agent runs in its working copy and reads the `AGENTS.md` or `CLAUDE.md` of the repository as it would without Wallfacer.

## Choosing a Harness

A **harness** is the program that runs an agent. The code and the API often call it "sandbox", as in the task field `sandbox` and the variables `WALLFACER_SANDBOX_*`. There is no isolation behind that word. What a harness is made of is on the page [Agents, Fleets and Harnesses](agent-graph-runtime.md#harnesses).

`harnessForRole` in `internal/runner/agent.go` picks the harness of a run. The first of these that names a valid one decides:

1. The agent definition, if it is pinned to a harness.
2. The task's choice for this activity (`sandbox_by_activity`).
3. The task's harness (`sandbox`).
4. The setting for this activity, such as `WALLFACER_SANDBOX_TESTING`.
5. The setting for all, `WALLFACER_DEFAULT_SANDBOX`.
6. Claude Code.

An **activity** is what the run is for. The settings exist for `IMPLEMENTATION`, `TESTING`, `TITLE`, `OVERSIGHT` and `COMMIT_MESSAGE`. A test skips a choice of Topos in steps 2 to 5, because Topos runs inside the server and a test needs a process. When Claude Code reports that its usage limit is reached, the turn is done once with Codex.

### The Model

A model set on the task goes to the harness that was chosen for it. Otherwise the settings decide: `CLAUDE_DEFAULT_MODEL` for Claude Code and Topos, `CODEX_DEFAULT_MODEL` for Codex. Titles use `CLAUDE_TITLE_MODEL` or `CODEX_TITLE_MODEL` if set. The other harnesses choose their model themselves.

### Checking the Credentials

Before a task is created or changed, `sandboxUsable` in `internal/handler/sandbox_gate.go` checks its harness. Topos needs `ANTHROPIC_API_KEY`. Codex needs the sign-in of its own program (`~/.codex/auth.json`), or an `OPENAI_API_KEY` that passed the test in the settings since the server started. The others count as usable, and a missing sign-in shows when the agent runs.

`wallfacer doctor` checks the configuration, the credentials of Claude Code and Codex, and the programs of Claude Code, Codex and Cursor.

## Settings

Settings are in `~/.wallfacer/.env`, one `KEY=value` on each line. The console writes the same file. All variables are listed in the guide [Configuration](../guide/configuration.md). `internal/envconfig` reads and writes it:

- `Parse` returns a typed `Config`. It ignores what it does not know. A number that cannot be read counts as not set.
- `Update` changes the given keys and leaves all other lines, comments included. For each key, no value (`nil`) keeps the line, an empty value removes it, and anything else replaces it. `PUT /api/env` uses this so that a form can leave out a secret without deleting it.
- The file is replaced in one step, so no reader sees half of it.

**When a change takes effect.** The runner reads the file again for every agent it starts. Agents that run keep what they started with. The limits for parallel tasks are read again after the settings were saved. Settings that shape the server itself, such as the address, the sign-in and cloud mode, are read once at the start.

**The environment of the server wins over the file** for those start settings, so `WALLFACER_CLOUD=true wallfacer run` works for one run. An agent gets the environment of the server, then the values of the file, then those that the runner sets.

**The credentials of the providers can be in the system keyring** instead of the file, with `WALLFACER_SECRET_STORE=keyring`. The file then holds only a reference to a bundle in the keyring. A change writes a new bundle, checks it and then replaces the reference, so a failure leaves the old one valid. If the keyring cannot be read, no agent starts.

If the file was given with `--env-file` or `ENV_FILE` and is gone when an agent starts, `~/.wallfacer/.env` is used in its place. Without that file too, the start fails with an error that names the file.

`WALLFACER_WORKSPACES` is written whenever a workspace is opened. The server does not read it at the start; `workspaces.json` decides.

## Prompts

What the agents are told is in templates (`internal/prompts/*.tmpl`), which are compiled into the program. A user can replace nine of them with a file `~/.wallfacer/prompts/<name>.tmpl`, or in the console under Settings:

| Name | Used for |
|---|---|
| `title` | The title of a task |
| `oversight` | The summary of a run |
| `commit_message` | The commit message |
| `conflict_resolution` | A conflict during a rebase |
| `test_verification` | The test |
| `task_prompt_refine` | The chat that improves the text of a task |
| `spec_system_empty`, `spec_system_nonempty` | The planning chat, without and with specs |
| `spec` | Nothing at present |

A `Manager` with a prompt directory reads the file each time it renders a prompt, so a change counts at once. A template that cannot be parsed or executed is logged, and the built-in one is used. `PUT /api/system-prompts/{name}` also tries the template with sample data before it saves it, so a misspelled field is refused.

Only the manager of the runner has a prompt directory. It renders titles, summaries, commit messages, conflicts, and the test step of a fleet. The test of a single task and the chats use the package-level functions of `internal/prompts`, which always give the built-in text. A replacement of their templates is saved and shown and has no effect there.

## See Also

- [Data and Storage](data-and-storage.md): what is in the data directory of a workspace
- [Automation](automation.md): what the switches and limits do
- [API and Transport](api-and-transport.md): the routes for workspaces, settings and prompts
