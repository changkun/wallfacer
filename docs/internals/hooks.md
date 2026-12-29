# Hooks

A hook is a command that a person has set for a moment in the life of a task. This page tells you how one is stored and run, and what follows when it does not pass. Read it before you add a moment, or run a command of a person anywhere else.

| Package | What it does |
|---|---|
| `internal/hooks` | What a hook is, what a person may set, and how one runs |
| `internal/workspace` | Keeps the hooks, and answers with `Workspace.HooksAt` which run in a folder |
| `internal/store` | Keeps the runs of a task and what they printed |
| `internal/runner` | Knows when a moment is there, and what follows from how a hook ended |

| Moment | When it is there | Code |
|---|---|---|
| `made` | A working copy has its files, and nothing has run in it | [Before an Agent Works](#before-an-agent-works), `made.go` |
| `landing` | Accepted work has its turn | [Before Work Lands](#before-work-lands), `landing.go` |

A moment is an entry in `usualLimits` of `internal/hooks` and in `HOOK_MOMENT` of `frontend/src/lib/labels.ts`, and one place in the runner that asks `HooksAt` for its hooks. The settings, the storage and what an agent hears go through these. The moments that are missing are described in `specs/shared/task-hooks.md`.

## What Is Set

`Workspace.Hooks` has a list for each moment, which holds in every folder of the workspace. `Workspace.HooksOf` has the folders that differ, and it differs by moment: a list there takes the place of the one of the workspace, also when it is empty. So an empty list means "nothing runs here", and a missing one "as in the workspace".

`Hooks.Tidy` refuses what could not run, such as a folder outside of the repository, before it is stored. Hooks are never read from the repository, because an agent can change every file in it, and would then decide what checks its work.

### What Is Suggested

`hooks.Find` reads the files of the repositories for what they call for, such as the installation that fits a lock file, and `GET …/hooks/proposals` answers with it. It only proposes: a hook is set once a person has pressed it. `hooks.Look` goes through the folders for it and for the [start commands of a preview](preview.md#which-commands-run).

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

`Trees` has the files that the hook ran on, as a tree of git. **What passed on the same files is not run again** before a landing (`Task.HasPassed`): after a landing that failed at a later step, or for a commit that changes no file. `HookRun.Of` tells hooks apart by command and folder and not by name, so a new name does not run it again.

## Before an Agent Works

The hooks of `made` get a working copy ready, which is `making.run` in `made.go`. Three places call it, and it does nothing where the copy has had its hooks:

| Who | When | When a hook does not pass |
|---|---|---|
| `taskRun.makeReady` | At the start of each run, after the working copy is there | See below |
| `Runner.MakeReady` | Before a [preview](preview.md#the-copy-and-the-folder) starts | The preview ends with the output |
| `landing.makeReady` | Before the hooks of `landing`, because a commit that came in can ask for other packages. Without such hooks nothing needs the packages, and it is left out | As with a hook of `landing` |

**What a copy has had is kept in the copy**, in the note that `workcopy.SetNote` writes into its git folder, by `Hook.Of` with a sum over the files of `Again` (`Hook.Seen`). So it goes with the copy, and whoever writes the files of a copy again removes it: a copy that was put away comes back without what git ignores. An entry is removed before its hook runs again, because one that ends halfway can leave less than there was.

**One at a time in a task, as many on the computer as the settings allow for tests.** A lock for each task lets a run and a preview that begin together wait for each other, and the second finds it done. `hooking.place` is the limit for all tasks and all moments but the landing, because installing packages takes the whole computer. A landing does not count, since the line waits for it.

**What it changes in tracked files is taken back** (`takeBack`, with `gittree.Changes` and `gittree.Restore`), because it would be in the diff of the task. New files stay, since a hook can be there to make them, and the history names both. A preview takes nothing back: the agent or the person can change the files at the same time.

After a hook that did not pass:

| How it ended | Before the first turn | Later in the task |
|---|---|---|
| `failed` | The task fails with the category `hook` and the end of the output | The agents of the run get the output in their prompt, and go on |
| `impossible` | The same | The task fails, and its result stays. No agent can install a program |
| `stopped` | The run ends as with a stopped agent | The same |

`hook` is not [retried](task-lifecycle.md#auto-retry) by itself: the same command would fail again.

## Before Work Lands

The hooks of `landing` run one after the other in the step `check` of the [commit pipeline](git-worktrees.md#commit-pipeline), on exactly the commit that is published next. Until all have passed nothing is published, in no repository of the task. What a hook changes in the copy is dropped, because nobody has accepted it.

After one that failed the agent of the task gets a message with the command, its folder, the end of the output and the path of the whole output in the [folder of the task](task-lifecycle.md#the-folder-of-a-task). After one that was impossible, the task waits for its person.
