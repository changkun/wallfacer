---
title: Commands in the Fields of a Task
status: complete
depends_on: []
affects:
  - frontend/src/ui/markdown/
  - frontend/src/chat/mentions.ts
  - frontend/src/task/
  - frontend/src/board/
  - frontend/src/schedule/
  - docs/guide/board.md
effort: small
created: 2026-04-12
updated: 2026-12-27
author: changkun
dispatched_task_id: null
---

# Commands in the Fields of a Task

Typing `/` in a field for a task offers texts that people write again and again. Choosing one puts its text into the
field, where the person reads and changes it.

## Problem

`/` works in the chat only. There, a command is sent as it is, and the server makes the text for the agent of it. In the
field of a task nothing happens, although the texts of tasks repeat more than those of chats: add tests, fix a
failure, bring a dependency up to date.

## Decision

**In a task the text is put into the field, not a command into the task.** The earlier draft of this spec moved the
registry of the chat into a package of its own, gave each command scopes, and had the server expand it when the task is
made. That is not needed, because the two fields differ:

| | Chat | Task |
|---|---|---|
| What is sent | A question, once | The description of the work. It is read again by the person, a tester, a reviewer and the team |
| What the server knows and the person does not | The spec that it is about, its path and state | Nothing |

A task whose text says `/test` would have to be explained on each screen that shows it. So the list is a table of
the console, and the server is not asked.

## The texts

Where a new task is written, and in the steps of an event:

| Command | Puts in |
|---|---|
| `/fix` | What goes wrong and what should happen. A test that fails before the fix |
| `/test` | Which part has no tests, and that they go through what callers use |
| `/simplify` | Which part, and that nothing changes for its callers |
| `/update` | Which dependency, to which version, and to read what changed |
| `/docs` | Which page or part, for whom |
| `/speed` | What is slow, and to measure before and after |

In an answer to a task:

| Command | Puts in |
|---|---|
| `/test` | Run all tests, and repair what fails because of the change |
| `/explain` | Say what was changed and why, and what was considered and left |
| `/smaller` | Do the same with less |
| `/undo` | Take back all that the task did not ask for |

A text that has something to fill in selects it, so that typing replaces it. It has one such part at most: a second
one would stay as it is when it is not seen. Each text is one paragraph, because **One task for each paragraph**
would make several tasks of it otherwise.

The table is `frontend/src/task/readyTexts.ts`. The chat and the tasks share how the list opens (`firstWord` in
`frontend/src/ui/markdown/useSuggestions.ts`).

## Out of scope

Texts of one's own. When they come, they are kept in the workspace and stand in the same list.
