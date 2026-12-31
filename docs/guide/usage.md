# User Guide

All pages of the guide, in the order in which to read them.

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

- [Inbox](inbox.md). What waits for you, with its next step.
- [Board](board.md). Write tasks, start them, check and merge the results.
- [Team](team.md). One board for all of you: write tasks, take them, hand them over.
- [Preview](preview.md). Start the app of a task and try the change before you merge it.
- [Chat](chat.md). Talk to an agent about the project, and let it write specs and tasks.
- [Plan](plan.md). Write specs, comment on them, and turn them into tasks.
- [The map of the plan](plan-map.md). All specs and tasks in their order, with what holds up what.
- [Comments](comments.md). Comment on lines of a spec, code or a change, and an agent makes the edit.
- [Agents and workflows](agent-graph.md). Create agents, combine them into workflows, and try them.
- [Schedule](schedule.md). What is coming, reminders, and work that starts at a time.
- [Calendars](calendars.md). Your meetings on the schedule, from Apple Calendar, Google or an iCal URL.
- [Routines](routines.md). Tasks that start again and again.
- [Notes](notes.md). What was said in a meeting, and the tasks and specs that come of it.
- [Whiteboard](whiteboard.md). Draw a design or a screen, with symbols that are ready, and give it to an agent.
- [Files](files.md). Read and change the files of the workspace.
- [Artifacts](artifacts.md). Slides, reports and charts that agents have made for you.

### Operate

- [Automation](automation.md). What runs automatically, how results are checked, retries and limits.
- [Oversight](oversight.md). What the agents did and changed, what it cost, how long it took.
- [Shipping](shipping.md). How accepted work gets onto its branch, through pull requests, and into a release.
- [Rules](rules.md). What an organization requires of work, exceptions, and member spending.
- [Workspaces](workspaces.md). Folders, branches and working copies.
- [Projects](projects.md). Separate goals in one workspace.
- [Devices](other-devices.md). Open your board on a phone or another computer.
- [Backup](backup.md). A daily backup of all your data, and how to restore it.
- [Configuration](configuration.md). Settings, models and accounts, commands, variables and shortcuts.

## For developers

The [internals](../internals/internals.md) describe the architecture, the HTTP API, the states of a task and the data that is stored.
