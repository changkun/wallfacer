---
title: "Take Back the Work of a Task"
status: complete
depends_on:
  - specs/intent/landing-queue.md
affects:
  - internal/pkg/gitbranch/
  - internal/runner/takeback.go
  - internal/runner/interface.go
  - internal/store/
  - internal/handler/tasks_takeback.go
  - internal/apicontract/routes.go
  - frontend/src/task/
  - frontend/src/shipping/BranchFailure.vue
  - docs/guide/
effort: medium
created: 2026-04-01
updated: 2026-12-25
author: changkun
dispatched_task_id: null
---

# Take Back the Work of a Task

## Problem

Work that has landed can only be undone by hand, in a terminal. That is slow exactly
when it is needed, because `main` fails or users are affected, and it is error-prone:

1. A task can have work in several repositories, with several commits in each.
2. Later work may have changed the same lines.
3. A branch that is protected takes the way back only as a pull request.

## Design

**Taking back is a task of its own, and git does its work.** "Take back" on a finished task
makes the task *Take back: \<title\>*. Its branch has one commit for each repository, which
undoes what the task has landed there. From then on it is work like any other: it lands in
the line, is pushed or goes into a pull request, is checked, and is part of a release.

An earlier version of this document had a second pipeline with a state, a lock, an error
and a retry of its own. The landing queue has all of these now.

### Which commits

The landing stores for each repository the commit that the work was put on and its last
commit, also when GitHub has merged it. What is between them is the work of the task and
nothing else. It is taken back as **one change**: from the files after the work to the
files before it. So a merge commit, a squashed one and ten single ones are the same case,
and no order of commits matters.

A repository counts when it is still in the workspace and its branch still has the
commits. If none is left, the answer says so and no task is made. A folder without history
has nothing that could be taken back.

### Clean, or with conflicts

| | What happens |
|---|---|
| Git can undo it in every repository | The task is accepted at once: its person has just asked for it. No agent runs, and it needs no free place |
| Later work changed the same places | The task starts, and its agent is told which files. Then it waits for its person, because an agent has written code that nobody has seen |
| The changes are not there any more | No task is made, and the answer says so |

The commits are made in the request itself. It takes about as long as a commit by hand, and
the person sees at once which of the cases it is.

The branch of the task begins at its target as the remote has it, if work is pushed or goes
into a pull request, and otherwise as this computer has it. The folder of the person is not
touched.

### What else follows

- **Taking back the taking back** needs nothing new. It is a finished task with commits.
- **Twice.** While a task takes the work back, the action is not offered again, and the
  server refuses it. After that, git finds nothing to undo.
- **The first task stays done.** It says "Taken back", with a link to the other one. Its
  record is what happened and does not change. "Run again" puts it back in the backlog as
  before.
- **A spec** that the task was made from keeps its state. Whether the idea was wrong or
  only the code is for its author to say.
- **When `main` fails** because of one task, "Take back" stands beside "Fix it". The new
  task counts as the repair, so nothing else is started for the same failure. With several
  tasks among the possible reasons there is no such button; each can be taken back from its
  own page.
- **A release** that has the work is not changed. The next one is without it.

## API

`POST …/tasks/{id}/take-back` answers `201` with the new task. It refuses a task that has
not landed (`task_not_landed`), one that is being taken back (`task_taken_back`), and one
whose changes are not on their branch any more (`task_nothing_to_take_back`).

The new task has `takes_back`, the ID of the other one. Its prompt names the commits, so an
agent that starts later has all that it needs.

## Not covered

- Several tasks at once. Each is one press, and they land in the order of the presses.
- A part of a task. That is a new task with a prompt.
- Changes outside git, such as a migration that has run. The confirmation says that only
  files are taken back.

## Tests

With real repositories, through the request: one commit, several, a merge commit; later
work beside it is kept; later work on the same lines starts the agent, which is told the
files; two repositories of which one conflicts; the folder of the person with uncommitted
changes; commits that are gone; twice; taking back the taking back; by a pull request.
