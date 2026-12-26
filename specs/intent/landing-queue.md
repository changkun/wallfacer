---
title: "Landing Queue: From Accepted to Merged and Pushed"
status: complete
depends_on: []
affects:
  - internal/runner/line.go
  - internal/runner/landing.go
  - internal/runner/target.go
  - internal/runner/sync.go
  - internal/runner/recovery.go
  - internal/store/landing.go
  - internal/pkg/gitbranch/
  - internal/pkg/foldercopy/
  - internal/handler/task_landing.go
  - internal/handler/automation_submit.go
  - internal/prompts/conflict.tmpl
  - frontend/src/landing/
  - frontend/src/board/
  - frontend/src/task/
  - docs/
effort: large
created: 2026-12-25
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Landing Queue: From Accepted to Merged and Pushed

Accepted tasks wait in a line that a person can see, and are merged one after the
other. A task is done when its work is where it belongs, which can be the remote's
`main`. Whatever stops a merge goes back to the task's agent as a message, or to the
person as one question. Accepted work is never "failed".

## Problem

This was the state before: "accept" started a goroutine for each task, and these waited
for a lock.

- **No order.** The lock gives no order, and nobody sees who waits for what.
- **An agent works while the lock is held.** A conflict is resolved inside the merge,
  so every other merge into that repository waits, for up to an hour, and the time
  counts against the waiting tasks as well.
- **The session gets lost in the merge.** The agent that resolves a conflict gets a
  prompt about the conflict only. If its session is gone, which is normal for Codex,
  it does not know what the task was. Then the merge fails.
- **Accepted work fails.** Every error but one ends in `failed`, and there is no "merge
  again". The way out is a new turn or a retry.
- **The target can change on the way.** It is whichever branch the folder has checked
  out, asked again at each step. A person who switches branches in between redirects
  the merge.
- **The folder of the person is changed.** The merge stashes their uncommitted
  changes, checks out, merges, and takes them back. A clash leaves them in the stash.
- **The remote is not looked at.** Nothing is fetched. A push that the remote refuses
  is a line in the history of a task that is already `done`, and is not tried again.
- **What was tested is not what is merged.** Several tasks can be accepted at once,
  each tested without the others.

## Terms

| Term | Meaning |
|---|---|
| **Target** | The branch a task lands on, stored when the task gets its worktree |
| **Landing** | Bringing the work of one task onto its target |
| **Where work lands** | A setting of the workspace: *this computer* or *the remote*. A repository can differ, see [shipping](shipping.md) |

## Design

### The rule

**A landing never waits for an agent and never waits for a person.** It succeeds, or
it leaves the line and says why. This keeps every landing short, and it is why one
line is enough.

```mermaid
stateDiagram-v2
  waiting --> landing: accepted
  landing --> done: on the target
  landing --> in_progress: conflict or failed check, told to the agent
  in_progress --> landing: the agent is finished
  landing --> waiting: a person has to decide
```

`failed` stays for agents that could not do their work.

### The line

There is one line. **A landing starts when no earlier one shares a repository with
it.** So tasks for the same repository go in order, and others do not wait.

The line is not stored as a list. It is the tasks in the state `committing` (the
name in the data stays), in the order of the time they were accepted. After a restart
the line is as it was. A landing that was interrupted starts from its first step,
which is safe because each step first looks at what git has.

A task that comes back after a conflict takes its old place. After 3 tries it goes to
the person. A landing that has its turn keeps it, so a task that comes back does not
push one aside that is on its way.

### One landing

| Step | What | If not |
|---|---|---|
| 1. Commit | The changes of the worktree, with a message | A person writes the message |
| 2. Base | Fetch, and find what to build on (below) | A person decides |
| 3. Rebase | The task's branch onto the base, in the worktree | The agent gets a message with the files |
| 4. Check | The command of the workspace or of the repository, if there is one, on the result | The agent gets a message with the output |
| 5. Publish | `git push origin <commit>:<target>` | Refused because the remote moved: step 2, up to 3 times. Other reasons: a person |
| 6. Here | Move the local branch forward | See below |

With *this computer*, step 2 does not fetch and step 5 is left out.

**Several repositories.** Steps 1 to 4 are done for all before step 5 begins for the
first. There is no way to push to two repositories at once, so if the second push is
refused, the first stays, and the landing goes on with the second.

**Between computers.** Two people who land on the same `main` need no server for it.
A push is accepted only if it builds on what the remote has. Whoever is second goes
back to step 2.

### The base

| The local branch compared with the remote's | Build on |
|---|---|
| Equal or behind | The remote's |
| Ahead, by commits of the person or of chats about specs | The local one. They are pushed along, as today |
| Both have commits of their own | Nothing yet. The line of this repository stops and asks once: "Nothing lands on `main`: it has 2 commits here that are not on the remote, which has 5 others." with *Rebase my commits* |

Wallfacer does not rewrite commits of a person without asking. There is no button for
"I will do it", because it would do nothing: the server looks every 30 seconds whether
the two sides fit together again. A remote that does not answer stops the line in the
same way, and is asked again after 30 seconds or with *Ask again*.

A problem of a repository stops its line, because it would stop each task after the
first as well. A problem of a task takes that task out of the line.

### The person's folder

- **Uncommitted changes are never touched.** There is no stash. Git moves a branch
  forward beside uncommitted changes when they are in other files. If they are in the
  same files, git refuses. With *the remote*, the work is safe already: the task is
  done and the board says "`main` here is 3 commits behind; your changes in
  `store.go` are in the way". With *this computer*, the task leaves the line with that
  sentence.
- **No checkout.** If the target is not checked out, its branch is moved with
  `git update-ref` and the hash it had before. The person stays where they are.

### A conflict is a turn like any other

The landing aborts the rebase and sends the task a
[message](../shared/messages-between-tasks.md): the target, what came in since, and
the files with conflicts. The agent has its session, or gets the task and its last
answer if the harness has none. It resolves the conflict in an ordinary turn, with an
ordinary time limit and history, while the others land. This replaces the resolver
inside the merge, and "Sync" uses the same step.

### What was tested

A test result stores the commit of the target that the work was built on, and how many
commits it was put on since. If there are any, it says "Test passed, before 3 other
changes came in". Whether that is good enough is decided by the workspace:

- **No command** (the default): the task lands. This is what happens today, only that
  it is now visible.
- **A command**, such as `make check`: step 4 runs it on exactly what will be
  published. Nothing lands that does not pass.

Tasks are not checked in groups. With a check of 5 minutes, 12 tasks land in an hour,
which is more than one person accepts.

### On screen

A card in the line shows its place and step: "2nd for main", "Checking", "Pushing".
A task can be taken out until step 5 begins. The menu of a branch lists its line. If it
stopped, the question stands below the branch and in each task that waits for it.

A task that did not land says why in a few words on its card. The open task has the
sentence and what git or the command said, above the buttons.

## Assumptions

- A landing without a check takes seconds, and one with a check takes minutes.
- The person's own git credentials can push. If a push needs input, it fails: there is
  no terminal to ask in, and a time limit of 2 minutes ends it.
- Linear history is wanted: rebase and fast-forward, no merge commits, as today.

## Constraints

- Work is never lost. The worktree and the branch are kept until the target has the
  commit, and git is asked, not our own records.
- No force push, to any branch.
- Folders that are no repository have no target. Their changes are copied back in
  step 6. A file that somebody else has changed since the task began is not
  overwritten: the agent gets both versions and brings them together, and the person
  looks at the result and accepts it again, because there is no history that would keep
  what was there.

## What this changes in earlier decisions

[Platform-native](../.archive/shared/platform-native.md), archived since, lists "changing the
commit pipeline" as something it does not do. That stays true for that spec; this one does. The
settings `WALLFACER_AUTO_PUSH` and its threshold are replaced by *where work lands*.
Who has automatic push on gets *the remote*. The threshold goes away, because a push
that waits for more commits is what lets the two sides drift apart.
[Taking back a task](task-revert.md) uses the same line for its commits.

## Steps

1. **The target is stored** with the task and used everywhere.
2. **The line**: order, place on the board, taking out, going on after a restart. The
   steps inside stay as they are.
3. **No agent inside**: conflicts are messages, accepted work does not fail. Needs step
   1 of the messages.
4. **The person's folder** is left alone: no stash and no checkout.
5. **The remote**: fetch, base, push with a second try, and the question.
6. **The check**, and test results with their commit.

Each step is useful without the next.

## Tests

With real repositories and a bare one as the remote:

- Ten tasks accepted at once land in their order, and the history is linear.
- A task with a conflict does not hold up the ones behind it, and lands afterwards.
- The remote moves between fetch and push: the task lands on top of it.
- Two servers land on one remote at the same time: both commits are there.
- The process is killed after each step, one after the other. After a restart the work
  is on the target once.
- Uncommitted changes in the folder, in other files and in the same ones, are
  unchanged byte by byte.
- The person switches the branch during a landing: the work is on the stored target.

## Decisions

1. **The default is *this computer***, also for a workspace with a remote, because a push
   is visible to others and cannot be taken back.
2. **A protected `main`** refuses each push, and the task goes to the person with what the
   remote said. For such a branch there is a pull request, which is another way to land,
   see [shipping](shipping.md).
3. **The check is a command and never an agent's test.** A test by an agent belongs before
   the acceptance. The check has to be quick and give the same answer each time.
4. **Commits that a chat makes to specs are pushed only where work lands by a push.** The
   remote gets nothing else from a workspace that did not choose it.
5. **The server does not start when it cannot move `WALLFACER_AUTO_PUSH`** into the
   workspaces. If it went on, work that used to be pushed would silently stay here.
