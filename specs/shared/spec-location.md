---
title: Where Specs Are Kept
status: validated
depends_on:
  - specs/shared/comments-to-agents.md
  - specs/shared/shared-notes-and-files.md
  - specs/local/stored-format.md
affects:
  - internal/spec/
  - internal/specplace/
  - internal/workspace/
  - internal/agentsession/
  - internal/handler/
  - internal/cli/
  - internal/prompts/
  - frontend/src/
  - docs/guide/
effort: large
created: 2026-12-29
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Where Specs Are Kept

The specs of a repository are in a folder of it, or in the app. A repository that has a `specs/` folder stays as
it is. One without gets none: its specs are in the app until a person moves them to the repository.

## Problem

Planning writes a folder `specs/` into every repository. Somebody who only wants to try it, or whose team does not
work this way, finds commits that nobody asked for. Who keeps such texts in `docs/specs` or `design` cannot say so.

## Model

| Name | What it is |
|---|---|
| **Place** | Where the specs of one workspace folder are: `Folder`, the folder they are about, and `Dir`, the directory with the files |
| **Address** | Workspace folder and path `specs/<track>/<name>.md`. It is the same wherever the files are |
| **Choice** | "In the app" or a folder of the repository. The workspace has one, and a repository can have its own |

**One owner.** `internal/specplace` answers where the specs of a folder are, and is the only one that knows the rule
below. `spec.Place` turns an address into a file. Nothing else joins a path with `specs`. Every function that looks
for specs takes places, not folders.

**The address does not change.** Links, comments, the spec of a task, `depends_on`, the scope of a project, search
and the command line name a spec by its address. Moving it, or renaming the folder in the repository, changes none
of them. A dependency that is written with the real folder (`docs/specs/a.md`) is read as `specs/a.md`.

## Which place counts

The first of these that applies, for each folder:

1. The choice of the repository.
2. The app, when it has specs of this repository.
3. `specs/`, when the repository has that folder.
4. The choice of the workspace, which is "In the app" at first.

The second comes before the third, so that a `specs/` that arrives with a pull hides nothing. The plan then offers
the move. A choice of the workspace never hides specs either, because it comes last. The choice of a repository could,
so the server refuses a folder for one with specs in the app: they are moved instead.

A folder is relative to the repository and inside it. `.git`, `.wallfacer` and `.neutron` are refused. Without any
choice stored, which is what older data has, every repository with `specs/` is as before.

## In the app

```
<config>/specs/<name>-<hash>/
  .git/          the versions
  folder.json    the repository: its path and its first commit
  specs/         as in a repository, with README.md and .archive/
```

- **Versions.** The directory is a git repository of the app's own. Rounds of a chat, Undo, the archive and saves in
  the editor are commits there, by the code that makes them in a repository. A change by an agent can be taken back
  as before. A folder without git has versions this way too, which it had not before.
- **One for each repository**, not for each workspace. Two workspaces with one repository see the same specs, as they
  do when the files are in it.
- **A repository that moved** is recognised when the path in `folder.json` is gone and the first commit is the same.
  Without a commit the name of the folder has to be the same. When two fit, none is taken.
- **Made late.** The directory is made when something is about to write a spec. Looking makes nothing.
- **Backup** has it, because it holds everything in the folder of the app that is not left out by name.
- **Deleting a workspace** deletes the specs of its repositories that no other workspace has. The question names how
  many. **Removing a folder** keeps them, and they are back when the folder is. It asks first, because they go out of
  sight.

## Agents

A chat works in the first folder of the workspace. Its instructions name the directory with the specs, as a full
path when it is not below that folder. An agent that may write only to named directories may write there too. The
instructions say that a dependency is always written as `specs/…`. What an agent wrote before it was stopped or failed is
a commit too, because nobody looks into the app with git.

A task gets the text of its spec as its prompt, so it needs no file. Its working copy has none when the spec is in
the app. It is told where the others are, to read them. When the task is done, the status of the spec is written where the spec is.

Nothing in the app is pushed, and no commit of the repository has it.

## Move to repository

One operation, under the lock that every change of specs of this folder takes:

1. **Check.** Nothing to move is success, so a second press does nothing. While an agent of a chat works on the
   repository, it is refused. A file that is already there with another text is a conflict: the answer names the
   files and nothing is written. The roadmap is the exception, see below.
2. **Write** the files with the same names. If one fails, those written before are deleted.
3. **Store the choice** for the repository in every workspace that saw the specs in the app.
4. **Commit** in the repository, only these files.
5. **Empty** the place in the app, in a commit there.

A crash after the second step leaves equal files in both places. The next press finds them equal and goes on. The
roadmap of the app is added below one that the repository has, once.

There is no way back in one press. "In the app" for a repository with specs changes only where the console looks. The
files stay in the repository.

## Teams

Specs in the app are on this computer only.

- Comments on them are not shared. Those that were made before a move stay private.
- A shared project does not name them.
- Where comments can be shared, the page of a spec in the app says that it is only on this computer, and offers the move.

## Screen

Workspace settings have one row, **Specs**, with the value "In the app" or the folder, and a menu: In the app,
`specs`, Other folder…. While the app has specs, the menu has "Move to repository…" in place of the folders. It
opens a field for the folder in the row, with `specs` in it, and a button that moves.

With several repositories the row is that of the workspace. A repository that is different has its own row below it,
also when that is only because it has a `specs/` folder.

## Command line

`spec new` and `spec validate` ask the same owner when no directory is given, so they work in a repository whose
specs are in the app. A computer without the app, such as one that runs checks, takes `specs/`.

## Not here

- A choice that a repository makes for everybody, in its own file. [task-hooks.md](task-hooks.md) has that file.
- Specs of one repository in two places at a time.
- The versions from before a move, in the repository. They stay in the app.

## Done when

- In a repository without specs, a spec is planned, a task made from it, the spec changed by a chat and taken back,
  and `git status` and `git log` of the repository are as before.
- After the move the task, the comments and the dependencies lead to the same spec.
- A move that fails at any file leaves both places as they were.
- Data of 0.8.0 opens with every spec where it was.
