---
title: Sessions That Fork
status: vague
depends_on:
  - specs/shared/models-not-programs.md
  - specs/shared/workflows-by-agents.md
affects:
  - internal/runner/
  - internal/store/
  - frontend/src/task/
effort: large
created: 2026-10-02
updated: 2026-12-29
author: changkun
dispatched_task_id: null
---

# Sessions That Fork

Two questions, not a design. This was the direction for agents that start other agents and copy themselves while they
work. What it asked about starting others is answered in [workflows that agents make](workflows-by-agents.md#what-this-answers),
and [messages between tasks](messages-between-tasks.md) let tasks talk. What is left is the fork: a new conversation
that begins with all that another one knows.

## The questions

1. **Fork as an action of a person.** "Continue this from here, another way" is a fork at the end of a turn. Is it
   offered on a task, and is the result a second task? Which files does it begin with? A task keeps its copy as it is
   now and not as it was after each turn, so an earlier turn needs a commit of its files.
2. **Planning by fork.** A breakdown of a spec that forks the conversation of the planner for each task would hand each
   agent all that the planner knows. Does that replace a written prompt, and what does it cost? Every fork pays for the
   whole conversation at least once, and is tied to the program of the planner.

## What there is to build on

| | |
|---|---|
| Claude Code | Forks a session (`Abilities.Fork`). In a debate about a change, the agent that did the work answers in a fork of its conversation, so that the first one stays as it was |
| Topos, rebuilt | Specifies a fork that starts from the log of a session at the end of a turn, with the files of that turn, and a commit of the folder for each turn |
| The other programs | None of it |

So it becomes one more of the [questions about what a program can do](models-not-programs.md#one-base-for-all-of-them).
A task whose model has no such program goes on as today. A part of a task does not depend on it: it gets an instruction
and files.
