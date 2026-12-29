# Hooks

A hook is a command that a person has set for a moment in the life of a task. This page tells you how one is stored and run, and what follows when it does not pass. Read it before you add a moment, or run a command of a person anywhere else.

| Package | What it does |
|---|---|
| `internal/hooks` | What a hook is, what a person may set, and how one runs |
| `internal/workspace` | Keeps the hooks, and answers with `Workspace.HooksAt` which run in a folder |
| `internal/store` | Keeps the runs of a task and what they printed |
| `internal/runner` | Knows when a moment is there, and what follows from how a hook ended |

`landing` is the only moment so far. The others are described in `specs/shared/task-hooks.md`.

## What Is Set

`Workspace.Hooks` has a list for each moment, which holds in every folder of the workspace. `Workspace.HooksOf` has the folders that differ, and it differs by moment: a list there takes the place of the one of the workspace, also when it is empty. So an empty list means "nothing runs here", and a missing one "as in the workspace".

`Hooks.Tidy` refuses what could not run, such as a folder outside of the repository, before it is stored. Hooks are never read from the repository, because an agent can change every file in it, and would then decide what checks its work.

## How a Hook Runs

`Hook.Exec` runs the command with `shell.Serve`, which also starts the programs of a [preview](preview.md): by `sh -c`, or `cmd` on Windows, in a process group of its own that ends as a whole. It gets no input.

- **It works in the copy of the task**, in the folder `within` if there is one.
- **It has the environment of the user**, without the settings of Wallfacer, and with `WALLFACER_MOMENT`, `WALLFACER_TASK`, `WALLFACER_FOLDER`, `WALLFACER_BASE` and `WALLFACER_COMMIT`. `shell.Environment` makes it, for a preview too.
- **What it prints is kept up to 1 MB**, without colors. The middle is left out, because a build names the first fault at the beginning and the result at the end.

| Outcome | When | What it says of the work |
|---|---|---|
| `passed` | it ended with 0 | it holds |
| `failed` | it ended with another number | it does not |
| `impossible` | there is no such program or folder (126, 127), or its time was over | nothing, so no agent is told |
| `stopped` | a person, or the end of the server, stopped it | nothing |

## The Runs

`taskRecord.runHook` stores a `HookRun` on the task before the command starts, and its end after it. A task keeps the last run of each hook in each folder, at most 40. What it printed is `hooks/<run>.log` in the folder of the task, see [Data and Storage](data-and-storage.md), and `GET …/tasks/{id}/hooks/{run}/output` answers with it once the run has ended. A run that had no end when the server stopped is `stopped` after the next start.

`Trees` has the files that the hook ran on, as a tree of git. **What passed on the same files is not run again** (`Task.HasPassed`): after a landing that failed at a later step, or for a commit that changes no file. `HookRun.Of` tells hooks apart by command and folder and not by name, so a new name does not run it again.

## Before Work Lands

The hooks of `landing` run one after the other in the step `check` of the [commit pipeline](git-worktrees.md#commit-pipeline), on exactly the commit that is published next. Until all have passed nothing is published, in no repository of the task. What a hook changes in the copy is dropped, because nobody has accepted it.

After one that failed the agent of the task gets a message with the command, its folder, the end of the output and the path of the whole output in the [folder of the task](task-lifecycle.md#the-folder-of-a-task). After one that was impossible, the task waits for its person.
