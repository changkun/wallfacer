# Usage Guide

Start here for the full reading order.

## Reading Order

<!-- NOTE: The server parses this section to build the in-app docs sidebar.
     Each "### " heading is a sidebar SECTION; every same-dir markdown link
     beneath it becomes an entry in that section, in order. To add a guide,
     drop a link under the right section heading. Keep example link syntax
     out of this comment: the parser scrapes any link it sees here.
     frontend/scripts/gen-docs-index.mjs derives the pages that the command
     palette finds from this same section; run it after editing (see the docs-rewrite spec). -->

### Get Started

- [Getting Started](getting-started.md). Install Wallfacer and finish a first task.
- [Concepts](concepts.md). What workspaces, tasks, specs, agents and workflows are, and how they fit together.

### Use Wallfacer

- [Board](board.md). Write tasks, start them, check and accept the results.
- [Team](team.md). One board for all of you: write tasks, take them, hand them over.
- [Preview](preview.md). Start the app of a task and try the change before you accept it.
- [Chat](chat.md). Talk to an agent about the project, and let it write specs and tasks.
- [Plan](plan.md). Write specs, comment on them, and turn them into tasks.
- [The map of the plan](plan-map.md). All specs and tasks in one graph, with what holds up what.
- [Comments](comments.md). Say what should be different beside the lines of a spec, of code or of a change, and an agent does it.
- [Agents and workflows](agent-graph.md). Make agents, let them check each other, and try them at once.
- [Schedule](schedule.md). What is coming, reminders, and work that starts at a time.
- [Calendars](calendars.md). Your meetings on the schedule: from a Mac, an address or Google.
- [Routines](routines.md). Tasks that start again and again.
- [Notes](notes.md). What was said in a meeting, and the tasks and specs that come of it.
- [Whiteboard](whiteboard.md). Draw a design or a screen, with symbols that are ready, and give it to an agent.
- [Files](files.md). Read and change the files of the workspace, and look at web pages that agents have made.

### Operate

- [Automation](automation.md). What Wallfacer does by itself, how results are checked, retries, and what stops it.
- [Oversight](oversight.md). What the agents did and changed, what it cost, how long it took.
- [Shipping](shipping.md). How accepted work gets onto its branch, through pull requests, and into a release.
- [Rules](rules.md). What your organization requires of the work, what members spend, and exceptions.
- [Workspaces](workspaces.md). Folders, branches and working copies.
- [Projects](projects.md). Several goals in one workspace, kept apart for you and for the agents.
- [Other devices](other-devices.md). Open your board on a phone or another computer.
- [Backup](backup.md). One file with all that you have done, made each day if you like, and how to put it back.
- [Configuration](configuration.md). Settings, models and accounts, commands, variables and shortcuts.

## Common ways to work

### One change

Write a task, start it, look at **Changes**, write to the agent until it is right, and press **Done**.

### Many changes at once

Put them on the board as tasks. Write a paragraph for each into one new task, and choose to make a task of every paragraph. Say which has to wait for which. Switch **Implement** on, and Wallfacer starts as many as may run at the same time. Each works in its own copy, and a conflict is settled when it is merged.

### A large change

1. Talk it over in the [chat](chat.md), and let the agent write a spec with `/create`.
2. Read it under [Plan](plan.md), and select what you want to [comment](comments.md) on. The agent changes the spec and answers each comment. `/validate` checks its form.
3. Split it with `/break-down` until each part is one task.
4. **Dispatch** it. The tasks appear on the board, in the order in which they depend on each other.

### Changes that check themselves

Say in the text, or under **More options**, how to see that the result is right. With **Test** on, an agent checks exactly that. With **Submit** on, only what passed is merged, and the rest waits for you with the report.

### Everything by itself

Switch on all of the [automation](automation.md), and give each task a [budget](board.md#writing-a-task), so that its agent knows how much work you expect. Nothing stops when it is used up, so look at [the map of the plan](plan-map.md) and [Analytics](oversight.md) from time to time.

## For developers

The [internals](../internals/internals.md) describe the architecture, the HTTP API, the states of a task and the data that is stored.
