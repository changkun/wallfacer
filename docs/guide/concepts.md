# Concepts

This page explains the words that the rest of the guide uses, and how the parts fit together.

```mermaid
flowchart LR
  C["Chat<br/>find out what to do"] --> P["Plan<br/>write it down as a spec"]
  P -->|dispatch| B["Board<br/>agents do it, you decide"]
  C --> B
  B --> G["Your branch"]
```

Work can start in any of the three places. A small fix is a task on the board from the beginning. A large change is a talk first, then a spec, then several tasks.

## Workspace

A workspace is one or more folders that belong together, with one board, its chats, its drawings and its costs. Usually it is one git repository, or a few that change together. Its tasks stay with it when you rename it or change its folders. The console shows one workspace in each tab of the browser; agents in the others go on working. See [Workspaces](workspaces.md).

Who works on several goals in the same folders can divide a workspace into projects. Each has its own tasks, specs, chats and notes, and its agents know of these. See [Projects](projects.md).

## Task

A task is one piece of work for an agent: a text that says what to do, and a result that you merge or not. It is a card on the [board](board.md) and moves from **Backlog** through **In progress** and **Waiting** to **Done**.

Each task has its own copy of the project, on a branch named `task/` and the first eight letters of its ID. Many tasks can therefore work on the same project at once, and none of them changes your files before you merge its result. Then its changes are committed, and the copy is removed. The agents of a workspace see what the others are doing, and can write to each other; see [Messages between tasks](board.md#messages-between-tasks). In a folder without git, Wallfacer keeps track of the changes with a snapshot instead.

## Spec

A spec is a Markdown file, in the project or [in the app](plan.md#where-specs-are). It says why something is built, how, and when it is right. A large spec has smaller ones below it, and specs can depend on each other. Its state goes from **vague** over **drafted** and **validated** to **testing** and **complete**; one that no longer fits the code is **stale**. When a validated spec is dispatched, each part of it becomes a task on the board, in the right order. See [Plan](plan.md).

## Chat

A chat is a conversation with an agent that knows the open workspace. It reads the code, answers, and writes specs, which it can turn into tasks. See [Chat](chat.md).

## Note

A note keeps what was said in a meeting or what you thought of. An agent can write it up and propose tasks and specs, and you decide which of them are made. See [Notes](notes.md).

## Agent, workflow and model

- An **agent** is a role with instructions of its own. Wallfacer comes with four: one writes the change, and three find the title, summarize the work and write the commit message. You can add your own.
- A **workflow** says which agents work on a task, in which order, and who checks whom. Every task runs one. With **Implement**, one agent works and you look at the result; that is the default.
- A **model** is what an agent thinks with, such as Claude Opus or GPT-5. It belongs to an **account** that you have with its provider. You choose a model for everything, and if you like another one for reviews, for small things such as titles, for an agent or for a single task. Wallfacer finds the program on your computer that runs it.

See [Agents and workflows](agent-graph.md), and [Configuration](configuration.md#models) for the models and accounts.

## Schedule and routine

The **schedule** shows what is coming: your own events and those of your [calendars](calendars.md) with their reminders, and the work that starts at a time. See [Schedule](schedule.md).

A **routine** is a task that starts again and again, for example an audit of the dependencies each Monday. See [Routines](routines.md).

## How much happens by itself

At first, nothing does: you start each task and decide on each result. Three switches hand over the steps one by one, in any combination.

| With | Wallfacer | You |
|---|---|---|
| nothing on | waits for you | start, check, merge, push |
| **Start** | starts tasks when there is room | check, merge, push |
| and **Merge** | also merges what is done, after the [hooks](workspaces.md#hooks) and the [review](workspaces.md#review) of the workspace | look at what did not pass |
| and **Fix** | also repairs what fails on GitHub | write tasks and specs |

Whatever is on, you can step in at any time: stop a task, answer the agent, change its files yourself, or merge a result yourself. [Automation](automation.md) explains each switch and what makes it stop. [Oversight](oversight.md) shows what was done and what it cost.

## Common ways to work

### One change

Write a task, start it, look at **Changes**, write to the agent until it is right, and press **Merge**.

### Many changes at once

Put them on the board as tasks. Write a paragraph for each into one new task, and choose to make a task of every paragraph. Say which has to wait for which. Switch **Start** on, and Wallfacer starts as many as may run at the same time. Each works in its own copy, and a conflict is settled when it is merged.

### A large change

1. Talk it over in the [chat](chat.md), and let the agent write a spec with `/create`.
2. Read it under [Plan](plan.md), and select what you want to [comment](comments.md) on. The agent changes the spec and answers each comment. `/validate` checks its form.
3. Split it with `/break-down` until each part is one task.
4. **Dispatch** it. The tasks appear on the board, in the order in which they depend on each other.

### Changes that check themselves

Say in the text, or in its [requirements](board.md#writing-a-task), how to see that the result is right. The agent checks exactly that and shows what it saw. Choose a [review](workspaces.md#review) before merging, and other agents look at the same. With **Merge** on as well, only what passed is merged, and the rest waits for you.

### Everything by itself

Switch on all of the [automation](automation.md), and give each task a [budget](board.md#writing-a-task), so that its agent knows how much work you expect. Nothing stops when it is used up, so look at [the map of the plan](plan-map.md) and [Analytics](oversight.md) from time to time.

## Where to go on

- [Getting Started](getting-started.md): install Wallfacer and finish a first task
- [Board](board.md): everything about tasks
- [The map of the plan](plan-map.md): specs and tasks, and what depends on what
- [Architecture](../internals/architecture.md): how it is built
