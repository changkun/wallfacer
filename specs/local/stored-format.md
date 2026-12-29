---
title: "One Form of What Is Stored"
status: complete
depends_on:
  - specs/local/backup.md
affects:
  - internal/migrate/
  - internal/store/
  - internal/agentsession/
  - internal/workspace/
  - internal/envconfig/
  - internal/joining/client/
  - internal/edge/startup.go
  - internal/cli/
  - internal/backup/
  - frontend/src/convert.ts
  - docs/internals/data-and-storage.md
effort: medium
created: 2026-12-28
updated: 2026-12-28
author: changkun
dispatched_task_id: null
---

# One Form of What Is Stored

Each part of Neutron that reads a file also reads the forms that earlier versions gave
it. Tasks are converted each time they are loaded, chats each time they are read, and
settings have two names. The code for it is in ten packages, is never finished with a file,
and every change has to think of all forms that there have been.

From now on one package knows the earlier forms. It converts everything once, when the new
version starts for the first time. All other code reads the present form only.

## What it stands on

| Assumption | If it does not hold |
|---|---|
| The new version starts before anything else of it reads the folder | `backup` converts it first as well. `auth` converts only which organizations the computer has joined, which is all that it reads. `doctor` changes nothing, and says that `neutron run` converts what is there |
| An older version does not use the folder afterwards | What it writes is not converted. The files from before are kept, so there is a way back |
| Nobody else changes the files, meanwhile or later in an old form | The conversion needs the folder for itself, by the lock that a restore takes. While another Neutron runs, the new one does not start and says why |
| A running server holds the lock | Those up to version 0.8 do not. The new one asks at its own address with the key of the folder, and does not start when it gets an answer. An old server at another address is not noticed, so the release notes say to stop it |

What varies:

- **How old the files are.** The conversion takes every form that a released version has
  written, in one step. It asks what is in a file and not which version wrote it.
- **Where the files are.** `DATA_DIR` can be changed at any time, so the tasks have a number of
  their own and are converted when that folder is used first.
- **How long the package stays.** It costs nothing once it has run. When it is deleted, whoever
  comes from an older version has to start one in between.

Constraints:

- **Nothing is lost.** The file from before is kept next to the new one before it is replaced.
- **It can be cut short.** Each file is replaced as a whole, and doing it again changes nothing.
- **Old and new are never mixed.** If it fails, the server does not start. Before, a failure was a
  line in the log, because all code could read the old form too.
- **An old backup is restored as it is.** It has no number, so the next start converts it.

## The number

`format.json` in `~/.neutron` and in the folder of the tasks holds the number of the form, such as
`{"format": 1}`. It is written last.

| The number | What a start does |
|---|---|
| is not there, or lower | converts, then writes the number |
| the same | reads this one file and goes on |
| higher | ends with "a newer version of Neutron has used this folder" |

It takes the place of `schema_version` in each task.

The one of the tasks also has `copies`, the folder of the working copies that they name. When that
has moved, the paths are changed whatever the number is. See [The folder](../shared/neutron.md#the-folder).

The settings and `server.json` have no number, because `--env-file` can name another file at
each start. They are converted when they have something of an earlier form, which is seen by
reading them.

A change of a form raises the number and adds its conversion to this package. A folder is
only converted from the form that it has.

| Number | What it changed |
|---|---|
| 1 | everything in the table below |
| 2 | `check` of the shipping of a workspace became a [hook](../shared/task-hooks.md) before work lands, and that of a folder one of its own. A folder whose check was that of the workspace follows it. The tasks are as in 1 |
| 3 | `prepare` of the programs of a workspace became a [hook](../shared/task-hooks.md) of each new working copy, once if several programs had it. With several folders it belongs to the folder of its program. The tasks are as in 1 |

## What is converted

| Files | From | To |
|---|---|---|
| Tasks | names and values of fields before schema version 6, limits, a review without its outcome, accepted work without a landing, attempts that were not counted, a merge that was not listed, a working copy without its target | the present fields |
| | the sessions in which prompts were refined, the kind of the tasks of a routine, the container | dropped; nothing reads them |
| Records of harness tests | tasks with the tag `sandbox-test` | moved to the files from before |
| History of a task | the event `feedback` | `message` |
| Output of a turn | only what the program printed | its events beside it |
| Use of tokens | no activity | the work on the task |
| Copies of folders without git | no record of the folder | the record |
| Chats | `planning/`, one chat for a workspace, `raw_output`, a session without its harness | `agent-sessions/`, a list of chats, `events`, Claude |
| Drawings | `whiteboard.json`, one for a workspace | `whiteboards/`, a list of drawings; at every start, whatever the number |
| Workspaces | `workspace-groups.json`, `workspaces`, `shown_to`, no ID, tasks that no workspace has | `workspaces.json` |
| Server | one organization | a list of them |
| Settings | the switch to push for all workspaces | a choice of each workspace |
| | a program for each activity, a small model for each account | `NEUTRON_MODEL`, `NEUTRON_TEST_MODEL`, `NEUTRON_SMALL_MODEL` |
| | `WALLFACER_PLANNING_WINDOW_DAYS` | `NEUTRON_AGENT_SESSION_WINDOW_DAYS` |
| The browser | messages that waited there, the height of the old panel, the filter `incomplete` of the specs, a drawing that was not saved | the text of the chat, the present layout, `open`, the first drawing |

The settings lose one thing: a program was a choice, and an account is one now. `pi` and
`opencode` both become `others`, which takes OpenCode when it is there. Titles, summaries and
commit messages have one model together. The page Settings has shown both that way
already. Where two old settings become one, the program for the work counts before the default
one, and that for titles before those for summaries and commit messages.

`CLAUDE_DEFAULT_MODEL` and `CODEX_DEFAULT_MODEL` stay. They say which model the name of an
account stands for, and no other setting does.

A file that is no JSON was skipped before and stays as it is.

## What is kept from before

`before-migration-<time>/` in the folder has each file that was replaced, at its path. Of
`.env` it has only the lines that went, because the rest are keys. No backup contains it.
Neutron does not delete it.

## What stays although it is old

What others hold cannot be converted here:

- computers and servers of a team that run another version, and the comments that are shared
  through them;
- addresses of pages that people have saved, and `/healthz`;
- the tables of a server, which have migrations of their own.
